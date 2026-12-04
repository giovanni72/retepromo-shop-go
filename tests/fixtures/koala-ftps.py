"""Read-only FTPS fixture. Run with a private working directory and local TLS certificate."""

import argparse
import json
import os
from pathlib import Path
import secrets

from PIL import Image
from pyftpdlib.authorizers import DummyAuthorizer
from pyftpdlib.handlers import TLS_FTPHandler
from pyftpdlib.servers import FTPServer


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("work", type=Path)
    args = parser.parse_args()
    root = args.work / "ftps"
    images = root / "image" / "catalog" / "other-brand"
    for directory, name, color in [
        ("base", "front.png", "green"),
        ("base", "alternate #1.png", "orange"),
        ("variants", "rosso.png", "red"),
    ]:
        folder = images / directory
        folder.mkdir(parents=True, exist_ok=True)
        Image.new("RGB", (40, 30), color).save(folder / name)
    (images / "base" / "bad.png").write_bytes(b"not an image")
    brands = images.parent / "brand"
    brands.mkdir(parents=True, exist_ok=True)
    Image.new("RGB", (40, 30), "navy").save(brands / "marchio.png")
    password = secrets.token_hex(20)
    authorizer = DummyAuthorizer()
    authorizer.add_user("koala_photos", password, str(root), perm="elr")
    TLS_FTPHandler.authorizer = authorizer
    TLS_FTPHandler.certfile = str(args.work / "cert.pem")
    TLS_FTPHandler.keyfile = str(args.work / "key.pem")
    TLS_FTPHandler.tls_control_required = True
    TLS_FTPHandler.tls_data_required = True
    server = FTPServer(("127.0.0.1", 0), TLS_FTPHandler)
    config = args.work / "ftp.json"
    with open(config, "x", opener=lambda file, flags: os.open(file, flags, 0o600)) as stream:
        json.dump({"host": "127.0.0.1", "port": server.socket.getsockname()[1], "username": "koala_photos", "password": password}, stream)
    server.serve_forever()


if __name__ == "__main__":
    main()
