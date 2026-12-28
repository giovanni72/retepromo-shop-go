"""Render a new private pgBackRest profile. Never print or replace credentials."""
import argparse
from pathlib import Path
import os
import re
import secrets

parser = argparse.ArgumentParser()
for name in ("host", "account", "directory", "pgdata", "socket", "output"):
    parser.add_argument("--" + name, required=True)
parser.add_argument("--port", type=int, default=23)
parser.add_argument("--pgport", type=int, default=5432)
args = vars(parser.parse_args())
target = Path(args.pop("output"))
for key, value in args.items():
    if isinstance(value, int):
        if not 1 <= value <= 65535:
            parser.error(key)
    elif key in ("host", "account"):
        if not re.fullmatch(r"[a-zA-Z0-9][a-zA-Z0-9._-]*", value):
            parser.error(key)
    elif not re.fullmatch(r"/[a-zA-Z0-9._/-]+", value) or ".." in Path(value).parts:
        parser.error(key)
raw = Path(__file__).with_name("pgbackrest.conf.in").read_text()
args["passphrase"] = secrets.token_hex(40)
for name, value in args.items():
    raw = raw.replace("@" + name.upper() + "@", str(value))
if "@" in raw:
    parser.error("placeholder")
os.umask(0o077)
with target.open("x") as stream:
    stream.write(raw)
    stream.flush()
    os.fsync(stream.fileno())
