#!/usr/bin/python3 -I
"""Temporary forced command for the isolated OrbStack test guest."""
import json
import os
import shlex
import subprocess
import sys

os.chdir(os.path.expanduser("~"))
args = shlex.split(os.environ.get("SSH_ORIGINAL_COMMAND", ""))
if len(args) != 7 or args[:6] != ["sudo", "-n", "bash", "-euo", "pipefail", "-c"]:
    sys.exit(1)
with open("approved.json") as source:
    commands = json.load(source)
for name, script in commands.items():
    if args[6] == script:
        with open("bootstrap.log", "a") as log:
            print(name, file=log, flush=True)
            result = subprocess.run(
                ["/usr/bin/sudo", "-n", "/usr/bin/bash", "-euo", "pipefail", "-c", script],
                stdin=None if name in {"release", "edge", "access", "renew"} else subprocess.DEVNULL,
            )
            sys.exit(result.returncode)
sys.exit(1)
