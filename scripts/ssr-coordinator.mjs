import cluster from 'node:cluster';
import { availableParallelism } from 'node:os';
import { fileURLToPath } from 'node:url';

cluster.setupPrimary({ exec: fileURLToPath(new URL('./assets/renderer-main.js', import.meta.url)) });
let stopping = false;
let failures = [];

function stop(status) {
    if (stopping) return;
    stopping = true;
    process.exitCode = status;
    for (const worker of Object.values(cluster.workers)) worker.kill();
    setTimeout(() => {
        for (const worker of Object.values(cluster.workers)) worker.process.kill('SIGKILL');
    }, 5000).unref();
}

cluster.on('message', (_, message) => {
    if (message === 'shutdown') stop(0);
});
cluster.on('exit', () => {
    if (stopping) return;
    const now = Date.now();
    failures = failures.filter((time) => now - time < 30000);
    failures.push(now);
    if (failures.length > 3) {
        console.error('Repeated SSR worker failures');
        stop(1);
        return;
    }
    cluster.fork();
});
process.on('SIGTERM', () => stop(0));
process.on('SIGINT', () => stop(0));
for (let i = 0; i < availableParallelism(); i++) cluster.fork();
