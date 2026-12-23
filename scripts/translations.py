"""Compile area dictionaries for the Laravel Go binary. English keys are the source text."""
import argparse
import json
import re
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]


def unique(pairs):
    values = {}
    for key, value in pairs:
        if key in values:
            raise ValueError(f"Chiave duplicata: {key}")
        values[key] = value
    return values


def placeholders(text):
    named = sorted(re.findall(r":[A-Za-z_][A-Za-z_0-9]*", text))
    ordered = re.findall(r"%[0-9]*(?:[.][0-9]+)?[sdvqfg%]|%", text)
    return named + ordered


def catalogs(source):
    result = {"it": {}, "en": {}}
    for path in sorted(source.glob("*.json")):
        messages = json.loads(path.read_text(encoding="utf8"), object_pairs_hook=unique)
        for key, entry in messages.items():
            if not key.strip() or key in result["it"]:
                raise ValueError(f"{path}: chiave vuota o già definita: {key}")
            contextual = isinstance(entry, dict) and set(entry) == set(result) and all(
                isinstance(value, str) for value in entry.values()
            )
            plural = isinstance(entry, dict) and not contextual
            if plural and (set(entry) != set(result) or ":count" not in placeholders(key)):
                raise ValueError(f"{path}: plurale incompleto: {key}")
            for locale, messages_out in result.items():
                if plural:
                    value = entry[locale]
                    if not isinstance(value, dict) or set(value) != {"one", "other"}:
                        raise ValueError(f"{path}: forme mancanti per {locale}: {key}")
                elif contextual:
                    value = entry[locale]
                else:
                    value = entry if locale == "it" else key
                for text in value.values() if plural else [value]:
                    if not isinstance(text, str) or not text.strip() or placeholders(text) != placeholders(key):
                        raise ValueError(f"{path}: testo o parametri non validi per {locale}: {key}")
                messages_out[key] = value
    if not result["it"]:
        raise ValueError("Dizionari assenti")
    return result


literal = r'("(?:[^"\\]|\\.)*"|`[^`]*`)'
# A sentence, not a header, a field name or a route: it needs a space between words.
sentence = r'("[^"\n]*[A-Za-zÀ-ÿ’\']{2,},? (?:[^"\\]|\\.)*")'

# Match literal error arguments, including formatted messages and multiline calls.
direct_message = re.compile(
    r'(?:(?<!func )\bInvalid\(\s*[^,()]+(?:\([^()]*\))?,|\binertia\.Flash\(\s*[^,]+,\s*"toast",)'
    r'\s*(?:fmt\.Sprintf\(\s*)?' + literal
    + r'|\.Add\(\s*(?:"[^"]*"|[a-z]\w*),\s*(?:fmt\.Sprintf\(\s*)?' + sentence
    + r'|"message":\s*(?:fmt\.Sprintf\(\s*)?' + sentence
    + r'|\.With\(\s*"[a-z_]*(?:notice|message|error|success)",\s*(?:fmt\.Sprintf\(\s*)?' + literal
)


def direct_messages():
    for folder in ("bootstrap", "handlers", "support", "mails"):
        for path in sorted((ROOT / folder).rglob("*.go")):
            if path.name.endswith("_test.go"):
                continue
            for match in direct_message.finditer(path.read_text(encoding="utf8")):
                yield f"{path.relative_to(ROOT)} {next(filter(None, match.groups()))}"


def check_direct_messages():
    messages = list(direct_messages())
    if messages:
        raise ValueError("Messaggi da tradurre con lang.Get o texts.Get:\n" + "\n".join(messages))


def missing_keys(source, constants, messages):
    """Return keys used by Go code that have no Italian source text."""
    lookup = r'\b(?:lang\.Get|texts\.Get|mailText)\(\s*[^,]+,\s*'
    for match in re.finditer(lookup + r'("(?:[^"\\]|\\.)*")', source):
        if json.loads(match[1]) not in messages:
            yield json.loads(match[1])
    for match in re.finditer(lookup + r'(?:[a-z]\w*\.)?([A-Za-z]\w*)\)', source):
        for value in constants.get(match[1], ()):
            if value not in messages:
                yield value


