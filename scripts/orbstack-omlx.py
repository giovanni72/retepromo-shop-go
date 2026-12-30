"""Private oMLX relay for the central OrbStack preview. No Mac listener."""
import hmac
import http.client
import json
import os
from pathlib import Path
import secrets
import select
import queue
import threading
import time
import subprocess
import sys
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

ROUTE = "/v1/chat/completions"
MODEL_FILE = Path(__file__).resolve().with_name("ai_models.json")
if not MODEL_FILE.exists():
    MODEL_FILE = Path(__file__).resolve().parents[1] / "internal/shopmodules/ai_models.json"
LIMIT = 1024 * 1024
MAX_ACTIVE = 16
DEFAULT_OUTPUT_LIMIT = 512
REMO_OUTPUT_LIMITS = {"rules": 3072, "observations": 192 * 12 + 128, "colors": 768}


def output_limit(payload):
    # Only specific structured responses from Remo need a larger budget.
    fmt = payload.get("response_format")
    if not isinstance(fmt, dict) or fmt.get("type") != "json_schema":
        return DEFAULT_OUTPUT_LIMIT
    schema = fmt["json_schema"]["schema"]
    fields = schema["properties"]
    if schema["type"] != "object" or not isinstance(fields, dict) or len(fields) != 1:
        return DEFAULT_OUTPUT_LIMIT
    name, spec = next(iter(fields.items()))
    if not isinstance(spec, dict) or spec.get("type") != "array":
        return DEFAULT_OUTPUT_LIMIT
    return REMO_OUTPUT_LIMITS.get(name, DEFAULT_OUTPUT_LIMIT)


def infer(line):
    payload = json.loads(line)
    models = {row["id"] for row in json.loads(MODEL_FILE.read_text())}
    if payload["model"] not in models or payload.get("stream", False) is not False:
        raise ValueError()
    if "max_tokens" in payload and "max_completion_tokens" in payload:
        raise ValueError()
    tokens = payload.get("max_tokens", payload.get("max_completion_tokens"))
    if type(tokens) is not int or not 0 < tokens <= output_limit(payload):
        raise ValueError()
    key = json.loads((Path.home() / ".omlx/settings.json").read_text())["auth"]["api_key"]
    client = http.client.HTTPConnection("127.0.0.1", 8200, timeout=46)
    try:
        client.request("POST", ROUTE, json.dumps(payload), {
            "Content-Type": "application/json", "Authorization": "Bearer " + key})
        response = client.getresponse()
        data = response.read(LIMIT)
        if response.status in (401, 403, 429, 504):
            return b"!" + str(response.status).encode()
        if response.status != 200 or len(data) >= LIMIT:
            raise ValueError()
        return json.dumps(json.loads(data)).encode()
    finally:
        client.close()


def relay(source, target, command):
    # A separate process owns each HTTP socket. Killing it also interrupts blocked reads.
    active = {}
    lock = threading.Lock()
    output = threading.Lock()

    def reply(uid, data):
        with output:
            target.write(uid + b" " + data + b"\n")
            target.flush()

    def run(uid, payload, seconds, proc):
        data = b""
        try:
            data, _ = proc.communicate(payload, timeout=seconds)
        except subprocess.TimeoutExpired:
            proc.kill()
            proc.communicate()
        finally:
            with lock:
                active.pop(uid, None)
        reply(uid, data if not proc.returncode and len(data) < LIMIT else b"")

    try:
        for line in source:
            uid, _, body = line.rstrip(b"\n").partition(b" ")
            if len(uid) != 32 or not uid.isalnum():
                continue
            with lock:
                if body == b"cancel":
                    if uid in active:
                        active[uid].kill()
                    continue
                duration, _, payload = body.partition(b" ")
                if (len(active) < MAX_ACTIVE and uid not in active and len(payload) <= LIMIT
                        and 1 <= len(duration) <= 2 and duration.isdigit() and 0 < int(duration) <= 46):
                    proc = subprocess.Popen(command, stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                                            stderr=subprocess.DEVNULL)
                    active[uid] = proc
                    threading.Thread(target=run, args=(uid, payload, int(duration), proc)).start()
                    continue
            reply(uid, b"")
    finally:
        with lock:
            for proc in active.values():
                proc.kill()


