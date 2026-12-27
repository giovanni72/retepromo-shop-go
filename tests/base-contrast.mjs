import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { join } from 'node:path';

const { chromium } = createRequire(import.meta.url)('playwright');
const build = process.argv[2] ?? 'public/build';
const manifest = JSON.parse(readFileSync(join(build, 'manifest.json'), 'utf8'));
const css = join(build, manifest['resources/css/app.css'].file);

// Reuse the production class bindings without signing in or creating live orders.
function classes(file, pattern) {
    const match = readFileSync('resources/js/' + file + '.vue', 'utf8').match(pattern);
    assert.ok(match, file);
    return match[1];
}
const active = classes('components/orders/OrderFilters', /class="([^"]*aria-\[current=page\][^"]*)"/);
const payment = classes('pages/Shop/Orders/Show', /href="#payment"\s+class="([^"]+)"/);
const save = classes('components/LanguageRegistry', /<button class="([^"]+)" :disabled="form.processing"/);
const language = classes('pages/Admin/Settings/Translations', /language === code \? '([^']+)'/);
const kind = classes('pages/Admin/Settings/EntryTranslations', /k === filters.kind \? '([^']+)'/);
const browser = await chromium.launch({ executablePath: process.env.CHROMIUM_PATH });
try {
    const page = await browser.newPage();
    await page.addStyleTag({ path: css });
    async function check(context, wrapper, controls) {
        const ratios = await page.evaluate(
            ({ wrapper, controls }) => {
                document.body.innerHTML = wrapper;
                const host = document.body.querySelector('main');
                // Resolve computed colours (including color-mix) to sRGB before measuring.
                const ctx = document.createElement('canvas').getContext('2d', { willReadFrequently: true });
                function luminance(color) {
                    ctx.clearRect(0, 0, 1, 1);
                    ctx.fillStyle = color;
                    ctx.fillRect(0, 0, 1, 1);
                    const [r, g, b, a] = ctx.getImageData(0, 0, 1, 1).data;
                    if (a !== 255) throw Error('Expected opaque colour, got ' + color);
                    const linear = (v) => (v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4);
                    return 0.2126 * linear(r / 255) + 0.7152 * linear(g / 255) + 0.0722 * linear(b / 255);
                }
                return controls.map(([tag, classes, current]) => {
                    const el = document.createElement(tag);
                    el.className = classes;
                    if (current) el.setAttribute('aria-current', 'page');
                    host.append(el);
                    const style = getComputedStyle(el);
                    const a = luminance(style.color),
                        b = luminance(style.backgroundColor);
                    return (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05);
                });
            },
            { wrapper, controls },
        );
        for (const [i, ratio] of ratios.entries())
            assert.ok(ratio >= 4.5, context + ' ' + controls[i][1] + ' ' + ratio);
        console.log(context, ratios.map((r) => r.toFixed(2)).join(' '));
    }
    for (const theme of ['default', 'essential']) {
        for (const palette of ['retepromo', 'forest', 'ocean', 'clay']) {
            await check(
                theme + ' ' + palette,
                '<main class="store-shell" data-palette="' + palette + '" data-theme="' + theme + '"></main>',
                [
                    ['a', active, true],
                    ['a', payment],
                ],
            );
        }
    }
    for (const area of ['admin-content', 'shop-console']) {
        await check(area, '<div class="admin-content"><main class="' + area + '"></main></div>', [
            ['button', save],
            ['a', language],
            ['a', kind],
        ]);
    }
    const registry = readFileSync('resources/js/components/LanguageRegistry.vue', 'utf8');
    const field = registry.match(/<label[^>]*>\s*{{ tr\('Importa registro'.*?}}[\s\S]*?<\/label>/);
    assert.ok(field, 'Registro lingue');
    for (const width of [320, 360, 390, 1440]) {
        await page.setViewportSize({ width, height: 800 });
        for (const text of ['Importa registro', 'Import registry']) {
            const fits = await page.evaluate(
                (html) => {
                    document.body.innerHTML = '<main class="admin-content p-8 text-sm">' + html + '</main>';
                    const input = document.querySelector('input[type=file]');
                    const box = input.getBoundingClientRect();
                    return box.width > 0 && box.right <= document.querySelector('main').clientWidth - 32;
                },
                field[0].replace(/{{.*?}}/, text),
            );
            assert.ok(fits, text + ' a ' + width + 'px');
        }
        for (const label of ['Completa pagamento', 'Visualizza coordinate bancarie']) {
            await page.evaluate(
                ({ classes, label }) => {
                    document.body.innerHTML =
                        '<main class="store-shell p-8" data-palette="retepromo" data-theme="default"><div class="flex flex-wrap"></div></main>';
                    const link = document.createElement('a');
                    link.className = classes;
                    link.textContent = label;
                    document.querySelector('main div').append(link);
                },
                { classes: payment, label },
            );
            assert.ok(
                await page
                    .locator('a')
                    .evaluate(
                        (link) =>
                            link.scrollWidth <= link.clientWidth &&
                            link.getBoundingClientRect().right <= innerWidth - 32 - (innerWidth < 640 ? 80 : 0),
                    ),
            );
        }
    }
} finally {
    await browser.close();
}
