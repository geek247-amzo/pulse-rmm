#!/usr/bin/env python3
"""Move an enrolled Linux user agent to root management without changing its identity.

Run locally as root. The installer downloads the pinned base binary over HTTPS.
No credential is printed or passed on the command line. The original binary
and autostart are backed up.
"""

import argparse
import base64
import datetime as dt
import hashlib
import os
from pathlib import Path
import pwd
import re
import shutil
import signal
import socket
import ssl
import struct
import subprocess
import sys
import time
import urllib.request
from urllib.parse import urlparse, urlunparse

MAGIC = b"__PULSE_RMM_FOOTER__"
BASE_SHA256 = "819be438101fb3e290908a73f6eb554c4092d477514d4c438b1682fadf0fa9a7"
UNIT = "pulsermm-management.service"
TARGET = Path("/usr/local/libexec/pulsermm/rmm-agent")
STATE = Path("/var/lib/pulsermm-management")
CONFIG = Path("/etc/pulsermm/agent.env")
UNIT_TEXT = """[Unit]
Description=PulseRMM administrator management agent
After=network-online.target
Wants=network-online.target
ConditionFileIsExecutable=/usr/local/libexec/pulsermm/rmm-agent

[Service]
Type=simple
User=root
StateDirectory=pulsermm-management
StateDirectoryMode=0700
Environment=HOME=/var/lib/pulsermm-management
Environment=XDG_CONFIG_HOME=/var/lib/pulsermm-management
Environment=PULSERMM_DEVICE_ID=
EnvironmentFile=-/etc/pulsermm/agent.env
ExecStart=/usr/local/libexec/pulsermm/rmm-agent -admin-management -device-id=${PULSERMM_DEVICE_ID} -server=${PULSERMM_SERVER_URL}
Restart=on-failure
RestartSec=20
PrivateTmp=yes
ProtectHome=yes

[Install]
WantedBy=multi-user.target
"""


def run(*args, check=True):
    return subprocess.run(args, check=check, text=True, capture_output=True)


def server_urls(value):
    origin = urlparse(value)
    if origin.scheme != "https" or not origin.hostname or origin.username or origin.password or origin.path not in ("", "/") or origin.query or origin.fragment:
        raise RuntimeError("server URL must be an HTTPS origin, such as https://rmm.example.com")
    netloc = origin.netloc
    ws_url = urlunparse(("wss", netloc, "/ws/agent", "", "", ""))
    base_url = urlunparse(("https", netloc, "/downloads/base", "", "os=linux&arch=amd64", ""))
    return ws_url, base_url


def load_base(script_dir, base_url):
    local = script_dir / "rmm-agent-linux-amd64"
    if local.is_file():
        data = local.read_bytes()
    else:
        with urllib.request.urlopen(base_url, timeout=30) as response:
            data = response.read(20 * 1024 * 1024 + 1)
    if len(data) > 20 * 1024 * 1024 or hashlib.sha256(data).hexdigest() != BASE_SHA256:
        raise RuntimeError("downloaded agent does not match the pinned release hash")
    return data


def footer_and_token(source):
    data = source.read_bytes()
    if not data.endswith(MAGIC) or len(data) < len(MAGIC) + 4:
        raise RuntimeError("existing agent has no enrollment footer; stop and preserve its registration")
    size = struct.unpack("<I", data[-len(MAGIC) - 4:-len(MAGIC)])[0]
    if size < 3 or size > 65536 or size > len(data) - len(MAGIC) - 4:
        raise RuntimeError("existing agent has an invalid enrollment footer")
    start = len(data) - len(MAGIC) - 4 - size
    parts = data[start:-len(MAGIC) - 4].split(b"|")
    if len(parts) < 2 or not parts[1]:
        raise RuntimeError("existing agent has no enrollment token")
    return data[start:], parts[1].decode()


def check_wss(token, ws_url):
    endpoint = urlparse(ws_url)
    server = endpoint.hostname
    port = endpoint.port or 443
    host_header = endpoint.netloc
    key = base64.b64encode(os.urandom(16)).decode()
    headers = (f"GET {endpoint.path} HTTP/1.1\r\nHost: {host_header}\r\nUpgrade: websocket\r\n"
               f"Connection: Upgrade\r\nSec-WebSocket-Key: {key}\r\nSec-WebSocket-Version: 13\r\n"
               f"X-Agent-Secret: {token}\r\nX-Agent-Token: {token}\r\n\r\n")
    with socket.create_connection((server, port), timeout=10) as raw:
        with ssl.create_default_context().wrap_socket(raw, server_hostname=server) as conn:
            conn.settimeout(10)
            conn.sendall(headers.encode())
            status = conn.recv(1024).split(b"\r\n", 1)[0]
    if status != b"HTTP/1.1 101 Switching Protocols":
        raise RuntimeError(f"trusted WSS enrollment check failed: {status.decode(errors='replace')}")


