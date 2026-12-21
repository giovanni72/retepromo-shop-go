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
    for (const width of [375, 1440]) {
        const page = await browser.newPage({ viewport: { width, height: 900 } });
        const errors = [];
        page.on('pageerror', (err) => errors.push(err.message));
        const dashboard = {
            component: 'Admin/Dashboard',
            url: '/admin',
            version: 'test',
            props: {
                admin: { name: 'Test' },
                adminPermissions: ['media.read'],
                managedShop: true,
                errors: {},
            },
            deferredProps: { default: ['mediaSpace'] },
        };
        let space = { used: 9 * 1048576, limit: 10 * 1048576 };
        await page.route('**/*', async (route) => {
            const url = new URL(route.request().url());
            if (url.origin !== 'https://shop.test') return route.abort();
            if (url.pathname.startsWith('/build/assets/')) return route.fulfill({ path: 'public' + url.pathname });
            if (url.pathname !== '/admin') return route.abort();
            if (route.request().isNavigationRequest())
                return route.fulfill({
                    contentType: 'text/html',
                    body: html(dashboard),
                });
            assert.equal(route.request().headers()['x-inertia-partial-data'], 'mediaSpace');
            return route.fulfill({
                headers: { 'X-Inertia': 'true' },
                json: { component: dashboard.component, url: '/admin', version: 'test', props: { mediaSpace: space } },
            });
        });
        page.setDefaultTimeout(5000);
        await page.goto('https://shop.test/admin');
        const panel = page.getByRole('region', { name: 'Spazio media' });
        await panel.getByText('Spazio in esaurimento.').waitFor();
        assert.equal(await panel.getByRole('meter').getAttribute('aria-valuenow'), '90');
        await panel.getByText('1 MiB', { exact: true }).waitFor();
        for (const [next, message] of [
            [{ used: 11, limit: 10 }, 'Quota superata di 1 B.'],
            [null, 'Spazio temporaneamente non disponibile'],
            [{ used: 42, limit: 0 }, 'Senza limite'],
        ]) {
            space = next;
            await panel.getByRole('button', { name: 'Aggiorna' }).click();
            await panel.getByText(message).waitFor();
            assert.ok(await panel.evaluate((node) => node.scrollWidth <= node.clientWidth));
        }
        assert.equal(await panel.getByRole('meter').count(), 0);
        assert.deepEqual(errors, []);
        console.log('Dashboard media OK', width);
        await page.close();
        await checkNetwork(width);
    }
} finally {
    await browser.close();
}

