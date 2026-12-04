#!/usr/bin/env python3
"""Build an offline, native-platform Docker demo for the shop."""

import argparse
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import tarfile
import tempfile


ROOT = Path(__file__).resolve().parents[1]
COMPOSE = ['compose', '--env-file', '/dev/null', '-f', 'compose.yaml']


def docker(*args, capture=False, check=True):
    return subprocess.run(['docker', *args], cwd=ROOT, text=True, check=check, capture_output=capture)


def image_info(image):
    result = docker('image', 'inspect', image, capture=True, check=False)
    if result.returncode:
        return None
    return json.loads(result.stdout)[0]


def sha256(path):
    with path.open('rb') as stream:
        return hashlib.file_digest(stream, 'sha256').hexdigest()


def build(archive):
    digest_file = archive.with_suffix(archive.suffix + '.sha256')
    if archive.suffixes[-2:] != ['.tar', '.gz']:
        raise SystemExit('Usa un percorso con estensione .tar.gz.')
    if archive.exists() or digest_file.exists():
        raise SystemExit('Il percorso di uscita o il relativo checksum esiste già.')

    engine = docker('info', '--format', '{{.OSType}}/{{.Architecture}}', capture=True).stdout.strip()
    architectures = {'linux/x86_64': 'amd64', 'linux/amd64': 'amd64', 'linux/aarch64': 'arm64', 'linux/arm64': 'arm64'}
    arch = architectures.get(engine)
    if arch is None:
        raise SystemExit(f'La demo richiede un motore Docker Linux AMD64 o ARM64. Motore rilevato: {engine}.')
    platform = 'linux/' + arch
    config = json.loads(docker(*COMPOSE, 'config', '--no-interpolate', '--no-path-resolution',
                               '--no-normalize', '--format', 'json', capture=True).stdout)
    config['name'] = 'retepromo-shop-prebuilt-demo'
    services = config['services']
    shop_image = services['app']['image']
    sources = {shop_image: 'shop', services['postgres']['image']: 'postgres', services['proxy']['image']: 'nginx'}

    docker(*COMPOSE, 'build', 'migrate')
    images = {}
    created_tags = []
    try:
        for source, alias in sources.items():
            image = image_info(source)
            if source != shop_image and (image is None or (image['Os'], image['Architecture']) != ('linux', arch)):
                docker('pull', '--platform', platform, source)
                image = image_info(source)
            if image is None or (image['Os'], image['Architecture']) != ('linux', arch):
                raise SystemExit(f'Piattaforma non valida per {source}. Attesa {platform}.')
            image_id = image['Id']
            tag = f'retepromo-demo/{alias}:linux-{arch}-{image_id.removeprefix("sha256:")[:12]}'
            existing = image_info(tag)
            if existing is None:
                docker('image', 'tag', image_id, tag)
                created_tags.append(tag)
            elif existing['Id'] != image_id:
                raise SystemExit(f'Il tag locale {tag} appartiene già a un’altra immagine.')
            images[source] = {'tag': tag, 'id': image_id, 'digests': image.get('RepoDigests') or []}

        identity = json.loads(docker('run', '--rm', '--network', 'none', '--entrypoint', '/usr/local/bin/retepromo',
                                     images[shop_image]['tag'], 'build-info', capture=True).stdout)
        if identity['os'] != 'linux' or identity['arch'] != arch or identity['compiled_modules']:
            raise SystemExit('Il binario della demo non corrisponde alla piattaforma o contiene moduli aggiuntivi.')
        for service in services.values():
            service.pop('build', None)
            service['image'] = images[service['image']]['tag']
            service['pull_policy'] = 'never'
            service['platform'] = platform
        config = {key: value for key, value in config.items() if not key.startswith('x-')}

        archive.parent.mkdir(parents=True, exist_ok=True)
        with tempfile.TemporaryDirectory(prefix='.retepromo-demo-', dir=archive.parent) as tmp:
            staging = Path(tmp)
            bundle = staging / f'retepromo-shop-demo-linux-{arch}'
            proxy = bundle / 'docker/demo/nginx.conf'
            proxy.parent.mkdir(parents=True)
            shutil.copyfile(ROOT / 'docker/demo/nginx.conf', proxy)
            shutil.copyfile(ROOT / 'LICENSE.md', bundle / 'LICENSE.md')
            (bundle / 'compose.yaml').write_text(json.dumps(config, indent=2) + '\n', encoding='utf-8')
            (bundle / 'manifest.json').write_text(json.dumps({
                'platform': platform, 'build': identity, 'images': images,
            }, indent=2) + '\n', encoding='utf-8')
            (bundle / 'README.txt').write_text(f'''RetePromo Shop Go · Demo locale ({platform})

Verifica i file con sha256sum -c SHA256SUMS (su macOS: shasum -a 256 -c SHA256SUMS).
Carica le immagini: docker load --input image.tar
Avvia la demo: docker compose up -d --wait --wait-timeout 180
Genera il codice di setup: docker compose exec app demo-shop admin:setup-code
Apri http://127.0.0.1:3300/setup e scegli se installare il catalogo di prova.
Imposta RETEPROMO_DEMO_PORT se la porta 3300 è occupata.
Ferma la demo con docker compose down. I dati rimangono nei volumi.
Per cancellare i dati della demo usa docker compose down --volumes.
''', encoding='utf-8')
            docker('image', 'save', '--output', bundle / 'image.tar', *(item['tag'] for item in images.values()))
            files = sorted(path for path in bundle.rglob('*') if path.is_file())
            (bundle / 'SHA256SUMS').write_text(''.join(f'{sha256(path)}  {path.relative_to(bundle)}\n' for path in files),
                                               encoding='utf-8')
            staged_archive = staging / archive.name
            with tarfile.open(staged_archive, 'w:gz', compresslevel=3) as stream:
                stream.add(bundle, arcname=bundle.name)
            staged_digest = staging / digest_file.name
            staged_digest.write_text(f'{sha256(staged_archive)}  {archive.name}\n', encoding='utf-8')
            os.link(staged_archive, archive)
            try:
                os.link(staged_digest, digest_file)
            except OSError:
                archive.unlink()
                raise
    finally:
        if created_tags:
            docker('image', 'rm', *created_tags, capture=True, check=False)
    print(archive)
    print(digest_file)


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--output', type=Path, required=True, metavar='ARCHIVIO.tar.gz')
    build(parser.parse_args().output.resolve())
