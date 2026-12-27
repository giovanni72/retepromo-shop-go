import { readFileSync, readdirSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { defineConfig } from 'vite-plus';
import { build, type Plugin, type UserConfig } from 'vite';
import { dirname, relative } from 'node:path';
import { buttonVariants } from '../../resources/js/components/buttonStyles';
import vue from '@vitejs/plugin-vue';
import tailwindcss from '@tailwindcss/vite';
import * as runtime from 'vue';
import * as inertia from '@inertiajs/vue3';

// Only bundle the dictionaries used by the configurator and its shared shop controls.
const moduleKeys = new Set<string>();
for (const filename of ['common', 'ui/shop', 'ui/configurator', 'ui/quote', 'locales/pairs']) {
    const source = new URL('../../resources/translations/' + filename + '.json', import.meta.url);
    const entries = JSON.parse(readFileSync(source, 'utf8'));
    for (const [key, entry] of Object.entries(entries)) {
        moduleKeys.add((entry as { id?: string }).id ?? key);
    }
}

const pilot = process.env.PILOT_ONLY === 'true';
// Vue and Inertia must share the shop's reactivity, router and injection context.
const shared = new Map<string, object>([
    ['vue', runtime],
    ['@inertiajs/vue3', inertia],
]);
const images = readdirSync(new URL('./ui/print-positions/', import.meta.url)).filter((name) =>
    /^\d{3}\.(webp|png|jpg)$/.test(name),
);
function config(mode: string, styles: Plugin[] = []): UserConfig {
    return {
        root: fileURLToPath(new URL('.', import.meta.url)),
        publicDir: false,
        resolve: {
            alias: {
                './guideCatalog': fileURLToPath(new URL('./ui/guideCatalog.ts', import.meta.url)),
                '@': fileURLToPath(new URL('../../resources/js', import.meta.url)),
            },
        },
        plugins: pilot
            ? []
            : [
                  vue(),
                  ...styles,
                  {
                      name: 'shop-runtime',
                      enforce: 'pre',
                      resolveId(id) {
                          if (shared.has(id)) return '\0shop:' + id;
                      },
                      load(id) {
                          if (/\/resources\/translations\/locales\/(fr|de|es)\.json$/.test(id)) {
                              const entries = JSON.parse(readFileSync(id, 'utf8'));
                              return JSON.stringify(
                                  Object.fromEntries(Object.entries(entries).filter(([key]) => moduleKeys.has(key))),
                              );
                          }
                          if (!id.startsWith('\0shop:')) return;
                          const key = id.slice(6);
                          const names = Object.keys(shared.get(key)!).filter(
                              (name) => name !== 'default' && /^[a-zA-Z_$][\w$]*$/.test(name),
                          );
                          return (
                              'export const {' +
                              names.join(',') +
                              '}=globalThis.__shopRuntime[' +
                              JSON.stringify(key) +
                              '];'
                          );
                      },
                  },
              ],
        define: {
            __positionFiles: JSON.stringify(Object.fromEntries(images.map((name) => [name.slice(0, 3), name]))),
            'import.meta.env.PILOT_VERSION': JSON.stringify(process.env.PILOT_VERSION ?? '4.0.0'),
            'process.env.NODE_ENV': JSON.stringify('production'),
        },
        build: {
            outDir: 'assets',
            emptyOutDir: false,
            lib: {
                entry: pilot ? 'pilot.ts' : mode === 'admin' ? 'ui/admin.ts' : 'ui/index.ts',
                formats: ['es'],
                fileName: () => (mode === 'admin' ? 'admin.js' : 'pilot.js'),
                cssFileName: mode === 'admin' ? 'admin' : 'pilot',
            },
        },
    };
}

function sources(ids: Iterable<string>) {
    return [...ids]
        .filter(
            (id) =>
                id.startsWith('/') &&
                !id.includes('/node_modules/') &&
                !id.includes('?') &&
                /\.(vue|[cm]?[jt]sx?)$/.test(id),
        )
        .sort();
}

// Resolve aliases, nested components and lazy imports before Tailwind processes the entry CSS.
export default defineConfig(async ({ mode }) => {
    if (pilot) return config(mode);
    const files = new Set<string>();
    const graph = config(mode, [
        {
            name: 'configurator-graph',
            generateBundle() {
                for (const file of sources(this.getModuleIds())) files.add(file);
            },
        },
    ]);
    await build({
        ...graph,
        mode,
        configFile: false,
        logLevel: 'error',
        build: { ...graph.build, write: false, minify: false },
    });

    const css = fileURLToPath(new URL(mode === 'admin' ? './ui/admin.css' : './ui/module.css', import.meta.url));
    const directives = [...files].map((file) => '@source ' + JSON.stringify(relative(dirname(css), file)) + ';');
    // ButtonLink strips the button-only enabled: prefix at runtime.
    if ([...files].some((file) => file.endsWith('/ButtonLink.vue'))) {
        const hover = Object.values(buttonVariants)
            .flatMap((value) => value.split(' '))
            .filter((token) => token.startsWith('enabled:'))
            .map((token) => token.slice('enabled:'.length));
        directives.push('@source inline("' + [...new Set(hover)].join(' ') + '");');
    }
    return config(mode, [
        {
            name: 'configurator-sources',
            enforce: 'pre',
            load(id) {
                if (id === css) return readFileSync(css, 'utf8') + directives.join('\n');
            },
        },
        ...tailwindcss(),
        {
            name: 'configurator-css-check',
            enforce: 'post',
            generateBundle(_, bundle) {
                const missing = sources(this.getModuleIds()).filter((file) => !files.has(file));
                if (missing.length) this.error('Sorgenti Tailwind mancanti: ' + missing.join(', '));
                const asset = bundle[mode === 'admin' ? 'admin.css' : 'pilot.css'];
                if (asset?.type !== 'asset' || !/\.form-field\s*\{/.test(String(asset.source)))
                    this.error('Stile dei campi quantità assente dal CSS del configuratore');
            },
        },
    ]);
});