def mac():
    script = str(Path(__file__).resolve())
    with subprocess.Popen(["/opt/homebrew/bin/orb", "-m", "vps-node-1-centrale",
                           "python3", "-I", script, "--guest"],
                          stdin=subprocess.PIPE, stdout=subprocess.PIPE) as guest:
        relay(guest.stdout, guest.stdin, [sys.executable, "-I", script, "--infer"])


def vm():
    os.umask(0o077)
    settings = Path.home() / ".local/share/rp-shop/modules/ai-assistant.settings.json"
    if not settings.exists():
        with settings.open("x") as f:
            json.dump({"auth": {"api_key": secrets.token_hex(32)}}, f)
    key = json.loads(settings.read_text())["auth"]["api_key"]
    if len(key) != 64 or settings.stat().st_mode & 0o077:
        raise ValueError("Invalid relay settings")

    pending = {}
    lock = threading.Lock()

    def send(message):
        with lock:
            print(message, flush=True)

    class Handler(BaseHTTPRequestHandler):
        timeout = 5

        def log_message(self, *args):
            pass

        def do_POST(self):
            if self.path != ROUTE or not hmac.compare_digest(
                    self.headers.get("Authorization", "").encode(), ("Bearer " + key).encode()):
                return self.send_error(403)
            try:
                seconds = min(46, max(1, int(self.headers.get("X-Inference-Timeout", "46"))))
                size = int(self.headers.get("Content-Length", "0"))
                if not 0 < size <= LIMIT:
                    return self.send_error(413)
                payload = json.loads(self.rfile.read(size))
                if not isinstance(payload, dict):
                    raise ValueError()
                line = json.dumps(payload, ensure_ascii=False)
            except ValueError:
                return self.send_error(400)
            uid = secrets.token_hex(16)
            inbox = queue.Queue(1)
            with lock:
                busy = len(pending) >= MAX_ACTIVE
                if not busy:
                    pending[uid] = inbox
            if busy:
                return self.send_error(429)
            deadline = time.monotonic() + seconds
            try:
                send(f"{uid} {seconds} {line}")
                while True:
                    try:
                        data = inbox.get(timeout=0.05)
                        break
                    except queue.Empty:
                        if select.select([self.connection], [], [], 0)[0]:
                            send(f"{uid} cancel")
                            return
                        if time.monotonic() >= deadline:
                            send(f"{uid} cancel")
                            return self.send_error(504)
            finally:
                with lock:
                    pending.pop(uid, None)
            if data in (b"!401", b"!403", b"!429", b"!504", b"!422"):
                return self.send_error(int(data[1:]))
            if not data.strip():
                return self.send_error(503)
            self.send_response(200)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(data)))
            self.end_headers()
            self.wfile.write(data)

    with ThreadingHTTPServer(("127.0.0.1", 8200), Handler) as server:
        threading.Thread(target=server.serve_forever, daemon=True).start()
        for line in sys.stdin.buffer:
            uid, _, data = line.strip().partition(b" ")
            with lock:
                inbox = pending.get(uid.decode("ascii"))
                if inbox and inbox.empty():
                    inbox.put_nowait(data)
        server.shutdown()


if __name__ == "__main__":
    if sys.platform == "darwin" and sys.argv[1:] == ["--infer"]:
        try:
            sys.stdout.buffer.write(infer(sys.stdin.buffer.read(LIMIT + 1)))
        except (ValueError, KeyError, TypeError):
            sys.stdout.buffer.write(b"!422")
        except TimeoutError:
            sys.stdout.buffer.write(b"!504")
    elif sys.platform == "darwin" and len(sys.argv) == 1:
        mac()
    elif sys.platform == "linux" and sys.argv[1:] == ["--guest"]:
        vm()