def check_handlers(messages):
    # Literal and constant keys in HTTP handlers are the application translation boundary.
    sources = {
        path: path.read_text(encoding="utf8")
        for folder in ("bootstrap", "handlers", "support", "mails")
        for path in (ROOT / folder).rglob("*.go")
        if not path.name.endswith("_test.go")
    }
    constants = {}
    declaration = re.compile(r'^(?:const\s+|\t)([A-Za-z]\w*)\s*=\s*("(?:[^"\\]|\\.)*")$', re.M)
    for source in sources.values():
        for name, value in declaration.findall(source):
            constants.setdefault(name, set()).add(json.loads(value))
    for path, source in sources.items():
        for key in missing_keys(source, constants, messages):
            raise ValueError(f"{path}: traduzione assente: {key}")


def check_pairs(pairs):
    # Bilingual calls show Italian or English in every other language unless the pair is registered.
    call = re.compile(r"""\b(?:t|tr|text)\(\s*'((?:[^'\\\n]|\\.)+)',\s*'((?:[^'\\\n]|\\.)+)',?\s*[,)]""")
    for path in sorted((ROOT / "resources/js").rglob("*")):
        if path.suffix not in (".vue", ".ts"):
            continue
        for italian, english in call.findall(path.read_text(encoding="utf8")):
            if italian != english and pairs.get(english) != italian:
                raise ValueError(f"{path}: coppia assente in pairs.json: {italian} / {english}")


interface_attribute = re.compile(
    r'''\s(?:[a-z]+-)*(?:label|title|placeholder|description|hint|alt|caption|empty|message|error)="([^"]+)"''')
interface_property = re.compile(
    r"""\b(?:label|title|text|hint|detail|description|placeholder)\s*[:=]\s*(?:[^,;'\n]*\?\s*)?'([^'\n]+)'""")
interface_node = re.compile(r"(?:>|\}\})([^<>{}]+)(?=<|\{\{)")
# The guide has its own dictionaries. The component gallery shows sample data.
interface_exceptions = {"shopGuide.ts", "ShopGuide.vue", "firstSteps.ts", "FirstStepGuide.vue", "Components.vue"}


def direct_labels(source, italian, template=True):
    script, start, body = source.partition("<template") if template else (source, "", "")
    found = interface_property.findall(source) + interface_attribute.findall(start + body) + interface_node.findall(body)
    return [text for text in (" ".join(value.split()) for value in found)
            if len(text) > 2 and text in italian]


def check_interface(pairs, messages):
    italian = {text for text in pairs.values()} | {text for text in messages.values() if isinstance(text, str)}
    english = set(pairs) | set(messages)
    for path in (ROOT / "resources/translations/ui").glob("*.json"):
        for key, entry in json.loads(path.read_text(encoding="utf8")).items():
            text = entry.get("it") if isinstance(entry, dict) else entry
            english.add(key)
            if isinstance(text, str):
                italian.add(text)
    failures = []
    for path in sorted((ROOT / "resources/js").rglob("*")):
        if path.suffix not in (".vue", ".ts") or path.name in interface_exceptions:
            continue
        labels = direct_labels(path.read_text(encoding="utf8"), italian - english, path.suffix == ".vue")
        failures += [f"{path.relative_to(ROOT)}: {text}" for text in labels]
    if failures:
        raise ValueError("Etichette italiane da tradurre con tr o text:\n" + "\n".join(failures))


def check_ui(source):
    ids = set()
    required = set()
    for path in sorted(source.glob("*.json")):
        messages = json.loads(path.read_text(encoding="utf8"), object_pairs_hook=unique)
        for key, entry in messages.items():
            required.add(entry.get("id", key) if isinstance(entry, dict) else key)
            if isinstance(entry, str):
                entry = {"it": entry, "en": key}
            if isinstance(entry, dict) and "id" in entry:
                identity = entry.pop("id")
                if not identity.startswith(path.stem + ".") or identity in ids:
                    raise ValueError(f"{path}: identificatore non valido {identity}")
                ids.add(identity)
            if not isinstance(entry, dict) or set(entry) != {"it", "en"} or not all(
                isinstance(value, str) and value.strip() for value in entry.values()
            ) or placeholders(entry["it"]) != placeholders(entry["en"]):
                raise ValueError(f"{path}: testo o parametri non validi: {key}")
    return required


