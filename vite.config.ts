import { fileURLToPath } from 'node:url';
import { readFileSync, readdirSync } from 'node:fs';
import inertia from '@inertiajs/vite';
import tailwindcss from '@tailwindcss/vite';
import vue from '@vitejs/plugin-vue';
import laravel from 'laravel-vite-plugin';
import { defineConfig, lazyPlugins } from 'vite-plus';
import { buttonVariants } from './resources/js/components/buttonStyles';

// A shared key must also work in the storefront before any admin page has been rendered.
function interfaceKeys() {
    const root = new URL('./resources/translations/', import.meta.url);
    const ui = readdirSync(new URL('ui/', root))
        .filter((name) => name.endsWith('.json') && name !== 'configurator.json')
        .map((name) => 'ui/' + name);
    const shared = new Set<string>();
    const panel = new Set<string>();
    for (const file of [...ui, 'common.json', 'login.json', 'locales/pairs.json']) {
        const keys = file.startsWith('ui/admin') ? panel : shared;
        const dictionary = JSON.parse(readFileSync(new URL(file, root), 'utf8'));
        for (const [key, value] of Object.entries(dictionary)) keys.add((value as { id?: string }).id ?? key);
    }
    for (const key of shared) panel.delete(key);
    return { admin: panel, shared };
}
export default defineConfig({
    resolve: {
        alias: {
            './bundledPhrases.ts': fileURLToPath(new URL('./resources/js/composables/pagePhrases.ts', import.meta.url)),
        },
    },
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
            name: 'localized-phrases',
            enforce: 'pre',
            load(id) {
                const match = id.match(/\/translations\/locales\/(fr|de|es)\.json\?scope=(admin|shared)$/);
                if (!match) return;
                const file = id.split('?')[0];
                this.addWatchFile(file);
                const entries = JSON.parse(readFileSync(file, 'utf8'));
                const keys = interfaceKeys()[match[2] === 'admin' ? 'admin' : 'shared'];
                const lines = Object.entries(entries).filter(([key]) => keys.has(key));
                return 'export default ' + JSON.stringify(Object.fromEntries(lines)) + ';';
            },
        },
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
        {
            name: 'button-link-styles',
            enforce: 'pre',
            load(id) {
                if (id !== fileURLToPath(new URL('./resources/css/app.css', import.meta.url))) return;
                // ButtonLink removes the enabled: guard because links never match :enabled.
                const linkClasses = Object.values(buttonVariants)
                    .flatMap((variant) => variant.split(' '))
                    .filter((token) => token.startsWith('enabled:'))
                    .map((token) => token.slice('enabled:'.length));
                return readFileSync(id, 'utf8') + '\n@source inline("' + [...new Set(linkClasses)].join(' ') + '");';
            },
        },
        tailwindcss(),
    ]),
    ssr: { noExternal: true },
    server: {
        host: 'localhost',
        watch: { ignored: ['**/storage/**'] },
    },
});
