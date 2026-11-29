# Hardware telemetry on enrolled devices

The standard agent runs as the signed-in OS user. Hardware readings depend
on the counters the OS or hypervisor exposes. CPU frequency is reported in
MHz. A Windows processor label gives its group and logical processor.
On Linux, the agent first reads CPU frequency policy files, then falls back
to the OS-reported frequency. A boost control can report enabled even when
the CPU provides no baseline for detecting active boost. Throttling is a
change in a Linux hardware event counter between two samples.

For an administrator-operated sensor collector, launch the enrolled binary
with `-admin-telemetry` under the intended administrator account. On Linux
use an administrator-owned install directory and binary. On Windows use a
directory with write access limited to administrators and SYSTEM, and an
elevated terminal. The flag requires an elevated OS account. Standard users may also choose `-telemetry-only`. The collector runs in the foreground, skips self-install and
support setup, and refuses remote command jobs. It does not elevate itself.
Use a single agent per device. When replacing an installation, preserve the
device registration and stop the previous process before starting the new
one. Enrollment is account-specific. A move to another OS account needs
access to the original device registration through the administrator's
credential provisioning process. Do not paste enrollment secrets into logs.

Device details show the mode reported by the current binary. Access mode
alone cannot supply a temperature sensor or CPU clock hidden by the
hypervisor. Confirm freshness using the device's last check-in.

For administrator command execution as well as telemetry, use
`-admin-management` under an elevated OS account. This mode accepts remote
commands with that account's privileges and reports `management · administrator`.
The agent refuses to start without elevation. Treat its API command capability
as root or SYSTEM access. Use a separate agent identity per device, restrict
who can issue commands, and keep the enrolled token private. Use only one
agent process per device. Telemetry-only devices refuse commands both in the
agent and at the server queue.

## Linux server installation

For a newly enrolled server, place its freshly provisioned Linux binary at
`/usr/local/libexec/pulsermm/rmm-agent`, owned by root with mode 0700.
For existing user-enrolled agents, download the single-file Linux installer
from your PulseRMM HTTPS origin at `/install/linux-admin.py` or
`/install/windows-admin.ps1`.
Each script fetches the public base binary from the same HTTPS service,
checks its pinned SHA-256, preserves the existing enrollment footer, and
verifies the trusted WSS endpoint before migration. Run locally with elevation
and the exact device ID; pass your HTTPS origin with `--server-url` on Linux or
`-ServerOrigin` on Windows. Fresh devices use the enrollment download in the
portal. Do not paste registration tokens into chat or the command line.
Install [the systemd unit](../deploy/telemetry/pulsermm-hardware.service)
in `/etc/systemd/system/`, then use `systemctl daemon-reload` and
`systemctl enable --now pulsermm-hardware.service`. The collector keeps
its registration in a private systemd state directory. For an existing
device moving between OS accounts, provision its existing registration
into that directory first.

For a Linux server that needs administrator management, install
[`pulsermm-management.service`](../deploy/telemetry/pulsermm-management.service)
instead and run `systemctl enable --now pulsermm-management.service`. The
management unit intentionally allows host changes through remote commands.
Stop the existing user agent before enabling this unit. Provision the device's
existing registration into `/var/lib/pulsermm-management` with root-only access
or enroll a new device there; never pass its token on the command line. Verify
that the dashboard shows `management · administrator` and a fresh heartbeat.
When moving an existing device between OS accounts, its hardware-derived ID
can differ. Put `PULSERMM_DEVICE_ID=<existing 16-character device ID>` in
`/etc/pulsermm/agent.env` (root-owned, mode 0600) so the unit keeps the same
record. The server still requires that device's enrolled token and rejects a
mismatched ID.
The management unit defaults to the verified public `wss://` endpoint; set
`PULSERMM_SERVER_URL` in the same root-only environment file if a different
trusted TLS endpoint is required. Confirm a fresh heartbeat after switching.

## Windows installation

For a newly enrolled Windows device, store the enrolled executable under
an administrator-controlled folder in Program Files. For a persistent
collector, use Task Scheduler to start the executable at system startup,
with argument `-admin-telemetry`, running as SYSTEM. Restrict both the
executable directory and the task definition to administrators for writes.
The standard desktop installation can continue to use the normal user
startup mechanism on devices that do not need administrative sensor access.
For administrator management, schedule the same protected executable with
`-admin-management` as SYSTEM instead. Stop the user agent first, preserve its
device registration in SYSTEM's private profile or enroll a new device, and
verify `management · administrator` and a fresh heartbeat. Protect the
executable, token, and task definition from nonadministrative writes.