def references(check):
    from collections import defaultdict
    literals = re.compile(r"""(?<![a-zA-Z])(['"])([^"'\n]{2,500})\1""")
    refs = defaultdict(set)
    for folder in ("resources/js", "handlers", "support", "mails", "modules"):
        for path in sorted((ROOT / folder).rglob("*")):
            if path.suffix not in (".go", ".vue", ".ts", ".html") or path.name.endswith("_test.go"):
                continue
            for _, literal in literals.findall(path.read_text(encoding="utf8")):
                refs[literal].add(str(path.relative_to(ROOT)))
    source = ROOT / "resources/translations"
    index = {}
    for path in [*sorted((source / "ui").glob("*.json")), *(source / name for name in ("login.json", "emails.json", "storefront.json"))]:
        for key, entry in json.loads(path.read_text(encoding="utf8")).items():
            identity = entry.get("id", key) if isinstance(entry, dict) else key
            if refs.get(key):
                index[identity] = sorted(refs[key])
    target = source / "ui-references.txt"
    data = json.dumps(index, ensure_ascii=False, sort_keys=True, indent=2) + "\n"
    if not target.exists() or target.read_text(encoding="utf8") != data:
        if check:
            raise SystemExit("Indice pagine non aggiornato. Eseguire npm run translations")
        target.write_text(data, encoding="utf8")


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    references(args.check)
    messages = catalogs(ROOT / "resources/translations")
    ui_keys = check_ui(ROOT / "resources/translations/ui")
    check_handlers(messages["it"])
    check_direct_messages()
    folder = ROOT / "resources/translations/locales"
    glossary = json.loads((folder / "glossary.json").read_text(), object_pairs_hook=unique)
    pairs = json.loads((folder / "pairs.json").read_text(), object_pairs_hook=unique)
    check_pairs(pairs)
    check_interface(pairs, messages["it"])
    for code in json.loads((folder / "registry.json").read_text(), object_pairs_hook=unique):
        if not re.fullmatch("[a-z]{2}", code):
            raise ValueError(f"Codice lingua non valido {code}")
        if code in messages:
            continue
        additions = json.loads((folder / f"{code}.json").read_text(), object_pairs_hook=unique)
        if code in {"fr", "de", "es"}:
            for term, translations in glossary.items():
                if additions.get(term) != translations[code]:
                    raise ValueError(f"Termine incoerente {code} {term}")
            required = {key for key, text in messages["it"].items() if isinstance(text, str)}
            missing = (required | pairs.keys() | ui_keys) - additions.keys()
            if missing:
                raise ValueError(f"Traduzioni mancanti {code} {sorted(missing)}")
        messages[code] = messages["it"].copy()
        for key, value in additions.items():
            if not isinstance(value, str) or not value.strip() or placeholders(key) != placeholders(value) or key.count("\n") != value.count("\n"):
                raise ValueError(f"Traduzione non valida {code} {key}")
            if key in messages["it"]:
                messages[code][key] = value
    for code, keys in json.loads((folder / "plurals.json").read_text(), object_pairs_hook=unique).items():
        for key, forms in keys.items():
            if not isinstance(messages[code].get(key), dict) or not forms.get("other") or any(
                category not in {"zero","one","two","few","many","other"} or placeholders(value) != placeholders(key)
                for category,value in forms.items()
            ):
                raise ValueError(f"Plurale non valido {code} {key}")
            messages[code][key] = forms
    for locale, data in messages.items():
        target = ROOT / "lang" / f"{locale}.json"
        if target.exists() and json.loads(target.read_text(encoding="utf8"), object_pairs_hook=unique) == data:
            continue
        if args.check:
            raise SystemExit(f"{target} non aggiornato. Eseguire npm run translations")
        target.write_text(json.dumps(data, ensure_ascii=False, sort_keys=True, indent=4) + "\n", encoding="utf8")


if __name__ == "__main__":
    main()
