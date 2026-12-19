#!/usr/bin/env python3
"""Retention for the local Ubuntu preview only. Dry run unless explicitly applied."""

import argparse
import fcntl
import json
import os
import re
import shutil
import subprocess
from datetime import datetime, timedelta, timezone
from pathlib import Path
from zoneinfo import ZoneInfo

ROOT = Path.home() / ".local/share/rp-shop"
CONTROL = ROOT / "control"
RELEASE = re.compile(r"0\.4\.0-dev\.(\d+)-linux-arm64-[a-f0-9]{16}")
BACKUP = re.compile(r"\d{8}T\d{6}Z-[A-Z2-7]{26}")
ROME = ZoneInfo("Europe/Rome")


def retained_backups(names, today, initial=False):
    names = sorted(names)
    daily = {}
    for name in names:
        stamp = datetime.strptime(name[:16], "%Y%m%dT%H%M%SZ").replace(tzinfo=timezone.utc)
        day = stamp.astimezone(ROME).date()
        if initial or day >= today - timedelta(days=6):
            daily[day] = name
    return set(names[-3:]) | set(daily.values())


def obsolete_releases(names, current):
    version = int(RELEASE.fullmatch(current)[1])
    previous = sorted({int(RELEASE.fullmatch(n)[1]) for n in names
                       if int(RELEASE.fullmatch(n)[1]) < version})
    return {n for n in names if int(RELEASE.fullmatch(n)[1]) in previous[:-2]}


def directories(folder, pattern, marker):
    if folder.is_symlink() or folder.resolve() != folder:
        raise RuntimeError(folder)
    return {p.name for p in folder.iterdir() if pattern.fullmatch(p.name)
            and not p.is_symlink() and p.is_dir() and (p / marker).is_file()}


def preview_hosts():
    domains = json.loads(subprocess.check_output(
        [ROOT / "bin/orbstack-domains", ROOT / "store.env"], timeout=12))
    if not isinstance(domains, list):
        raise RuntimeError("Risposta inattesa dal registro negozi")
    for host in domains:
        if (not isinstance(host, str) or len(host) > 253 or not re.fullmatch(
                r"(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}", host)):
            raise RuntimeError("Dominio non valido nel registro negozi")
    return ("localhost", *domains)


def check_hosts(hosts):
    for host in hosts:
        try:
            response = subprocess.check_output(["curl", "-q", "--noproxy", "*", "-fsS",
                "--max-time", "8", "-H", f"Host: {host}:8000", "http://127.0.0.1:8000/health/ready"])
        except subprocess.CalledProcessError:
            raise RuntimeError(f"Sonda non riuscita per {host}") from None
        if response.strip() != b"ready":
            raise RuntimeError(f"Negozio non pronto: {host}")


def ready():
    state = json.loads((CONTROL / "activation.json").read_text())
    active = state["active"]
    name = active["directory"]
    current = CONTROL / "current"
    if (state.get("pending") or state.get("fenced") or active["channel"] != "preview"
            or not RELEASE.fullmatch(name) or current.resolve() != CONTROL / "releases" / name):
        raise RuntimeError("Attivazione non conclusa o release inattesa")
    pid = subprocess.check_output(["systemctl", "--user", "show", "rp-shop-web.service",
                                   "-p", "MainPID", "--value"], text=True).strip()
    if not (Path("/proc") / pid / "exe").samefile(current / "bin/retepromo"):
        raise RuntimeError("Processo web disallineato")
    hosts = preview_hosts()
    check_hosts(hosts)
    print("Domini verificati:", *hosts, flush=True)
    return name, hosts


def run(args):
    with (CONTROL / "activation.lock").open("rb") as lock:
        fcntl.flock(lock, fcntl.LOCK_SH | fcntl.LOCK_NB)
        current, hosts = ready()
        marker = ROOT / ".retention-release"
        if args.automatic and marker.is_file() and marker.read_text().strip() == current:
            print("Rotazione già completata per", current)
            return
        releases = CONTROL / "releases"
        backups = CONTROL / "backups"
        names = directories(backups, BACKUP, "manifest.json")
        keep = retained_backups(names, datetime.now(ROME).date(), args.initial)
        old = obsolete_releases(directories(releases, RELEASE, "release.sig"), current)
        print(f"Attiva {current}, da rimuovere {len(old)} release e {len(names-keep)} backup",
              flush=True)
        print("Backup conservati:", *sorted(keep), flush=True)
        if not args.apply:
            return
        if len(keep) < 3:
            raise RuntimeError("Backup insufficienti")
        subprocess.run([ROOT / "bin/shop-release", "verify", "--directory", releases / current,
                        "--key", ROOT / "release.pub.pem"], check=True)
        for name in sorted(keep):
            subprocess.run([releases / current / "bin/shop-recovery", "verify", backups / name],
                           env={**os.environ, "PATH": f"{ROOT}/pg-client/bin:/usr/bin:/bin"}, check=True)
        if ready() != (current, hosts):
            raise RuntimeError("Release o domini cambiati")
        for name in sorted(names - keep):
            shutil.rmtree(backups / name)
        for name in sorted(old):
            shutil.rmtree(releases / name)
        marker.write_text(current + "\n")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--apply", action="store_true")
    parser.add_argument("--automatic", action="store_true", help="Skip a release already processed")
    parser.add_argument("--initial", action="store_true", help="Keep one backup for every historical day")
    run(parser.parse_args())
