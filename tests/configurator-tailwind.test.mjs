import assert from 'node:assert/strict';
import { dirname, resolve } from 'node:path';
import test from 'node:test';
import { compile } from '@tailwindcss/node';
import { Scanner } from '@tailwindcss/oxide';
import { createRequire } from 'node:module';
import { buttonVariants } from '../resources/js/components/buttonStyles.ts';

const configFile = resolve('modules/product-configurator/vite.config.ts');
const { build } = createRequire(configFile)('vite');

for (const [mode, entry, output] of [
    ['production', 'module', 'pilot'],
    ['admin', 'admin', 'admin'],
]) {
    await test('Configurator ' + mode + ' scans every imported component and emits its utilities', async () => {
        const scanned = new Set();
        const result = await build({
            configFile,
            mode,
            logLevel: 'error',
            build: { write: false },
            plugins: [
                {
                    name: 'verify-configurator-coverage',
                    enforce: 'pre',
                    transform: {
                        order: 'pre',
                        async handler(code, id) {
                            if (!id.endsWith('/product-configurator/ui/' + entry + '.css')) return;
                            const css = await compile(code, { base: dirname(id), onDependency() {} });
                            const scanner = new Scanner({ sources: css.sources });
                            scanner.scan();
                            for (const file of scanner.files) scanned.add(file);
                        },
                    },
                    generateBundle() {
                        for (const id of this.getModuleIds()) {
                            if (id.includes('?') || id.includes('/node_modules/') || !/\.(vue|ts|js)$/.test(id))
                                continue;
                            assert.ok(scanned.has(id), 'Missing Tailwind source: ' + id);
                        }
                    },
                },
            ],
        });
        const assets = [result].flat().flatMap((bundle) => bundle.output);
        const css = assets.find((asset) => asset.fileName === output + '.css').source;
        for (const selector of ['.form-field{', '.min-h-8{', '.enabled\\:hover\\:bg-zinc-50:enabled:hover']) {
            assert.ok(css.includes(selector), selector);
        }
        assert.equal(scanned.has(resolve('modules/product-configurator/ui/PrintPricingGuide.vue')), mode === 'admin');
        if (mode === 'admin') {
            assert.ok(css.includes('.list-disc{'));
            assert.ok(css.includes('.space-y-1>'));
            for (const variant of Object.values(buttonVariants)) {
                for (const token of variant.split(' ')) {
                    if (!token.startsWith('enabled:hover:')) continue;
                    const selector = '.hover\\:' + token.slice('enabled:hover:'.length) + ':hover';
                    assert.ok(css.includes(selector), selector);
                }
            }
        }
    });
}
