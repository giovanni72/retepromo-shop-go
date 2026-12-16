import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { createRequire } from 'node:module';
import { join } from 'node:path';

const { chromium } = createRequire(import.meta.url)('playwright');
const [dir, build = 'public/build'] = process.argv.slice(2);
const manifest = JSON.parse(await readFile(join(build, 'manifest.json'), 'utf8'));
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
            const page = await browser.newPage({ viewport: { width: 1440, height: 1000 } });
            page.on('pageerror', (err) => errors.push(err.message));
            await page.route('**/*', (route) => {
                const url = new URL(route.request().url());
                if (url.origin !== 'https://shop.test') return route.abort();
                if (route.request().isNavigationRequest())
                    return route.fulfill({ contentType: 'text/html', body: document });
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
                assert.equal(await page.locator('#product-quote').count(), Number(ready));
                assert.equal(await page.locator('a[href="#product-quote"]').count(), Number(ready));
            } else {
                const group = page.locator('aside details').filter({ hasText: 'Personalizzazioni' });
                assert.equal(await group.count(), Number(ready));
                assert.deepEqual(
                    await group.locator('a').evaluateAll((links) => links.map((link) => link.pathname)),
                    ready
                        ? ['types', 'positions', 'codes', 'tiers', 'matrix'].map(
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
                        await page.getByRole('button', { name: 'Salva preferenza file grafici' }).isVisible(),
                        true,
                    );
                }
            }
            console.log(state, view, 'OK');
            await page.close();
        }
    }
} finally {
    await browser.close();
}
