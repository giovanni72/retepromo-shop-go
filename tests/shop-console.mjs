import assert from 'node:assert/strict';
import { createRequire } from 'node:module';
import { readFile } from 'node:fs/promises';

const { chromium } = createRequire(import.meta.url)('playwright');
const manifest = JSON.parse(await readFile('public/build/manifest.json', 'utf8'));
const app = manifest['resources/js/app.ts'];
const html = (data) =>
    `<!doctype html><html lang="it"><head><meta name="viewport" content="width=device-width">${app.css.map((file) => `<link rel="stylesheet" href="/build/${file}">`).join('')}</head><body><script data-page="app" type="application/json">${JSON.stringify(data)}</script><div id="app"></div><script type="module" src="/build/${app.file}"></script></body></html>`;
const contract = { customer: '', code: '', contact: '', plan: 'Pro', starts: '2026-01-01', ends: '2027-01-31' };
const store = (i, domain, name, patch = {}) => ({
    nodeId: 'local',
    generation: 1,
    revision: 1,
    reference: String(i).repeat(32),
    domain,
    url: 'https://' + domain,
    name,
    email: 'titolare@' + domain,
    status: 'active',
    commercial: 'Attivo',
    storefront: '',
    smtpReady: true,
    healthAt: '2026-12-21T07:00:00Z',
    createdAt: '2026-01-10T10:00:00Z',
    modules: [],
    contract: { ...contract, version: 1, quotaMiB: 0, included: [], trial: false },
    database: { checkedAt: '2026-12-21T07:00:00Z', applied: 142, added: 0 },
    ...patch,
});
const stores = [
    store(1, 'demo.test', 'Demo'),
    store(2, 'luna.test', 'Moda Luna', {
        modules: ['stripe'],
        stripeConfigured: true,
        database: { checkedAt: '2026-12-21T07:00:00Z', applied: 141, added: 0, failure: 'Migrazione non riuscita' },
    }),
    store(3, 'bassi.test', 'Ferramenta Bassi', { status: 'assisted', commercial: 'In scadenza' }),
];
const remote = {
    ...store(4, 'sole.test', 'Ceramiche Sole'),
    node: 'vps2',
    release: '0.4.0',
    space: { used: 5242880, limit: 10485760 },
    backup: '2026-12-21T02:00:00Z',
    seen: '2026-12-21T07:00:00Z',
    stale: false,
    moving: false,
};
const node = (id, name, shops, patch = {}) => ({
    id,
    name,
    online: true,
    status: 'active',
    alerts: [],
    backups: [],
    monthlyCents: 0,
    shops,
    maxShops: 0,
    budget: 72,
    release: '0.4.0',
    domains: [],
    freeMiB: 600,
    resources: { cpu: 1, totalRAM: 2048, availableRAM: 1024, diskMiB: 1024 },
    ...patch,
});
const data = {
    component: 'Admin/Shops',
    url: '/admin/shops',
    version: 'test',
    props: {
        name: 'RetePromo',
        admin: { name: 'Gestore', owner: true },
        shopNetwork: true,
        adminPermissions: [],
        errors: {},
        fleet: true,
        stores,
        nodes: [node('local', 'VPS centrale', 3), node('vps2', 'VPS due', 1, { domains: ['sole.test'] })],
        moves: [],
        creations: [],
        available: [],
        stripeAvailable: true,
        paypalAvailable: false,
        labels: { stripe: 'Stripe' },
        release: '0.4.0',
        target: 142,
        centralReady: true,
    },
};
const browser = await chromium.launch({ executablePath: process.env.CHROMIUM_PATH });
try {
    for (const width of [375, 1440]) {
        const page = await browser.newPage({ viewport: { width, height: 900 } });
        page.setDefaultTimeout(5000);
        const errors = [];
        page.on('pageerror', (err) => errors.push(err.message));
        const posts = [];
        await page.route('**/*', (route) => {
            const req = route.request();
            const url = new URL(req.url());
            if (url.origin !== 'https://shop.test') return route.abort();
            if (url.pathname.startsWith('/build/assets/')) return route.fulfill({ path: 'public' + url.pathname });
            if (req.method() !== 'GET') posts.push([url.pathname, req.postDataJSON()]);
            if (url.pathname === '/admin/shops') return route.fulfill({ contentType: 'text/html', body: html(data) });
            if (url.pathname === '/admin/shops/directory') return route.fulfill({ json: [remote] });
            if (url.pathname === '/admin/shops/health') return route.fulfill({ json: stores[0] });
            if (url.pathname === '/admin/shops/storefront') return route.fulfill({ json: { storefront: 'suspended' } });
            if (url.pathname === '/admin/shops/remote')
                return route.fulfill({ json: { message: 'Servizi operativi' } });
            if (url.pathname === '/admin/shops/transfers') return route.fulfill({ json: {} });
            if (url.pathname === '/admin/shops/recommendation') return route.fulfill({ json: { proposal: null } });
            return route.fulfill({ json: [] });
        });
        const shot = async (name) => {
            if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/${name}-${width}.png` });
        };
        const fits = async () =>
            assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), 'overflow');
        await page.goto('https://shop.test/admin/shops');
        const tree = page.getByRole('navigation', { name: 'Negozi e infrastruttura' });
        const log = page.getByRole('log');
        await tree.getByRole('button', { name: /sole.test/ }).waitFor();
        await log.getByText('Nessuna operazione').waitFor();
        await shot('panoramica');
        await fits();

        const search = page.getByRole('searchbox', { name: 'Cerca negozi' });
        await search.fill('moda');
        assert.equal(await tree.getByRole('button', { name: /^Apri / }).count(), 1);
        await search.press('Enter');
        await page.getByRole('article', { name: 'Dettaglio di Moda Luna' }).waitFor();
        assert.match(page.url(), /negozio=luna\.test/);
        await shot('negozio');
        await fits();
        await page.getByRole('button', { name: 'Gestisci moduli' }).click();
        await page.getByText('Moduli di luna.test').waitFor();
        await shot('moduli');
        await search.fill('');
        await tree.getByLabel('Filtra per stato').selectOption('errors');
        assert.equal(await tree.getByRole('button', { name: /^Apri / }).count(), 1);
        await tree.getByLabel('Filtra per stato').selectOption('');

        await tree.getByRole('button', { name: /demo.test/ }).click();
        await page.getByRole('button', { name: 'Verifica servizi' }).click();
        await log.getByText('demo.test: servizi verificati').waitFor();
        await page.getByRole('button', { name: 'Cambia stato' }).click();
        await page.getByLabel(/Stato di demo.test/).selectOption('suspended');
        await page.getByLabel('Password centrale').fill('prova');
        await page.getByRole('button', { name: 'Sospendi' }).click();
        await log.getByText('demo.test: vetrina sospesa').waitFor();
        await page.getByRole('button', { name: 'Riavvia negozio' }).click();
        await page.getByText('Conferma il riavvio').waitFor();
        await shot('riavvio');
        await fits();
        await page.getByRole('button', { name: 'Annulla' }).click();
        await page.getByRole('button', { name: 'Crea backup' }).click();
        assert.equal(await page.getByRole('combobox', { name: /^Negozio/ }).inputValue(), stores[0].reference);

        await tree.getByRole('button', { name: /sole.test/ }).click();
        await page.getByRole('button', { name: 'Verifica servizi' }).click();
        await page.getByLabel('Password del proprietario').fill('prova');
        await shot('remoto');
        await page.locator('form button[type=submit]:visible').click();
        await log.getByText('sole.test: Servizi operativi').waitFor();
        assert.equal(posts.at(-1)[1].Command.Action, 'check');
        await page.getByRole('button', { name: 'Trasferisci' }).click();
        await page.getByText('Trasferisci sole.test').waitFor();
        assert.match(page.url(), /nodo=vps2/);
        await page.getByLabel('Destinazione').selectOption('local');
        await page.getByLabel('Password del proprietario').fill('prova');
        await shot('trasferimento');
        await fits();
        await page.getByRole('button', { name: 'Conferma trasferimento' }).click();
        await log.getByText('sole.test: trasferimento avviato').waitFor();
        const move = posts.find(([path]) => path === '/admin/shops/transfers')[1];
        assert.deepEqual([move.Source, move.Target, move.Domain], ['vps2', 'local', 'sole.test']);

        await page.goto('https://shop.test/admin/shops?tab=attivita');
        await log.getByText('demo.test: vetrina sospesa').waitFor();
        assert.doesNotMatch(await page.evaluate(() => sessionStorage.getItem('shop-console')), /prova/);
        assert.deepEqual(errors, []);
        await page.close();
        console.log('Shop console OK', width);
    }
} finally {
    await browser.close();
}
