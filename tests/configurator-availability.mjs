import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { createRequire } from 'node:module';
import { join } from 'node:path';

const { chromium } = createRequire(import.meta.url)('playwright');
const [dir, build = 'public/build'] = process.argv.slice(2);
const manifest = JSON.parse(await readFile(join(build, 'manifest.json'), 'utf8'));

function singleAxisProduct(html, kind, configure = () => {}) {
    return html.replace(
        /(<script data-page="app" type="application\/json">)(.*?)(<\/script>)/s,
        (_, start, json, end) => {
            const data = JSON.parse(json);
            const { props } = data;
            const axis = props.axes.find((item) => item.kind === kind);
            const index = axis.position - 1;
            props.axes = [{ ...axis, position: 1 }];
            props.selection.values = [props.selection.values[index]];
            for (const variant of props.variants) variant.value_ids = [variant.value_ids[index]];
            configure(props);
            // Keep translated HTML from closing the Inertia data script.
            return start + JSON.stringify(data).replaceAll('<', '\\u003c') + end;
        },
    );
}

const browser = await chromium.launch({ executablePath: process.env.CHROMIUM_PATH });
try {
    for (const state of ['ready', 'absent']) {
        for (const view of ['product', 'settings']) {
            const html = await readFile(join(dir, state + '-' + view + '.html'), 'utf8');
            // Keep the HTTP response's Inertia data, but use the isolated build being tested.
            const document = html
                .replace(/<link rel="modulepreload"[^>]+>|<script type="module"[^>]+><\/script>/g, '')
                .replace(
                    '</head>',
                    '<script type="module" src="/build/' + manifest['resources/js/app.ts'].file + '"></script></head>',
                );
            const errors = [];
            let navigationHtml = document;
            let expired = false;
            let writes = 0;
            let cartPosts = 0;
            const page = await browser.newPage({ viewport: { width: 1440, height: 1000 } });
            page.on('pageerror', (err) => errors.push(err.message));
            await page.route('**/*', (route) => {
                const url = new URL(route.request().url());
                if (url.origin !== 'https://shop.test') return route.abort();
                if (route.request().method() === 'POST' && url.pathname === '/cart/items') cartPosts++;
                if (route.request().method() === 'POST' && url.pathname === '/admin/settings') writes++;
                if (route.request().isNavigationRequest())
                    return route.fulfill({ contentType: 'text/html', body: navigationHtml });
                if (url.pathname.endsWith('/current'))
                    return route.fulfill({ status: expired ? 409 : 200, body: url.pathname.split('/').at(-2) });
                if (/\/module-assets\/product-configurator\/[a-f0-9]{64}\/pilot\.(js|css)$/.test(url.pathname))
                    return route.fulfill({
                        path: join(
                            'modules/product-configurator/assets',
                            url.pathname
                                .split('/')
                                .pop()
                                .replace('pilot', view === 'settings' ? 'admin' : 'pilot'),
                        ),
                    });
                if (/^\/build\/assets\/[\w.-]+$/.test(url.pathname))
                    return route.fulfill({ path: join(build, url.pathname.slice(7)) });
                return route.abort();
            });
            await page.goto(
                'https://shop.test' +
                    (view === 'product' ? '/products/maglia-stampa' : '/admin/settings?section=storefront'),
            );
            await page.waitForLoadState('networkidle');
            assert.deepEqual(errors, []);
            const ready = state === 'ready';
            if (view === 'product') {
                assert.equal(await page.locator('form[action="/cart/items"]').count(), 1);
                const direct = page.locator('#cart-quantity');
                assert.ok(await page.getByText('Minimo 2 pezzi · Confezioni da 2 pezzi', { exact: true }).isVisible());
                const add = page.locator('form[action="/cart/items"] button[type="submit"]').first();
                const error = page.locator('#cart-quantity-error');
                await direct.fill('1');
                await add.click();
                assert.equal(await direct.inputValue(), '1');
                assert.equal(await error.innerText(), 'Inserisci almeno 2 pezzi, in multipli di 2.');
                await direct.fill('7');
                await direct.press('Enter');
                assert.equal(await direct.inputValue(), '7');
                assert.ok(await error.isVisible());
                await direct.fill('8');
                assert.equal(await error.count(), 0);
                assert.equal(await direct.getAttribute('max'), '100');
                await direct.fill('102');
                assert.equal(await direct.inputValue(), '100');
                assert.ok(await page.getByText('Limite raggiunto · 100').isVisible());
                await direct.fill('2');
                assert.equal(await page.getByText('Limite raggiunto · 100').count(), 0);
                assert.equal(await page.locator('#product-quote').count(), Number(ready));
                assert.equal(await page.locator('a[href="#product-quote"]').count(), Number(ready));
                if (ready) {
                    const wizard = page.locator('#product-quote');
                    await wizard.getByRole('button', { name: /Fornitura neutra/ }).click();
                    const table = wizard.locator('.quantity-grid');
                    await table.waitFor();
                    assert.equal(await table.locator('tbody tr').count(), 2);
                    assert.equal(await table.locator('tbody td').count(), 4);
                    assert.equal(await table.locator('input').count(), 2);
                    const blue = table.getByRole('spinbutton', { name: 'Quantità Blu / L' });
                    await blue.fill('3');
                    assert.equal(
                        await wizard.getByRole('alert').innerText(),
                        'Controlla minimi, multipli e quantità totale - inserire 2 o multipli.',
                    );
                    await blue.fill('101');
                    assert.equal(await blue.inputValue(), '100');
                    assert.ok(await table.getByText('Limite raggiunto · 100').isVisible());
                    await blue.fill('4');
                    assert.equal(await table.getByText('Limite raggiunto · 100').count(), 0);
                    await page.setViewportSize({ width: 390, height: 844 });
                    await table.waitFor({ state: 'detached' });
                    assert.equal(await wizard.getByRole('spinbutton').inputValue(), '4');
                    await wizard.getByRole('spinbutton').fill('120');
                    assert.equal(await wizard.getByRole('spinbutton').inputValue(), '100');
                    assert.ok(await wizard.getByText('Limite raggiunto · 100').isVisible());
                    await wizard.getByRole('spinbutton').fill('6');
                    await page.setViewportSize({ width: 1440, height: 1000 });
                    assert.equal(await blue.inputValue(), '6');
                    for (const [kind, names] of [
                        ['color', ['Blu', 'Nero']],
                        ['list', ['L', 'M']],
                    ]) {
                        navigationHtml = singleAxisProduct(document, kind);
                        await page.setViewportSize({ width: 1440, height: 1000 });
                        await page.reload();
                        await wizard.getByRole('button', { name: /Fornitura neutra/ }).click();
                        const inputs = wizard.getByRole('spinbutton');
                        assert.equal(await inputs.count(), 2);
                        assert.equal(await wizard.locator('button[aria-pressed]').count(), 0);
                        for (const [index, name] of names.entries()) {
                            await wizard
                                .getByRole('spinbutton', { name: 'Quantità ' + name, exact: true })
                                .fill(String(index + 4));
                        }
                        await page.setViewportSize({ width: 390, height: 844 });
                        assert.deepEqual(await inputs.evaluateAll((els) => els.map((el) => el.value).sort()), [
                            '4',
                            '5',
                        ]);
                    }
                    navigationHtml = singleAxisProduct(document, 'color', (props) => {
                        props.packs = 6;
                        props.firstQuantity = 6;
                        props.configurator.in_cart_by_variant = {
                            [props.variants[0].id]: 12,
                            [props.variants[1].id]: 96,
                        };
                    });
                    await page.reload();
                    await wizard.getByRole('button', { name: /Fornitura neutra/ }).click();
                    const input = wizard.getByRole('spinbutton', { name: 'Quantità Blu' });
                    await input.fill('90');
                    assert.equal(await input.inputValue(), '84');
                    assert.ok(await wizard.getByRole('spinbutton', { name: 'Quantità Nero' }).isDisabled());
                    navigationHtml = singleAxisProduct(document, 'color', (props) => {
                        delete props.configurator.stock_by_variant;
                        props.quantityLimits = {};
                    });
                    await page.reload();
                    await direct.fill('150');
                    assert.equal(await direct.inputValue(), '150');
                    await direct.fill('151');
                    await add.click();
                    assert.equal(await direct.inputValue(), '151');
                    assert.ok(await error.isVisible());
                    await wizard.getByRole('button', { name: /Fornitura neutra/ }).click();
                    await input.fill('150');
                    assert.equal(await input.inputValue(), '150');
                }
            } else {
                const group = page.locator('aside details').filter({ hasText: 'Personalizzazioni' });
                assert.equal(await group.count(), Number(ready));
                assert.deepEqual(
                    await group.locator('a').evaluateAll((links) => links.map((link) => link.pathname)),
                    ready
                        ? ['types', 'positions', 'codes', 'tiers', 'lists', 'matrix'].map(
                              (key) => '/admin/catalog/customizations/' + key,
                          )
                        : [],
                );
                assert.equal(await page.locator('aside a[href="/admin/catalog/customizations"]').count(), 0);
                assert.equal(await page.locator('#artwork-required').count(), Number(ready));
                const general = page.locator('form[action="/admin/settings"]');
                assert.equal(await general.evaluate((form) => new FormData(form).has('artwork_required')), false);
                if (ready) {
                    const field = page.locator('#artwork-required');
                    assert.equal(await field.isVisible(), true);
                    assert.equal(await field.evaluate((select) => select.form === null), true);
                    assert.equal(
                        await page
                            .getByRole('button', { name: /Salva preferenza file grafici|Salva layout quantità/ })
                            .count(),
                        0,
                    );
                    await field.selectOption('false');
                    await page.locator('#quantity-layout').selectOption('swatches');
                    await page.getByRole('tab', { name: 'Generale' }).click();
                    const saving = page.waitForRequest(
                        (req) => req.method() === 'POST' && req.url().endsWith('/admin/settings'),
                    );
                    await page.getByRole('button', { name: 'Salva impostazioni' }).click();
                    const values = new URLSearchParams((await saving).postData());
                    assert.equal(values.get('quantity_layout'), 'swatches');
                    assert.equal(values.get('section'), 'general');
                    assert.equal(values.get('artwork_required'), 'false');
                    assert.match(values.get('configurator_version'), /^[a-f0-9]{64}$/);
                    await page.waitForLoadState('networkidle');
                    await page.getByRole('tab', { name: 'Vetrina' }).click();
                    await field.selectOption('false');
                    await page.getByRole('tab', { name: 'Generale' }).click();
                    expired = true;
                    await page.getByRole('button', { name: 'Salva impostazioni' }).click();
                    await page.getByRole('alert').filter({ hasText: 'Ricarica la pagina' }).waitFor({ timeout: 3000 });
                    assert.equal(writes, 1);
                }
            }
            assert.deepEqual(errors, []);
            assert.equal(cartPosts, 0);
            console.log(state, view, 'OK');
            await page.close();
        }
    }
} finally {
    await browser.close();
}
