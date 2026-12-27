import assert from 'node:assert/strict';
import { readFileSync, readdirSync } from 'node:fs';
import { createRequire } from 'node:module';
import { isAbsolute, resolve } from 'node:path';
import test from 'node:test';
import { compile } from '@tailwindcss/node';
import { Scanner } from '@tailwindcss/oxide';
import { buttonClasses, buttonVariants } from '../resources/js/components/buttonStyles.ts';

const { build } = createRequire(import.meta.url)('vite');
const base = resolve('resources/css');
const stylesheet = readFileSync(resolve(base, 'app.css'), 'utf8');
const compiler = await compile(stylesheet, { base, onDependency() {} });
const scanner = new Scanner({ sources: compiler.sources });
const tokens = scanner.scan();
const scanned = new Set(scanner.files);

await test('Tailwind scans every base HTML template and client and SSR dependency', async () => {
    for (const template of readdirSync('resources/views', { recursive: true }).filter((path) =>
        path.endsWith('.html'),
    )) {
        assert.ok(scanned.has(resolve('resources/views', template)), template);
    }
    for (const ssr of [false, true]) {
        const files = new Set();
        const result = await build({
            logLevel: 'error',
            build: { write: false, ssr },
            plugins: [
                {
                    name: 'check-base-sources',
                    generateBundle() {
                        for (const id of this.getModuleIds()) {
                            if (
                                !isAbsolute(id) ||
                                id.includes('?') ||
                                id.includes('/node_modules/') ||
                                !/\.(vue|[cm]?[jt]sx?)$/.test(id)
                            )
                                continue;
                            files.add(id);
                        }
                    },
                },
            ],
        });
        assert.ok(files.has(resolve('resources/js/app.ts')));
        assert.deepEqual(
            [...files].filter((file) => !scanned.has(file)),
            [],
        );
        if (ssr) continue;
        const css = [result]
            .flat()
            .flatMap((b) => b.output)
            .filter((asset) => asset.fileName.endsWith('.css'))
            .map((asset) => asset.source)
            .join('\n');
        assert.ok(css.includes('.antialiased{'));
        for (const variant of Object.keys(buttonVariants)) {
            const [classes] = buttonClasses(variant, 'md', false, true);
            for (const token of classes.split(' ').filter((token) => token.startsWith('hover:'))) {
                const selector = '.' + token.replaceAll(':', '\\:') + ':hover';
                assert.ok(css.includes(selector), selector);
            }
        }
    }
});

await test('Every custom palette shade used by utilities or CSS variables exists', () => {
    const theme = readFileSync(resolve(base, 'theme.css'), 'utf8');
    const shades = new Set([...theme.matchAll(/--color-([a-z]+-\d+)\s*:/g)].map((m) => m[1]));
    const names = new Set([...shades].map((shade) => shade.split('-')[0]));
    const missing = new Set();
    function check(text) {
        for (const [, name, number] of text.matchAll(/-([a-z]+)-(\d+)\b/g)) {
            const shade = name + '-' + number;
            if (names.has(name) && !shades.has(shade)) missing.add(shade);
        }
    }
    for (const token of tokens) check(token);
    for (const file of [...scanned, resolve(base, 'app.css'), resolve(base, 'theme.css')]) {
        for (const [ref] of readFileSync(file, 'utf8').matchAll(/var\(\s*--color-[a-z]+-\d+/g)) check(ref);
    }
    assert.deepEqual([...missing], []);
});
