"""Run from the OrbStack shop root. Only temporary copies receive probes and GC."""
import argparse
from concurrent.futures import ThreadPoolExecutor
import http.client
import json
import os
from pathlib import Path
import re
import signal
import socket
import statistics
import subprocess
import tempfile
import time
import shutil

PROBE = """
const fs = require('node:fs');
process.on('SIGUSR2', () => {
    global.gc();
    global.gc();
    fs.writeFileSync('tmp' + process.pid, JSON.stringify(process.memoryUsage()));
    fs.renameSync('tmp' + process.pid, 'report' + process.pid);
});
"""
MIB = 1024 ** 2


def fixtures(host, routes):
    pages = []
    for route in routes:
        if not route.startswith('/') or route.startswith('//'):
            raise ValueError('Expected a local page path')
        conn = http.client.HTTPConnection('127.0.0.1', 8000, timeout=10)
        try:
            conn.request('GET', route, headers={'Host': host})
            response = conn.getresponse()
            match = re.search(rb'<script[^>]+data-page=[^>]+>(.*?)</script>', response.read(), re.S)
            if response.status != 200 or not match:
                raise RuntimeError(f'Expected an Inertia page, HTTP {response.status}')
            pages.append(match[1])
        finally:
            conn.close()
    return pages


def snapshot(root, ids, collect=False):
    reports = [root / f'report{pid}' for pid in ids]
    if collect:
        for pid, path in zip(ids, reports):
            path.unlink(missing_ok=True)
            os.kill(pid, signal.SIGUSR2)
        for _ in range(100):
            time.sleep(.025)
            if all(p.exists() and p.stat().st_size for p in reports):
                break
        else:
            raise TimeoutError('Incomplete memory probe')
    processes = []
    for pid, path in zip(ids, reports):
        raw = Path(f'/proc/{pid}/smaps_rollup').read_text()
        fields = dict(re.findall(r'^(\w+):\s+(\d+)', raw, re.M))
        values = {k: int(fields[k]) / 1024 for k in ('Pss', 'Rss', 'Private_Dirty')}
        if collect:
            usage = json.loads(path.read_text())
            values.update({k: usage[k] / MIB for k in ('heapUsed', 'heapTotal', 'external')})
        processes.append({k: round(v, 2) for k, v in values.items()})
    return dict(total={k: round(sum(row[k] for row in processes), 2) for k in processes[0]},
                primary=processes[0], workers=processes[1:])


def benchmark(release, pages, args, root):
    shutil.copytree(release / 'bootstrap/ssr', root / 'ssr')
    (root / 'package.json').write_text('{"type":"module"}')
    probe = root / 'probe.cjs'
    probe.write_text(PROBE)
    with socket.socket() as sock:
        sock.bind(('127.0.0.1', 0))
        port = sock.getsockname()[1]
    entry = root / 'ssr/app.js'
    # Support the old Inertia cluster as well as a separate launcher.
    targets = [p for p in [entry, *(root / 'ssr/assets').glob('renderer-*.js')]
               if '"cluster": true' in p.read_text()]
    if len(targets) != 1 or targets[0].read_text().count('"cluster": true') != 1:
        raise ValueError('Unknown renderer layout')
    target = targets[0]
    target.write_text(target.read_text().replace('"cluster": true', f'"port": {port}, "cluster": true'))

    def request(body=None):
        conn = http.client.HTTPConnection('127.0.0.1', port, timeout=5)
        try:
            start = time.perf_counter()
            conn.request('POST' if body else 'GET', '/render' if body else '/health',
                         body, {'Content-Type': 'application/json'})
            response = conn.getresponse()
            data = json.loads(response.read())
            if response.status != 200 or (body and not data.get('body')):
                raise RuntimeError(f'Rendering failed, HTTP {response.status}')
            return (time.perf_counter() - start) * 1000
        finally:
            conn.close()

    proc = subprocess.Popen(['taskset', '-c', '0,1', args.node.resolve(), '--expose-gc',
                             '--require', probe, entry], cwd=root, stdout=subprocess.DEVNULL,
                            env={'NODE_ENV': 'production', 'PATH': os.environ['PATH']},
                            start_new_session=True)
    try:
        for _ in range(120):
            if proc.poll() is not None:
                raise RuntimeError('Renderer exited')
            try:
                request()
                break
            except OSError:
                time.sleep(.05)
        else:
            raise TimeoutError('No health response')
        time.sleep(.45)
        children = Path(f'/proc/{proc.pid}/task/{proc.pid}/children')
        ids = [proc.pid, *map(int, children.read_text().split())]
        if len(ids) != 3:
            raise RuntimeError('Expected two workers')
        result = dict(release=release.name, cold=snapshot(root, ids), baseline=snapshot(root, ids, True),
                      batches=[])
        done = 0
        with ThreadPoolExecutor(max_workers=args.concurrency) as pool:
            for count in args.batches:
                batch = [pages[((i + done) // 2) % len(pages)] for i in range(count)]
                times = sorted(map(request, batch) if args.concurrency == 1 else pool.map(request, batch))
                done += count
                if set(map(int, children.read_text().split())) != set(ids[1:]):
                    raise RuntimeError('Worker changed during run')
                sample = snapshot(root, ids, True)
                result['batches'].append(dict(requests=done, memory=sample,
                    mean=round(statistics.mean(times), 3), median=round(statistics.median(times), 3),
                    p95=round(times[int(.95 * count)], 3)))
                if sample['total']['Pss'] > 500:
                    raise RuntimeError('Test exceeded 500 MiB PSS at checkpoint')
        time.sleep(args.idle)
        result['idle'] = snapshot(root, ids)
        return result
    finally:
        try:
            os.killpg(proc.pid, signal.SIGTERM)
            proc.wait(timeout=5)
        except subprocess.TimeoutExpired:
            os.killpg(proc.pid, signal.SIGKILL)
            proc.wait()
        except ProcessLookupError:
            proc.wait()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('release', type=Path, nargs='+')
    parser.add_argument('--node', type=Path, required=True)
    parser.add_argument('--host', required=True)
    parser.add_argument('--page', action='append', required=True)
    parser.add_argument('--concurrency', type=int, choices=range(1, 17), default=1)
    parser.add_argument('--batches', type=int, nargs='+', default=[256, 768, 1024, 1024])
    parser.add_argument('--idle', type=int, default=10)
    args = parser.parse_args()
    if args.idle < 0 or min(args.batches) < 1:
        parser.error('Invalid batch size or idle time')
    pages = fixtures(args.host, args.page)
    runs = []
    for release in args.release:
        with tempfile.TemporaryDirectory() as tmp:
            runs.append(benchmark(release, pages, args, Path(tmp)))
    first = runs[0]['batches'][-1]
    for run in runs:
        last = run['batches'][-1]
        run['delta'] = dict(pss=round(last['memory']['total']['Pss'] - first['memory']['total']['Pss'], 2),
                            median=round(last['median'] - first['median'], 3))
    print(json.dumps(dict(concurrency=args.concurrency, runs=runs)))


if __name__ == '__main__':
    main()
