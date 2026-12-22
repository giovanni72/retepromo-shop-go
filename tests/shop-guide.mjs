import assert from 'node:assert/strict';
import { createRequire } from 'node:module';
import { readFile } from 'node:fs/promises';

const { chromium } = createRequire(import.meta.url)('playwright');
const manifest = JSON.parse(await readFile('public/build/manifest.json', 'utf8'));
const app = manifest['resources/js/app.ts'];
const html = (dashboard) =>
    `<!doctype html><html lang="it"><head><meta name="viewport" content="width=device-width">${app.css.map((file) => `<link rel="stylesheet" href="/build/${file}">`).join('')}</head><body><script data-page="app" type="application/json">${JSON.stringify(dashboard)}</script><div id="app"></div><script type="module" src="/build/${app.file}"></script></body></html>`;
const browser = await chromium.launch({ executablePath: process.env.CHROMIUM_PATH });
try {
    const context = await browser.newContext();
    const page = await context.newPage();
    const errors = [];
    context.on('weberror', (err) => errors.push(err.error().message));
    const shops = {
        component: 'Admin/Shops',
        url: '/admin/shops',
        version: 'test',
        props: {
            admin: { name: 'Gestore', owner: true },
            shopNetwork: true,
            adminPermissions: [],
            stores: [],
            errors: {},
            creations: [],
            available: [],
            labels: {},
            release: 'test',
            target: 1,
            centralReady: true,
        },
    };

    const translations = new Set();
    context.on('request', (request) => {
        const match = request.url().match(/guides\.(en|de|es|fr)-/);
        if (match) translations.add(match[1]);
    });
    await context.route('**/*', (route) => {
        const url = new URL(route.request().url());
        if (url.origin !== 'https://shop.test') return route.abort();
        if (url.pathname.startsWith('/build/assets/')) return route.fulfill({ path: 'public' + url.pathname });
        if (url.pathname === shops.url) return route.fulfill({ contentType: 'text/html', body: html(shops) });
        if (url.pathname === '/admin/shops/guide')
            return route.fulfill({
                contentType: 'text/html',
                body: html({
                    component: 'Admin/ShopGuide',
                    url: url.pathname,
                    version: 'test',
                    props: { errors: {}, adminLocale: url.searchParams.get('lang') ?? 'it' },
                }),
            });
        return route.abort();
    });
    context.setDefaultTimeout(5000);
    await page.goto('https://shop.test/admin/shops');
    const opened = context.waitForEvent('page');
    await page.getByRole('link', { name: /Guida SaaS/ }).click();
    const guide = await opened;
    await guide.getByRole('heading', { name: 'Guida SaaS' }).waitFor();
    assert.equal(page.url(), 'https://shop.test/admin/shops');
    assert.equal(await guide.evaluate(() => window.opener === null), true);
    for (const width of [375, 1440]) {
        await guide.setViewportSize({ width, height: 900 });
        for (const [text, id] of [
            ['Riprendi annullamento', 'annullamento'],
            ['Verifica assegnazione', 'assegnazione-dominio'],
            ['SHOPS_TRANSFER_RETENTION_DAYS', 'archivi-trasferimento'],
        ]) {
            await guide.getByRole('searchbox').fill(text);
            const topic = guide.locator('#' + id);
            await topic.getByRole('button').click();
            await topic.getByText(text, { exact: false }).first().waitFor();
            await topic.getByRole('button').click();
        }
        await guide.getByRole('searchbox').fill('shops_node_aliases');
        assert.equal(await guide.locator('article').count(), 1);
        await guide.getByRole('link', { name: 'Creare un negozio' }).click();
        await guide.locator('#steps-creazione').waitFor();
        await guide.getByRole('button', { name: 'Espandi tutto' }).click();
        assert.ok(await guide.evaluate(() => document.documentElement.scrollWidth <= innerWidth));
        await guide.getByRole('button', { name: 'Chiudi tutto' }).click();
        await guide.getByRole('link', { name: 'Nuovi VPS e nodi' }).click();
        await guide.locator('#steps-server').waitFor();
        await guide.reload();
        await guide.locator('#steps-server').waitFor();
    }
    assert.equal(translations.size, 0);
    await guide.goto('https://shop.test/admin/shops/guide?lang=fr');
    await guide.getByRole('link', { name: 'Créer une boutique' }).click();
    await guide.locator('#steps-creazione').waitFor();
    assert.deepEqual([...translations], ['fr']);
    assert.deepEqual(errors, []);
} finally {
    await browser.close();
}