async function checkNetwork(width) {
    const page = await browser.newPage({ viewport: { width, height: 900 } });
    page.setDefaultTimeout(5000);
    const errors = [];
    page.on('pageerror', (err) => errors.push(err.message));
    const stores = Array.from({ length: 22 }, (_, i) => ({
        reference: i.toString(16).padStart(32, '0'),
        name: 'Negozio ' + i,
        domain: 'shop' + i + '.test',
        url: 'https://shop' + i + '.test',
        status: 'active',
        createdAt: '2026-01-01',
        modules: [],
        contract: { quotaMiB: 10, included: [] },
        database: { added: 0, applied: 1 },
        storefront: '',
    }));
    const shops = {
        component: 'Admin/Shops',
        url: '/admin/shops?tab=spazio',
        version: 'test',
        props: {
            name: 'RetePromo',
            admin: { name: 'Gestore', owner: true },
            moves: [],
            nodes: [
                {
                    id: 'local',
                    name: 'Nodo locale',
                    online: true,
                    status: 'active',
                    alerts: [],
                    monthlyCents: 0,
                    shops: 22,
                    maxShops: 0,
                    budget: 75,
                    release: 'test',
                    domains: [],
                    freeMiB: 600,
                    resources: { cpu: 1, totalRAM: 2048, availableRAM: 1024, diskMiB: 1024 },
                    backups: [
                        {
                            kind: 'full',
                            domain: 'shop1.test',
                            started: '2026-12-19T13:00:00Z',
                            finished: '2026-12-19T13:01:00Z',
                            verified: '2026-12-19T13:01:00Z',
                            bytes: 1048576,
                            snapshot: 'a'.repeat(64),
                        },
                    ],
                },
            ],
            shopNetwork: true,
            adminPermissions: [],
            stores,
            errors: {},
            creations: [],
            available: [],
            labels: {},
            release: 'test',
            target: 1,
            centralReady: true,
        },
    };
    const batches = [];
    await page.route('**/*', async (route) => {
        const url = new URL(route.request().url());
        if (url.origin !== 'https://shop.test') return route.abort();
        if (url.pathname.startsWith('/build/assets/')) return route.fulfill({ path: 'public' + url.pathname });
        if (url.pathname === '/admin/shops') return route.fulfill({ contentType: 'text/html', body: html(shops) });
        if (url.pathname === '/admin/shops/archives') return route.fulfill({ json: [] });
        if (url.pathname !== '/admin/shops/media-space') return route.abort();
        const refs = url.searchParams.get('references').split(',');
        batches.push(refs.length);
        const data = {};
        for (const ref of refs) {
            const i = parseInt(ref, 16);
            data[ref] =
                i === 3
                    ? null
                    : {
                          used: (i === 21 ? 11 : i === 1 ? 10 : i === 2 ? 9 : 1) * 1048576,
                          limit: i === 0 ? 0 : 10 * 1048576,
                      };
        }
        return route.fulfill({ json: data });
    });
    await page.goto('https://shop.test/admin/shops?tab=spazio');
    const panel = page.getByRole('region', { name: 'Spazio media dei negozi' });
    await panel.getByText('Quota superata', { exact: true }).waitFor();
    assert.deepEqual(batches, [20, 2]);
    assert.ok(await panel.evaluate((node) => node.scrollWidth <= node.clientWidth));
    const rows = panel.getByRole('listitem');
    assert.match(await rows.first().innerText(), /Negozio 21/);
    const filter = panel.getByLabel('Filtra per consumo');
    await filter.selectOption('alerts');
    assert.equal(await rows.count(), 3);
    await panel.getByText('In esaurimento', { exact: true }).waitFor();
    await panel.getByText('Spazio esaurito', { exact: true }).waitFor();
    await filter.selectOption('missing');
    assert.match(await rows.first().innerText(), /shop3.test/);
    await filter.selectOption('unlimited');
    assert.match(await rows.first().innerText(), /Senza limite/);
    await filter.selectOption('all');
    await panel.getByLabel('Cerca per nome o dominio').fill('shop21.test');
    assert.equal(await rows.count(), 1);
    await panel.getByRole('button', { name: 'Aggiorna consumi' }).click();
    await panel.getByText('Quota superata', { exact: true }).waitFor();
    assert.deepEqual(batches, [20, 2, 20, 2]);
    await panel.getByRole('button', { name: /Negozio 21/ }).click();
    await page.locator('article:focus').waitFor();
    assert.equal(await page.locator('article:focus').getAttribute('id'), 'shop-' + stores[21].reference);
    assert.equal(new URL(page.url()).searchParams.get('negozio'), 'shop21.test');
    assert.deepEqual(errors, []);
    await page.getByRole('button', { name: 'Backup', exact: true }).click();
    await page.getByText('Verificato', { exact: true }).waitFor();
    await page.getByText('ID snapshot').click();
    await page.getByText('a'.repeat(64)).waitFor();
    await page.getByText('Copie archiviate').click();
    await page.getByText(/0 copie/).waitFor();
    await page.getByLabel('Password amministratore centrale').fill('test');
    await page.getByText('Ripristino', { exact: true }).click();
    await page.getByLabel('Dominio originale').waitFor();
    assert.equal(await page.getByLabel('Password amministratore centrale').inputValue(), '');
    assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth));
    await page.getByText('Backup completo', { exact: true }).click();
    assert.ok(await page.getByRole('button', { name: 'Crea backup' }).isDisabled());
    assert.equal(await page.locator('#recovery-notice').count(), 0);
    assert.deepEqual(errors, []);
    console.log('Network media and backup OK', width);
    await page.close();
}
