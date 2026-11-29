#!/usr/bin/env python3
"""Consistent PulseRMM and RustDesk backups with a staged restore drill."""

import argparse
import datetime as dt
import fcntl
import hashlib
import json
import os
from pathlib import Path
import shutil
import sqlite3
import sys
import tempfile

SOURCE = Path(os.environ.get("PULSERMM_SOURCE", "/opt/pulsermm")).resolve()
BACKUPS = Path("/var/backups/pulsermm")
DATABASES = {"data/rmm.sqlite", "rustdesk-data/db_v2.sqlite3"}
SKIP_SUFFIXES = ("-wal", "-shm")
MAX_BACKUPS = 14


def digest(path):
    h = hashlib.sha256()
    with path.open("rb") as stream:
        for chunk in iter(lambda: stream.read(1024 * 1024), b""):
            h.update(chunk)
    return h.hexdigest()


def safe_copy(source, target):
    if source.is_symlink() or not source.is_file():
        raise RuntimeError(f"unsupported source entry: {source}")
    target.parent.mkdir(mode=0o700, parents=True, exist_ok=True)
    shutil.copyfile(source, target)
    target.chmod(0o600)


def sqlite_backup(source, target):
    target.parent.mkdir(mode=0o700, parents=True, exist_ok=True)
    src = sqlite3.connect(f"file:{source}?mode=ro", uri=True, timeout=30)
    dst = sqlite3.connect(target)
    try:
        src.backup(dst, pages=1000, sleep=0.1)
        result = dst.execute("PRAGMA quick_check").fetchone()[0]
        if result != "ok":
            raise RuntimeError(f"SQLite quick_check failed for {source}: {result}")
    finally:
        dst.close()
        src.close()
    target.chmod(0o600)


def create():
    BACKUPS.mkdir(mode=0o700, parents=True, exist_ok=True)
    BACKUPS.chmod(0o700)
    with (BACKUPS / ".lock").open("a+") as lock:
        fcntl.flock(lock, fcntl.LOCK_EX)
        staging = Path(tempfile.mkdtemp(prefix=".incomplete-", dir=BACKUPS))
        try:
            for folder in ("data", "rustdesk-data"):
                base = SOURCE / folder
                for root, dirs, files in os.walk(base, followlinks=False):
                    # Codex recreates this private temp tree at startup. It
                    # contains executable symlinks into the container image,
                    # not credentials or durable application state.
                    if folder == "data" and Path(root).relative_to(SOURCE) == Path("data/codex/home"):
                        dirs[:] = [name for name in dirs if name != "tmp"]
                    for name in dirs:
                        if (Path(root) / name).is_symlink():
                            raise RuntimeError("symlink in backup source")
                    for name in files:
                        source = Path(root) / name
                        rel = source.relative_to(SOURCE)
                        if str(rel) in DATABASES:
                            sqlite_backup(source, staging / rel)
                        elif not name.endswith(SKIP_SUFFIXES):
                            safe_copy(source, staging / rel)
            safe_copy(SOURCE / ".env", staging / "config" / ".env")
            safe_copy(SOURCE / "docker-compose.yml", staging / "config" / "docker-compose.yml")
            files = {}
            for path in staging.rglob("*"):
                if path.is_file():
                    files[str(path.relative_to(staging))] = {"sha256": digest(path), "bytes": path.stat().st_size}
            manifest = {"format": 1, "created_utc": dt.datetime.now(dt.timezone.utc).isoformat(), "files": files}
            (staging / "manifest.json").write_text(json.dumps(manifest, indent=2) + "\n")
            (staging / "manifest.json").chmod(0o600)
            name = dt.datetime.now(dt.timezone.utc).strftime("%Y%m%dT%H%M%SZ")
            final = BACKUPS / name
            if final.exists():
                raise RuntimeError("backup name already exists; try again next second")
            staging.rename(final)
        except Exception:
            shutil.rmtree(staging)
            raise
        verify(final)
        status = {"last_success_utc": dt.datetime.now(dt.timezone.utc).isoformat(), "backup_name": final.name, "file_count": len(files)}
        status_path = SOURCE / "data" / "backup-status.json"
        with tempfile.NamedTemporaryFile(mode="w", dir=status_path.parent, prefix=".backup-status-", delete=False) as handle:
            json.dump(status, handle)
            handle.write("\n")
            os.fchmod(handle.fileno(), 0o600)
            temporary_status = Path(handle.name)
        temporary_status.replace(status_path)
        old = sorted(p for p in BACKUPS.iterdir() if p.is_dir() and len(p.name) == 16 and p.name.endswith("Z") and p.name[:8].isdigit())
        for obsolete in old[:-MAX_BACKUPS]:
            shutil.rmtree(obsolete)
        print(final)


def verify(folder):
    folder = Path(folder).resolve(strict=True)
    if folder.is_symlink() or not folder.is_dir():
        raise RuntimeError("backup must be a directory")
    manifest = json.loads((folder / "manifest.json").read_text())
    if manifest.get("format") != 1:
        raise RuntimeError("unsupported backup format")
    for rel, expected in manifest["files"].items():
        if Path(rel).is_absolute() or ".." in Path(rel).parts:
            raise RuntimeError("invalid backup path")
        path = folder / rel
        if path.is_symlink() or not path.is_file() or path.stat().st_size != expected["bytes"] or digest(path) != expected["sha256"]:
            raise RuntimeError(f"backup verification failed: {rel}")
    for rel in DATABASES:
        path = folder / rel
        if path.exists():
            db = sqlite3.connect(f"file:{path}?mode=ro", uri=True)
            try:
                if db.execute("PRAGMA quick_check").fetchone()[0] != "ok":
                    raise RuntimeError(f"SQLite quick_check failed: {rel}")
            finally:
                db.close()
    print(f"verified {len(manifest['files'])} files in {folder}")


def restore(folder, target):
    verify(folder)
    destination = Path(target)
    if destination.exists():
        raise RuntimeError("restore destination must not exist")
    destination.mkdir(mode=0o700, parents=True)
    manifest = json.loads((Path(folder) / "manifest.json").read_text())
    try:
        for rel in manifest["files"]:
            safe_copy(Path(folder) / rel, destination / rel)
        verify_restored = {rel: digest(destination / rel) for rel in manifest["files"]}
        if any(verify_restored[rel] != item["sha256"] for rel, item in manifest["files"].items()):
            raise RuntimeError("restored file digest mismatch")
    except Exception:
        shutil.rmtree(destination)
        raise
    print(f"staged restore at {destination}; live services were not changed")


def main():
    if os.geteuid() != 0:
        raise RuntimeError("run as root so secrets and SQLite files remain protected")
    os.umask(0o077)
    parser = argparse.ArgumentParser()
    sub = parser.add_subparsers(dest="action", required=True)
    sub.add_parser("create")
    check = sub.add_parser("verify")
    check.add_argument("folder")
    recover = sub.add_parser("restore")
    recover.add_argument("folder")
    recover.add_argument("--to", required=True)
    args = parser.parse_args()
    if args.action == "create":
        create()
    elif args.action == "verify":
        verify(args.folder)
    else:
        restore(args.folder, args.to)


if __name__ == "__main__":
    try:
        main()
    except Exception as exc:
        print(f"backup error: {exc}", file=sys.stderr)
        raise SystemExit(1)
