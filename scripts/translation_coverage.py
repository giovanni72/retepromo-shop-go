"""Measure bundled source translations, excluding generated fallback copies."""
from collections import defaultdict
import json
from pathlib import Path
import re

ROOT = Path(__file__).resolve().parents[1] / "resources/translations"


def coverage(source, code, root=ROOT):
    def read(path):
        return json.loads(path.read_text(encoding="utf8"))

    registry = read(root / "locales/registry.json")
    extra = {c: read(root / f"locales/{c}.json") for c in registry if c not in {"it", "en"}}
    plurals = read(root / "locales/plurals.json")
    reserved = set(read(root / "locales/glossary.json")) | set(read(root / "locales/pairs.json"))
    areas, unused = {}, {}
    labels = defaultdict(dict)
    for path in sorted([*root.glob("*.json"), *root.glob("ui/*.json")]):
        area = str(path.relative_to(root).with_suffix(""))
        lines = read(path)
        keys = set(lines)
        for k, v in lines.items():
            labels[v.get("id", k) if isinstance(v, dict) else k][area] = v if isinstance(v, str) else v["it"]
        areas[area] = {}
        for c in registry:
            explicit = {k for k, v in lines.items() if c not in extra or
                        (v.get("id", k) if isinstance(v, dict) else k) in extra[c]
                        or k in plurals.get(c, {})}
            areas[area][c] = dict(total=len(keys), explicit=len(explicit),
                                  inherited=len(keys - explicit), missing=sorted(keys - explicit))
        unused[area] = sorted(k for k in keys if k not in source and json.dumps(k, ensure_ascii=False) not in source)
    return dict(coverage=areas, ambiguous={k: v for k,v in labels.items()
                if len({str(x) for x in v.values()}) > 1}, possibly_unused=unused,
                orphan_additions={c: sorted(set(d) - labels.keys() - reserved) for c,d in extra.items()},
                language_branches={loc: line for loc,line in code.items()
                if re.search(r'(?i)locale|language|english|italian|_en\b', line)
                and re.search(r'''[=!]=|\?|\b(?:switch|case|if)\b''', line)})
