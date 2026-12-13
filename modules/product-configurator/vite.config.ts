import { fileURLToPath } from 'node:url';
import { defineConfig } from 'vite-plus';

export default defineConfig({
    root: fileURLToPath(new URL('.', import.meta.url)),
    publicDir: false,
    define: {
        'import.meta.env.PILOT_VERSION': JSON.stringify(process.env.PILOT_VERSION ?? ''),
        'process.env.NODE_ENV': JSON.stringify('production'),
    },
    build: {
        outDir: 'assets',
        emptyOutDir: false,
        lib: { entry: 'pilot.ts', formats: ['es'], fileName: () => 'pilot.js', cssFileName: 'pilot' },
    },
});
