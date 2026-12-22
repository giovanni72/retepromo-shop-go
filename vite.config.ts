import { readFileSync } from 'node:fs';
import inertia from '@inertiajs/vite';
import tailwindcss from '@tailwindcss/vite';
import vue from '@vitejs/plugin-vue';
import laravel from 'laravel-vite-plugin';
import { defineConfig, lazyPlugins } from 'vite-plus';

export default defineConfig({
    lint: {
        ignorePatterns: ['modules/product-configurator/assets/**', 'public/**', 'bootstrap/ssr/**', 'storage/**'],
        options: { denyWarnings: true, typeAware: true, typeCheck: true },
    },
    fmt: {
        printWidth: 120,
        tabWidth: 4,
        singleQuote: true,
        ignorePatterns: ['**/*.md', 'resources/views/**'],
    },
    plugins: lazyPlugins(() => [
        laravel({
            input: ['resources/css/app.css', 'resources/js/app.ts'],
            refresh: false,
            detectTls: false,
        }),
        inertia({
            ssr: {
                host: '127.0.0.1',
                ...(process.env.CONFIGURATOR_PILOT_DIR ? { port: 0, cluster: false } : { cluster: true }),
            },
        }),
        {
            name: 'ssr-coordinator',
            apply: (_config, env) => Boolean(env.isSsrBuild && !process.env.CONFIGURATOR_PILOT_DIR),
            outputOptions(options) {
                return { ...options, entryFileNames: 'assets/renderer-main.js' };
            },
            generateBundle() {
                this.emitFile({
                    type: 'asset',
                    fileName: 'app.js',
                    source: readFileSync(new URL('./scripts/ssr-coordinator.mjs', import.meta.url), 'utf8'),
                });
            },
        },
        vue(),
        tailwindcss(),
    ]),
    ssr: { noExternal: true },
    server: {
        host: 'localhost',
        watch: { ignored: ['**/storage/**'] },
    },
});
