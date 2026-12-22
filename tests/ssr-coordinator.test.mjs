import test from 'node:test';
import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { mkdtemp, mkdir, writeFile, copyFile, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { once } from 'node:events';

async function run(t, code) {
    const dir = await mkdtemp(join(tmpdir(), 'ssr-test-'));
    t.after(() => rm(dir, { recursive: true, force: true }));
    await mkdir(join(dir, 'assets'));
    await copyFile(new URL('../scripts/ssr-coordinator.mjs', import.meta.url), join(dir, 'app.mjs'));
    await writeFile(join(dir, 'assets/renderer-main.js'), code);
    await writeFile(
        join(dir, 'cpu.cjs'),
        `require('node:os').availableParallelism = () => 1;
require('node:module').syncBuiltinESMExports();`,
    );
    const child = spawn(process.execPath, ['--require', './cpu.cjs', 'app.mjs'], {
        cwd: dir,
        timeout: 8000,
    });
    let logs = '';
    child.stderr.on('data', (data) => (logs += data));
    const [status] = await once(child, 'close');
    return { status, logs };
}

test('SSR replaces a failed renderer and honours a worker shutdown request', async (t) => {
    const result = await run(
        t,
        `
        const id = require('node:cluster').worker.id;
        console.error('worker', id);
        if (id === 1) process.exit(1);
        process.send('shutdown');
    `,
    );
    assert.equal(result.status, 0, result.logs);
    assert.match(result.logs, /worker 1\nworker 2/);
});

test('SSR stops after repeated failures instead of restarting indefinitely', async (t) => {
    const result = await run(t, 'process.exit(1)');
    assert.equal(result.status, 1, result.logs);
    assert.match(result.logs, /Repeated SSR worker failures/);
});
