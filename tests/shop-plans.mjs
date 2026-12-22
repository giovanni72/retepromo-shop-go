import assert from 'node:assert/strict';
import { createRequire } from 'node:module';
import { readFile } from 'node:fs/promises';

const { chromium } = createRequire(import.meta.url)('playwright');
const manifest = JSON.parse(await readFile('public/build/manifest.json', 'utf8'));
const app = manifest['resources/js/app.ts'];
const html = (data) =>
    `<!doctype html><html lang="it"><head><meta name="viewport" content="width=device-width">${app.css.map((file) => `<link rel="stylesheet" href="/build/${file}">`).join('')}</head><body><script data-page="app" type="application/json">${JSON.stringify(data)}</script><div id="app"></div><script type="module" src="/build/${app.file}"></script></body></html>`;
const browser = await chromium.launch({ executablePath: process.env.CHROMIUM_PATH });
try {
    for (const width of [375, 1440]) {
        const page = await browser.newPage({ viewport: { width, height: 900 } });
        page.setDefaultTimeout(4500);
        const errors = [];
        page.on('pageerror', (err) => errors.push(err.message));
        const pro = {
            visible: false,
            position: 2,
            terms: {
                name: 'Pro',
                trialDays: 30,
                rates: { monthly: { mode: 'fixed', cents: 9900 }, annual: { mode: 'fixed', cents: 99000 } },
                modules: { 'product-configurator': { mode: 'included' } },
                limits: { mediaMiB: { value: 20480, blocking: true, warningPercent: 90 } },
            },
        };
        const data = {
            component: 'Admin/Plans',
            url: '/admin/plans',
            version: 'test',
            props: {
                name: 'RetePromo',
                admin: { name: 'Gestore', owner: true },
                shopNetwork: true,
                adminPermissions: [],
                errors: {},
                plans: [],
                floor: 19900,
                settings: { minimumCents: 19900, defaultPlan: null, version: 1 },
                templates: { pro },
                labels: { 'product-configurator': 'Configuratore prodotti', 'central-catalog': 'Catalogo centrale' },
                available: { 'product-configurator': true },
            },
        };
        const posts = [];
        await page.route('**/*', (route) => {
            const r = route.request();
            const url = new URL(r.url());
            if (url.origin !== 'https://shop.test') return route.abort();
            if (url.pathname.startsWith('/build/assets/')) return route.fulfill({ path: 'public' + url.pathname });
            if (url.pathname === '/admin/plans/history')
                return route.fulfill({
                    json: [
                        {
                            ...data.props.plans[0].current,
                            revision: 1,
                            publishedAt: '2026-12-22T00:00:00Z',
                            publishedBy: 1,
                        },
                    ],
                });
            if (url.pathname !== '/admin/plans') return route.abort();
            if (r.method() === 'POST') {
                const b = r.postDataJSON();
                posts.push(b);
                if (b.action === 'draft')
                    data.props.plans = [
                        {
                            id: 1,
                            version: 1,
                            code: b.code,
                            draft: b.draft,
                            published: 0,
                            current: null,
                            archived: false,
                        },
                    ];
                if (b.action === 'publish')
                    Object.assign(data.props.plans[0], {
                        version: 2,
                        published: 1,
                        current: data.props.plans[0].draft,
                        draft: null,
                    });
                if (b.action === 'archive') data.props.plans[0].archived = true;
                return route.fulfill({ json: { id: 1, publicPending: b.action === 'publish' } });
            }
            if (r.headers()['x-inertia']) return route.fulfill({ headers: { 'X-Inertia': 'true' }, json: data });
            return route.fulfill({ contentType: 'text/html', body: html(data) });
        });
        const click = (name) => page.getByRole('button', { name, exact: typeof name === 'string' }).click();
        const checkWidth = async () =>
            assert.ok(
                await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth),
                'overflow ' + width,
            );
        await page.goto('https://shop.test/admin/plans');
        await checkWidth();
        await click('Usa modello Pro');
        await checkWidth();
        await click('Prezzi e prova');
        await page.getByLabel('Canone mensile').fill('119.50');
        await click('Limiti');
        await page.getByLabel('Limite Spazio').fill('30720');
        await click('Moduli ed extra');
        await page.getByLabel('Accesso Catalogo centrale').selectOption('extra');
        await page.getByLabel('Mensile · Catalogo centrale').fill('100');
        await page.getByLabel('Annuale · Catalogo centrale').fill('1400');
        await checkWidth();
        await click('Confronta');
        await checkWidth();
        await click('Salva bozza');
        await click('Verifica e pubblica');
        assert.equal(posts[0].draft.terms.rates.monthly.cents, 11950);
        assert.equal(posts[0].draft.terms.limits.mediaMiB.value, 30720);
        assert.equal(posts[0].draft.terms.modules['central-catalog'].prices.annual, 140000);
        await page.getByLabel('Password del centrale').fill('test');
        await click('Pubblica versione');
        await page.getByText(/Aggiornamento del sito pubblico in attesa/).waitFor();
        await click('Duplica');
        assert.equal(await page.getByLabel('Codice univoco').inputValue(), '');
        await click('Apri Pro · pro');
        await click('Storico');
        await page.locator('summary').filter({ hasText: 'Versione 1' }).click();
        await checkWidth();
        await click('Impostazioni');
        await page.getByLabel('Piano predefinito').selectOption('1');
        await page.getByLabel('Password del centrale').fill('test');
        await click('Salva impostazioni');
        await page.getByText('Impostazioni salvate.', { exact: true }).waitFor();
        assert.equal(posts[2].settings.defaultPlan, 1);
        await click('Apri Pro · pro');
        await checkWidth();
        await click('Archivia');
        await page.getByLabel('Password del centrale').fill('test');
        await click('Conferma archiviazione');
        await page.getByText('Piano archiviato.', { exact: true }).waitFor();
        assert.deepEqual(
            posts.map((p) => p.action),
            ['draft', 'publish', 'settings', 'archive'],
        );
        if (width === 1440) {
            const sidebar = page.locator('aside.admin-sidebar-surface');
            await click('Nascondi menu');
            await sidebar.waitFor({ state: 'hidden' });
            await page.reload();
            await page.getByRole('button', { name: 'Apri menu' }).waitFor();
            await sidebar.waitFor({ state: 'hidden' });
            await click('Apri menu');
            await sidebar.waitFor();
        }
        assert.deepEqual(errors, []);
        await page.close();
        console.log('Piani verificati a', width);
    }
} finally {
    await browser.close();
}
