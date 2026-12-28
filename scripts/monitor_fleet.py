"""One local probe cycle. Run under a systemd user timer, from the node root."""
import datetime
import email.message
import http.client
import json
import os
from pathlib import Path
import smtplib
import socket
import ssl
import time
from urllib.parse import urlsplit


def probe(url, host=None):
    u = urlsplit(url)
    cls = {"https": http.client.HTTPSConnection, "http": http.client.HTTPConnection}[u.scheme]
    conn = cls(u.hostname, u.port, timeout=4)
    start = time.monotonic()
    try:
        conn.connect()
        days = None
        if u.scheme == "https":
            days = int((ssl.cert_time_to_seconds(conn.sock.getpeercert()["notAfter"]) - time.time()) // 86400)
        conn.request("GET", u.path or "/", headers={"Host": host} if host else {})
        resp = conn.getresponse()
        if resp.status != 200 or resp.read(64).strip() != b"ready":
            raise ValueError()
        return round((time.monotonic()-start)*1000), days
    finally:
        conn.close()


def agent():
    with socket.socket(socket.AF_UNIX) as sock:
        sock.settimeout(6)
        sock.connect("shops/control.sock")
        sock.sendall(b'{"Action":"status"}\n')
        with sock.makefile("rb") as stream:
            reply = json.loads(stream.readline(8 << 20))
        if not reply["OK"]:
            raise ValueError()
        return reply


def age(now, stamp):
    return now - datetime.datetime.fromisoformat(stamp).timestamp() if stamp else float("inf")


def inspect(cfg, state, now):
    alarms = set()
    state["ms"] = {}
    for name, args in cfg["http"].items():
        try:
            ms, days = probe(*args)
        except (OSError, ValueError, http.client.HTTPException):
            alarms.add("http/"+name)
            continue
        state["ms"][name] = ms
        if ms > cfg.get("ms", 1500):
            alarms.add("latenza/"+name)
        if days is not None and days <= cfg.get("tls_days", 15):
            alarms.add("certificato/"+name)
    try:
        info = agent()
    except (OSError, ValueError, KeyError):
        return alarms | {"agente"}
    limit = info.get("ConnectionLimit", 0)
    if not limit or info["Connections"] >= limit * .85:
        alarms.add("postgres")
    free = info["FreeMiB"]
    history = [p for p in state.get("disk", []) if now-86400 <= p[0] < now]
    history.append([now, free])
    state["disk"] = history[-1500:]
    elapsed, loss = now-history[0][0], history[0][1]-free
    if free < cfg.get("min_mib", 2048) or (elapsed >= 3600 and loss > 0 and free*elapsed < loss*7*86400):
        alarms.add("disco")
    expected = {("@registry", "registry"): 2, ("@central", "database"): 2,
                ("@central", "media"): 5, ("@central", "node"): 27}
    for shop in info["Inventory"] or []:
        domain = shop["domain"]
        load = shop.get("load")
        if not load or age(now, load["at"]) > 180:
            alarms.add("campione/"+domain)
        elif load["failed"] or load["jobs"] >= cfg.get("jobs", 100):
            alarms.add("coda/"+domain)
        expected[domain, "database"] = 2
        expected[domain, "media"] = 1
        expected[domain, "full"] = 26
    resources = info.get("Resources") or {}
    box = resources.get("box") or {}
    account = resources.get("account") or {}
    policy = cfg.get("vault")
    if (resources.get("wal") or {}).get("error"):
        alarms.add("wal")
    if policy is True or (policy == "auto" and (box or account.get("active") or account.get("error"))):
        if account.get("error"):
            alarms.add("profile")
        if box.get("totalKiB", 0) > 0 and box.get("freeKiB", 0) < box["totalKiB"] / 10:
            alarms.add("repository-space")
        if box.get("state") != "online":
            alarms.add("repository")
        if (box.get("integrity") or {}).get("status") == "error":
            alarms.add("integrity")
        for item in box.get("late") or []:
            alarms.add("backup/"+item.replace(" / ", "/"))
        reports = {(b["domain"], b["kind"]): b for b in info["Backups"] or []}
        if ("@repository", "repository") in reports:
            alarms.add("repository")
        for key, row in reports.items():
            if row.get("finished") and (not row.get("verified") or age(now, row["verified"]) > age(now, row["started"])):
                alarms.add("failed/"+"/".join(key))
        if box.get("policyChecked"):
            expected = {}
        for key, hours in expected.items():
            row = reports.get(key, {})
            if age(now, row.get("verified")) > hours*3600:
                alarms.add("backup/"+"/".join(key))
    return alarms


def send(message):
    env = os.environ
    if env.get("SMTP_HOST"):
        mail = email.message.EmailMessage()
        mail["To"], mail["From"] = env["MAIL_TO"], env["MAIL_FROM"]
        mail["Subject"] = "RetePromo VPS · " + message.splitlines()[0][:130]
        mail.set_content(message)
        context = ssl.create_default_context(cafile=env.get("SMTP_CA_FILE"))
        port = int(env.get("SMTP_PORT", "465"))
        if not 1 <= port <= 65535:
            raise ValueError()
        with smtplib.SMTP_SSL(env["SMTP_HOST"], port, timeout=8, context=context) as client:
            if env.get("SMTP_USER") or env.get("SMTP_PASSWORD"):
                client.login(env["SMTP_USER"], env["SMTP_PASSWORD"])
            client.send_message(mail)
        return
    url = env.get("WEBHOOK")
    data = {"text": message}
    if not url and env.get("TELEGRAM_TOKEN"):
        url = "https://api.telegram.org/bot" + env["TELEGRAM_TOKEN"] + "/sendMessage"
        data["chat_id"] = env["TELEGRAM_CHAT"]
    if not url:
        raise ValueError("canale di notifica assente")
    u = urlsplit(url)
    if u.scheme != "https":
        raise ValueError()
    conn = http.client.HTTPSConnection(u.hostname, u.port, timeout=8)
    try:
        conn.request("POST", (u.path or "/")+("?" + u.query if u.query else ""),
                     json.dumps(data), {"Content-Type": "application/json"})
        if not 200 <= conn.getresponse().status < 300:
            raise ValueError()
    finally:
        conn.close()


def update(state, node, current):
    previous = set(state.get("active", []))
    state["active"] = sorted(current)
    if current != previous:
        lines = [node] + ["ALLARME "+x for x in sorted(current-previous)]
        lines += ["RIENTRO "+x for x in sorted(previous-current)]
        print(" | ".join(lines), flush=True)
        state["events"] = (state.get("events", []) + [" | ".join(lines)])[-32:]
        state["pending"] = True
    if state.get("pending"):
        try:
            events = state.get("events", [node])
            send("\n".join(events) + "\nAllarmi attivi: " + (", ".join(sorted(current)) or "nessuno"))
            state.pop("events", None)
            state["pending"] = False
        except (OSError, ValueError, KeyError, http.client.HTTPException):
            print("Notifica rinviata", flush=True)


if __name__ == "__main__":
    os.umask(0o077)
    config = json.loads(Path("monitor.json").read_text())
    path = Path("monitor-state.json")
    snapshot = json.loads(path.read_text()) if path.exists() else {}
    snapshot["at"] = int(time.time())
    update(snapshot, config["node"], inspect(config, snapshot, snapshot["at"]))
    tmp = path.with_suffix(".tmp")
    tmp.write_text(json.dumps(snapshot))
    tmp.replace(path)
