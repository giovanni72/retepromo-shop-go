"""One-off setup of the two synthetic owners on a fresh rp-staging."""
import http.client
import json
import os
from http.cookies import SimpleCookie
from pathlib import Path
import secrets
import socket
from urllib.parse import unquote, urlencode, urlsplit

if socket.gethostname() != "rp-staging" or Path.cwd() != Path("/home/retepromo/.local/share/rp-shop"):
    raise SystemExit("VM di staging richiesta")
os.umask(0o077)
tenant = "pilota.staging.localhost"
if not Path("pilota.setup").exists() and not Path("pilota.login").exists():
    with socket.socket(socket.AF_UNIX) as agent:
        agent.settimeout(120)
        agent.connect("shops/control.sock")
        store = dict(domain=tenant, email="pilota@example.test", name="Negozio pilota staging",
                     modules=["central-catalog"])
        agent.sendall(json.dumps({"Action": "create", "Store": store}).encode() + b"\n")
        result = json.loads(agent.makefile().readline())
        if not result["OK"] or result["Created"]["domain"] != tenant:
            raise SystemExit("Creazione pilota fallita")
        with open("pilota.setup", "x") as stream:
            stream.write(result["Code"])


def submit(host, path, values, redirect):
    with_host = host + ":9000"
    conn = http.client.HTTPConnection("127.0.0.1", 9000, timeout=60)
    conn.request("GET", path, headers={"Host": with_host})
    page = conn.getresponse()
    page.read()
    jar = SimpleCookie()
    for name, value in page.getheaders():
        if name.lower() == "set-cookie":
            jar.load(value)
    if page.status != 200 or "XSRF-TOKEN" not in jar:
        raise SystemExit(f"{host} {path} GET {page.status}")
    headers = {"Host": with_host, "Cookie": "; ".join(k+"="+v.value for k,v in jar.items()),
               "X-XSRF-TOKEN": unquote(jar["XSRF-TOKEN"].value),
               "Content-Type": "application/x-www-form-urlencoded",
               "Referer": "http://"+with_host+path, "Origin": "http://"+with_host}
    conn.request("POST", path, body=urlencode(values), headers=headers)
    response = conn.getresponse()
    response.read()
    target = urlsplit(response.getheader("Location", "")).path
    print(host, path, response.status, target)
    conn.close()
    if response.status not in (302, 303) or target.rstrip("/") != redirect:
        raise SystemExit("Controllare la configurazione dello staging")


for key, host in [("centrale", "admin.staging.localhost"), ("pilota", tenant)]:
    token = Path(key + ".setup")
    login = Path(key + ".login")
    if not login.exists():
        with login.open("x") as stream:
            print(key+"@example.test", secrets.token_urlsafe(27), sep="\n", file=stream)
    email, password = login.read_text().splitlines()
    if token.exists():
        form = dict(token=token.read_text().strip(), name="Operatore staging", email=email,
                    password=password, password_confirmation=password, store_name="Staging "+key,
                    primary="it", italian="on", english="on")
        if key == "pilota":
            form["demo"] = "on"
        submit(host, "/admin/setup", form, "/admin/login")
        token.unlink()
    submit(host, "/admin/login", dict(email=email, password=password), "/admin")
