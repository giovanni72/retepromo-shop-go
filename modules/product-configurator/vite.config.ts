import { readdirSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { defineConfig } from 'vite-plus';
import vue from '@vitejs/plugin-vue';
import tailwindcss from '@tailwindcss/vite';
import * as runtime from 'vue';
import * as inertia from '@inertiajs/vue3';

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
    resolve: { alias: { '@': fileURLToPath(new URL('../../resources/js', import.meta.url)) } },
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
