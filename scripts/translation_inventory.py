"""Report translation candidates with source locations, without changing files."""
import collections
import json
import re
import subprocess
from translation_coverage import coverage

PAIR = re.compile(r"""\b(?:Text|localized|text|t)\(\s*(?:[\w.]+,\s*)?(['"])((?:\\.|(?!\1).)*?)\1,\s*(['"])((?:\\.|(?!\3).)*?)\3""")
ITALIAN = re.compile(r"""(?i)\b(?:il|gli|salva|annulla|modifica|elimina|inserisci|prodotto|ordine|carrello|seleziona|negozio|errore|impossibile|nessun|nessuna|lingua|password non|richiesto|obbligatorio|cliente)\b|[àèìòù]""")
SCHEMA = re.compile(r'(?i)locale|english|italian|_en\b|translation')
pairs = collections.defaultdict(lambda: collections.defaultdict(list))
candidates = {}
schema = {}
code = {}
for path in subprocess.check_output(['git', 'ls-files', '-z', '--', '*.go', '*.vue', '*.ts', '*.html', '*.js', '*.sql', '*.tmpl', '*.tsx']).decode().split('\0'):
    if not path or path.endswith('_test.go') or path.startswith(('tests/', 'vendor/')):
        continue
    with open(path, encoding='utf8') as source:
        for i, line in enumerate(source, 1):
            location = f'{path}:{i}'
            if path.startswith('database/migrations/'):
                if SCHEMA.search(line):
                    schema[location] = line.strip()
                continue
            code[location] = line.strip()
            for match in PAIR.finditer(line):
                pairs[match[4]][match[2]].append(location)
            if ITALIAN.search(PAIR.sub('', line)) and not line.lstrip().startswith('//'):
                candidates[location] = line.strip()
report = {
    **coverage('\n'.join(code.values()), code),
    'pairs': pairs,
    'conflicts': [key for key, values in pairs.items() if len(values) > 1],
    'repeated': [key for key, values in pairs.items() if sum(map(len, values.values())) > 1],
    'italian_candidates': candidates,
    'schema': schema,
}
print(json.dumps({**report, 'counts': {k: len(v) for k, v in report.items()}}, ensure_ascii=False, indent=2))
