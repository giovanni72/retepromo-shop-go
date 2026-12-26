import { readFileSync, readdirSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { defineConfig } from 'vite-plus';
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
export default defineConfig(({ mode }) => ({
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
              tailwindcss(),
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
}));
