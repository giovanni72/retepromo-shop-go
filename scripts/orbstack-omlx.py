"""Private oMLX relay for the central OrbStack preview. No Mac listener."""
import hmac
import http.client
import json
import os
from pathlib import Path
import secrets
import selectors
import subprocess
import sys
from http.server import BaseHTTPRequestHandler, HTTPServer

ROUTE = "/v1/chat/completions"
MODELS = {"qwen4-35b", "NemoChonk-Nano-95B-A7B-Preview-oQ4e-mtp"}
LIMIT = 1024 * 1024


def infer(line):
    payload = json.loads(line)
    if payload["model"] not in MODELS or payload.get("stream"):
        raise ValueError()
    if not 0 < (payload.get("max_tokens") or payload.get("max_completion_tokens", 0)) <= 512:
        raise ValueError()
    key = json.loads((Path.home() / ".omlx/settings.json").read_text())["auth"]["api_key"]
    client = http.client.HTTPConnection("127.0.0.1", 8200, timeout=46)
    try:
        client.request("POST", ROUTE, json.dumps(payload), {
            "Content-Type": "application/json", "Authorization": "Bearer " + key})
        response = client.getresponse()
        data = response.read(LIMIT)
        if response.status != 200 or len(data) >= LIMIT:
            raise ValueError()
        return json.dumps(json.loads(data)).encode()
    finally:
        client.close()


def mac():
    with subprocess.Popen(["/opt/homebrew/bin/orb", "-m", "vps-node-1-centrale",
                           "python3", "-I", str(Path(__file__).resolve()), "--guest"],
                          stdin=subprocess.PIPE, stdout=subprocess.PIPE) as guest:
        for line in guest.stdout:
            try:
                reply = infer(line) if len(line) <= 32768 else b""
            except (ValueError, KeyError, TypeError, OSError, http.client.HTTPException):
                reply = b""
            guest.stdin.write(reply + b"\n")
            guest.stdin.flush()


def vm():
    os.umask(0o077)
    settings = Path.home() / ".local/share/rp-shop/modules/ai-assistant.settings.json"
    if not settings.exists():
        with settings.open("x") as f:
            json.dump({"auth": {"api_key": secrets.token_hex(32)}}, f)
    key = json.loads(settings.read_text())["auth"]["api_key"]
    if len(key) != 64 or settings.stat().st_mode & 0o077:
        raise ValueError("Invalid relay settings")

    class Handler(BaseHTTPRequestHandler):
        timeout = 5

        def log_message(self, *args):
            pass

        def do_POST(self):
            if self.path != ROUTE or not hmac.compare_digest(
                    self.headers.get("Authorization", "").encode(), ("Bearer " + key).encode()):
                return self.send_error(403)
            try:
                size = int(self.headers.get("Content-Length", "0"))
                if not 0 < size <= 16384:
                    return self.send_error(413)
                line = json.dumps(json.loads(self.rfile.read(size)), ensure_ascii=False)
            except ValueError:
                return self.send_error(400)
            print(line, flush=True)
            data = sys.stdin.buffer.readline()
            if not data.strip():
                return self.send_error(503)
            self.send_response(200)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(data)))
            self.end_headers()
            self.wfile.write(data)

    with HTTPServer(("127.0.0.1", 8200), Handler) as server, selectors.DefaultSelector() as sel:
        sel.register(server, selectors.EVENT_READ)
        sel.register(sys.stdin, selectors.EVENT_READ)
        while True:
            for event, _ in sel.select():
                if event.fileobj is sys.stdin:
                    return
                server.handle_request()


if __name__ == "__main__":
    if sys.platform == "darwin" and len(sys.argv) == 1:
        mac()
    elif sys.platform == "linux" and sys.argv[1:] == ["--guest"]:
        vm()
