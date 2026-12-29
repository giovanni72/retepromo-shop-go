import assert from 'node:assert/strict';
import { createRequire } from 'node:module';
import { readFile } from 'node:fs/promises';

const { chromium } = createRequire(import.meta.url)('playwright');
const manifest = JSON.parse(await readFile('public/build/manifest.json', 'utf8'));
const app = manifest['resources/js/app.ts'];
const browser = await chromium.launch({ executablePath: process.env.CHROMIUM_PATH });
try {
    const page = await browser.newPage();
    page.setDefaultTimeout(5000);
    const errors = [];
    page.on('pageerror', (err) => errors.push(err.message));
    const props = {
        name: 'Negozio',
        admin: { name: 'Anna' },
        adminPermissions: [
            'overview.read',
            'orders.read',
            'customers.read',
            'products.read',
            'pages.read',
            'media.read',
        ],
        managedShop: true,
        errors: {},
        overview: {
            orders: { total: 8, payment: 2, shipment: 3 },
            customers: 84,
            recent_customers: 12,
            products: 2000,
            published_products: 1800,
            published_pages: 5,
        },
        informationProgress: { ready: 4, total: 5, review: true },
        mediaSpace: { used: 500, limit: 1000 },
        purchaseCheck: { status: 'limited', checked_at: '2026-01-02T10:00:00Z', issues: 1 },
        sales: {
            metric: 'amount',
            period: '7d',
            statuses: [{ id: 1, name_it: 'Completato' }],
            selected: [1],
            dates: Array.from({ length: 7 }, (_, i) => '2026-01-0' + (i + 1)),
            series: [{ currency: 'EUR', values: ['1000', '0', '0', '0', '0', '3500', '0'] }],
            time_zone: 'Europe/Rome',
        },
        recentOrders: [],
    };
    await page.route('**/*', (route) => {
        const url = new URL(route.request().url());
        if (url.origin !== 'https://shop.test') return route.abort();
        if (url.pathname.startsWith('/build/assets/')) return route.fulfill({ path: 'public' + url.pathname });
        if (url.pathname !== '/admin') return route.abort();
        const data = { component: 'Admin/Dashboard', url: '/admin', version: 'test', props };
        return route.fulfill({
            contentType: 'text/html',
            body: `<!doctype html><html lang="it"><head><meta name="viewport" content="width=device-width">${app.css.map((file) => `<link rel="stylesheet" href="/build/${file}">`).join('')}</head><body><script data-page="app" type="application/json">${JSON.stringify(data)}</script><div id="app"></div><script type="module" src="/build/${app.file}"></script></body></html>`,
        });
    });
    const main = page.getByRole('main');
    const heading = (name) => main.getByRole('heading', { name, exact: true });
    const link = (href) => main.locator(`a[href="${href}"]`);
    for (const width of [320, 375, 768, 1024, 1280, 1366, 1440, 2150]) {
        await page.setViewportSize({ width, height: 900 });
        await page.goto('https://shop.test/admin');
        await heading('Andamento vendite').waitFor();
        await main.getByRole('img').waitFor();
        assert.ok(
            await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth),
            'overflow at ' + width,
        );
        for (const target of [
            '/admin/orders',
            '/admin/orders?work=payment',
            '/admin/orders?work=shipment',
            '/admin/catalog/products?status=published',
            '/admin/catalog/products',
            '/admin/diagnostics',
            '/admin/media',
        ]) {
            await link(target).first().click({ trial: true });
        }
        assert.equal(
            await main.getByRole('meter', { name: 'Prodotti pubblicati sul totale' }).getAttribute('aria-valuenow'),
            '90',
        );
        await main.getByText('Tabella dati · EUR').click();
        assert.equal(await main.getByRole('row').count(), 8);
        console.log('Dashboard OK', width);
    }
    delete props.sales;
    delete props.recentOrders;
    props.adminPermissions = ['overview.read', 'products.read', 'pages.read', 'customers.read'];
    await page.reload();
    await heading('Catalogo').waitFor();
    assert.equal(await heading('Ordini').count(), 0);
    assert.equal(await heading('Andamento vendite').count(), 0);
    assert.equal(await link('/admin/media').count(), 0);
    assert.deepEqual(errors, []);
} finally {
    await browser.close();
}
