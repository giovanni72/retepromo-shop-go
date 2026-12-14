"""Summarize the cgroup measurements without keeping HTTP logs or URLs."""
import json
import sys
from pathlib import Path


def summarize(result):
    samples = result["Samples"]
    peak = lambda key: max(s[key] for s in samples)
    mib = 1024**2
    return [
        f"{result['CPU']}/{2*result['CPU']}",
        result['Shops'], result['Requests'], result['Errors'],
        f"{result['Rate']:.1f}", f"{result['P95']:.1f}", f"{result['P99']:.1f}",
        f"{result['HotAloneP95']:.1f} → {result['HotP95']:.1f}",
        f"{result['OtherP95']:.1f}",
        f"{samples[0]['Memory']/mib:.0f} → {peak('Memory')/mib:.0f}",
        f"{peak('Anonymous')/mib:.0f}", f"{result['DBBytes']/mib:.0f}",
        peak('Connections'), peak('Resident'), result['Background'],
    ]


def main():
    source, target = map(Path, sys.argv[1:])
    rows = []
    for cpu in [2, 4, 8, 16]:
        lines = (source / f"{cpu}cpu.log").read_text().splitlines()
        if 'PASS' not in lines:
            raise ValueError(f"Serie incompleta per {cpu} CPU")
        for line in lines:
            if line.startswith("MEASURE "):
                rows.append(json.loads(line.removeprefix("MEASURE ")))
    expected = [(cpu, n) for cpu in [2, 4, 8, 16] for n in [10, 25, 50, 100]]
    if [(r['CPU'], r['Shops']) for r in rows] != expected:
        raise ValueError("Matrice incompleta")
    target.mkdir(parents=True, exist_ok=True)
    (target / 'samples.json').write_text(json.dumps(rows, indent=2) + '\n')
    print('| CPU/GiB | Negozi | Richieste | Errori | OK/s | P95 | P99 | P95 A | P95 altri | RAM | Anonima | DB | Conn. | Pool | Cicli |')
    print('|' + '---:|' * 15)
    for row in rows:
        print('| ' + ' | '.join(map(str, summarize(row))) + ' |')
    for key in ['Requests', 'Errors', 'WrongShop', 'MissingSSR', 'BackgroundErrors']:
        print(key, sum(r[key] for r in rows), file=sys.stderr)


if __name__ == '__main__':
    main()
