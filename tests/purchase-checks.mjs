import assert from 'node:assert/strict';
import { createRequire } from 'node:module';
import { readFile } from 'node:fs/promises';

const { chromium } = createRequire(import.meta.url)('playwright');
const manifest = JSON.parse(await readFile('public/build/manifest.json', 'utf8'));
const app = manifest['resources/js/app.ts'];
const screen = {
    component: 'Admin/Diagnostics',
    url: '/admin/diagnostics',
    version: 'test',
    props: {
        name: 'Forma',
        admin: { name: 'Anna', owner: true },
        adminPermissions: [
            'operations.read',
            'products.read',
            'payment_methods.read',
            'shipping.read',
            'promotions.read',
        ],
        errors: {},
        report: {
            infrastructure: [{ label: 'Database', status: 'ok', message: 'Connessione riuscita' }],
            commerce: [],
            checked_at: '2026-12-26T10:00:00Z',
        },
        purchaseCheck: { status: 'unknown', checked_at: null, stale: true, issues: 0 },
        simulation: {
            countries: ['IT'],
            country: 'IT',
            groups: [],
            methods: [
                { id: 1, name: 'Corriere', countries: ['IT'], shipping: true },
                { id: 2, name: 'Carta', countries: [], shipping: false },
            ],
        },
    },
};
const html = `<!doctype html><html lang="it"><head><meta name="viewport" content="width=device-width">${app.css.map((file) => `<link rel="stylesheet" href="/build/${file}">`).join('')}</head><body><script data-page="app" type="application/json">${JSON.stringify(screen)}</script><div id="app"></div><script type="module" src="/build/${app.file}"></script></body></html>`;
const browser = await chromium.launch({ executablePath: process.env.CHROMIUM_PATH });
try {
    for (const width of [375, 1440]) {
        const page = await browser.newPage({ viewport: { width, height: 820 } });
        page.setDefaultTimeout(5000);
        const errors = [],
            writes = [];
        page.on('pageerror', (err) => errors.push(err.message));
        await page.route('**/*', async (route) => {
            const req = route.request(),
                url = new URL(req.url());
            if (url.origin !== 'https://shop.test') return route.abort();
            if (url.pathname.startsWith('/build/assets/')) return route.fulfill({ path: 'public' + url.pathname });
            if (req.method() !== 'GET') writes.push(url.pathname);
            if (url.pathname === screen.url) return route.fulfill({ contentType: 'text/html', body: html });
            if (url.pathname.endsWith('/purchases'))
                return route.fulfill({
                    json: {
                        status: 'limited',
                        stale: false,
                        issues: 1,
                        checked_at: '2026-12-26T10:01:00Z',
                        details: {
                            currency: 'EUR',
                            findings: [{ code: 'samples', level: 'limited', detail: '0 / 1' }],
                            samples: [
                                {
                                    country: 'IT',
                                    quantity: 1,
                                    code: 'A1',
                                    goods: '1000',
                                    shipping: 'Corriere',
                                    fee: '0',
                                    payments: [],
                                },
                            ],
                            probes: [
                                {
                                    country: 'IT',
                                    method: 'Carta',
                                    kind: 'minimum',
                                    amount: '5000',
                                    fee: '0',
                                    allowed: true,
                                },
                            ],
                        },
                    },
                });
            if (url.pathname.endsWith('/products'))
                return route.fulfill({
                    json: [
                        { product_id: 7, variant_id: 15, name: 'Borsa', code: 'A1', minimum: 2, packs: 2, stock: 20 },
                    ],
                });
            if (url.pathname.endsWith('/preview')) {
                const data = req.postDataJSON();
                assert.deepEqual(data.items, [{ product_id: 7, variant_id: 15, quantity: 4 }]);
                assert.equal(data.account, 'registered');
                const totals = { gross: '4000', net: '3279', tax: '721' };
                return route.fulfill({
                    json: {
                        currency: 'EUR',
                        total: totals,
                        goods: totals,
                        lines: [{ code: 'A1', quantity: 4, rate: 2200, price: '1000', promo: '0' }],
                        group: '0',
                        discount: '0',
                        mode: 'inclusive',
                        methods: [],
                        required: ['email'],
                    },
                });
            }
            return route.abort();
        });
        await page.goto('https://shop.test' + screen.url);
        const click = (name) => page.getByRole('button', { name, exact: true }).click();
        await click('Esegui verifica completa');
        await page.getByText('Con limitazioni', { exact: true }).waitFor();
        await page.getByText('Prove delle soglie', { exact: false }).click();
        await page.getByRole('tab', { name: 'Infrastruttura' }).click();
        await page.getByText('Connessione riuscita').waitFor();
        await page.getByRole('tab', { name: 'Verifica acquisti' }).click();
        await page.getByRole('searchbox').fill('borsa');
        await click('Cerca');
        await page.getByRole('button', { name: /Borsa/ }).click();
        const qty = page.getByRole('spinbutton');
        assert.equal(await qty.inputValue(), '2');
        await qty.fill('4');
        await page.getByLabel('Profilo cliente').selectOption('registered');
        await click('Esegui simulazione');
        await page.getByText('Acquisto possibile', { exact: true }).waitFor();
        assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth), true);
        await qty.fill('6');
        await page.getByText('Acquisto possibile', { exact: true }).waitFor({ state: 'hidden' });
        assert.deepEqual(errors, []);
        assert.deepEqual(writes, ['/admin/diagnostics/purchases', '/admin/diagnostics/preview']);
        await page.close();
        console.log('Verifica acquisti', width, 'OK');
    }
} finally {
    await browser.close();
}