def agent_pids(source):
    found = []
    for proc in Path("/proc").iterdir():
        if not proc.name.isdigit():
            continue
        try:
            executable = os.readlink(proc / "exe").removesuffix(" (deleted)")
            if Path(executable) == source:
                found.append(int(proc.name))
        except (OSError, ValueError):
            pass
    return found


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--user", required=True, help="OS user who owns the existing agent")
    parser.add_argument("--device-id", required=True, help="Existing 16-character PulseRMM device ID")
    parser.add_argument("--server-url", required=True, help="Trusted HTTPS origin of the PulseRMM server")
    args = parser.parse_args()
    if os.geteuid() != 0:
        raise RuntimeError("run with sudo on the target Linux host")
    if not re.fullmatch(r"[0-9a-f]{16}", args.device_id):
        raise RuntimeError("device ID must be 16 lowercase hexadecimal characters")
    os.umask(0o077)
    user = pwd.getpwnam(args.user)
    home = Path(user.pw_dir)
    source = home / ".local/share/pulsermm/rmm-agent"
    token_file = home / ".config/pulse-rmm-token.txt"
    autostart = home / ".config/autostart/pulsermm.desktop"
    disabled = autostart.with_name("pulsermm.desktop.disabled")
    script_dir = Path(__file__).resolve().parent
    if not source.is_file() or not autostart.is_file() or disabled.exists():
        raise RuntimeError("expected enrolled user agent and autostart not found; no changes made")
    ws_url, base_url = server_urls(args.server_url)
    base_bytes = load_base(script_dir, base_url)
    footer, embedded_token = footer_and_token(source)
    token = token_file.read_text().strip() if token_file.is_file() else embedded_token
    if len(token) < 16 or len(token) > 256 or "\r" in token or "\n" in token:
        raise RuntimeError("existing registration token is missing or invalid")
    check_wss(token, ws_url)
    if run("systemctl", "is-active", "--quiet", UNIT, check=False).returncode == 0:
        raise RuntimeError("administrator service already running; no changes made")
    pids = agent_pids(source)
    if len(pids) != 1:
        raise RuntimeError(f"expected one existing agent process, found {len(pids)}; no changes made")
    backup = Path("/var/backups/pulsermm-agent-migration") / (socket.gethostname() + "-" + dt.datetime.now(dt.timezone.utc).strftime("%Y%m%dT%H%M%SZ"))
    backup.mkdir(mode=0o700, parents=True)
    shutil.copyfile(source, backup / "rmm-agent.previous")
    shutil.copyfile(autostart, backup / "pulsermm.desktop.previous")
    if token_file.is_file():
        shutil.copyfile(token_file, backup / "pulse-rmm-token.previous")
    for path in backup.iterdir():
        path.chmod(0o600)
    new_unit = Path("/etc/systemd/system") / UNIT
    if new_unit.exists():
        shutil.copyfile(new_unit, backup / "pulsermm-management.service.previous")
        (backup / "pulsermm-management.service.previous").chmod(0o600)
    staged = backup / "rmm-agent.new"
    with staged.open("wb") as output:
        output.write(base_bytes)
        output.write(footer)
    staged.chmod(0o600)
    print("Backup created:", backup)
    changed_autostart = False
    try:
        os.replace(autostart, disabled)
        changed_autostart = True
        os.kill(pids[0], signal.SIGTERM)
        for _ in range(40):
            if not Path(f"/proc/{pids[0]}").exists():
                break
            time.sleep(0.25)
        if agent_pids(source):
            raise RuntimeError("previous user agent did not stop")
        TARGET.parent.mkdir(mode=0o700, parents=True, exist_ok=True)
        shutil.copyfile(staged, TARGET)
        TARGET.chmod(0o700)
        STATE.mkdir(mode=0o700, parents=True, exist_ok=True)
        STATE.chmod(0o700)
        (STATE / "pulse-rmm-token.txt").write_text(token)
        (STATE / "pulse-rmm-token.txt").chmod(0o600)
        CONFIG.parent.mkdir(mode=0o700, parents=True, exist_ok=True)
        CONFIG.write_text("PULSERMM_DEVICE_ID=" + args.device_id + "\nPULSERMM_SERVER_URL=" + ws_url + "\n")
        CONFIG.chmod(0o600)
        new_unit.write_text(UNIT_TEXT)
        new_unit.chmod(0o644)
        run("systemctl", "daemon-reload")
        run("systemctl", "enable", "--now", UNIT)
        for _ in range(20):
            logs = run("journalctl", "-u", UNIT, "--since", "1 minute ago", "--no-pager", check=False).stdout
            if "Connected successfully to RMM Server!" in logs and "Target: wss://" in logs:
                print("Administrator agent connected over WSS. Verify management / administrator and a fresh heartbeat in PulseRMM.")
                return
            time.sleep(1)
        raise RuntimeError("administrator agent did not confirm a WSS connection")
    except Exception:
        run("systemctl", "disable", "--now", UNIT, check=False)
        if (backup / "pulsermm-management.service.previous").exists():
            shutil.copyfile(backup / "pulsermm-management.service.previous", new_unit)
        else:
            new_unit.unlink(missing_ok=True)
        run("systemctl", "daemon-reload", check=False)
        if changed_autostart and disabled.exists():
            os.replace(disabled, autostart)
        if not agent_pids(source):
            subprocess.Popen(["runuser", "-u", args.user, "--", str(source), "-daemon"],
                             stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
                             start_new_session=True)
        print("Migration failed; restored the prior user autostart and restarted its agent.", file=sys.stderr)
        raise


if __name__ == "__main__":
    try:
        main()
    except Exception as exc:
        print(f"Install stopped: {exc}", file=sys.stderr)
        raise SystemExit(1)
