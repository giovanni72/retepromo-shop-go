"""Read-only inventory of catalog media roots. Run once per mounted archive."""
import argparse
import hashlib
import json
from pathlib import Path


def inventory(root):
    seen = set()
    originals = set()
    bundles = set()
    result = dict(files=0, bytes=0, duplicate_bytes=0, originals=0,
                  duplicate_originals=0, identical_bundle_bytes=0, incomplete=0)
    for folder in sorted(root.iterdir()):
        if folder.is_symlink() or not folder.is_dir():
            continue
        bundle = []
        size = 0
        for path in sorted(folder.rglob('*')):
            if path.is_symlink() or not path.is_file():
                continue
            with path.open('rb') as stream:
                digest = hashlib.file_digest(stream, 'sha256').hexdigest()
            length = path.stat().st_size
            result['files'] += 1
            result['bytes'] += length
            size += length
            if digest in seen:
                result['duplicate_bytes'] += length
            seen.add(digest)
            name = path.relative_to(folder).as_posix()
            bundle.append((name, digest))
            if name == 'original':
                result['originals'] += 1
                result['duplicate_originals'] += digest in originals
                originals.add(digest)
        if not any(name == 'original' for name, _ in bundle):
            result['incomplete'] += 1
        elif tuple(bundle) in bundles:
            result['identical_bundle_bytes'] += size
        else:
            bundles.add(tuple(bundle))
    return result


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('root', type=Path)
    print(json.dumps(inventory(parser.parse_args().root), indent=2))
