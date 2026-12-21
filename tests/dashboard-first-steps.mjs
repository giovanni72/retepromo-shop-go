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
        for (const assisted of [true, false]) {
            const page = await browser.newPage({ viewport: { width, height: 800 } });
            page.setDefaultTimeout(5000);
            const errors = [];
            page.on('pageerror', (err) => errors.push(err.message));
            const state = { assisted, welcomed: false, hidden: false, logoSkipped: false, taxesVerified: false };
            const progress = {
                identity: assisted,
                logo: false,
                email: false,
                shipping: false,
                payment: false,
                product: false,
            };
            const dashboard = {
                component: 'Admin/Dashboard',
                url: '/admin',
                version: 'test',
                props: {
                    name: 'Forma',
                    admin: { name: 'Anna', owner: true },
                    adminPermissions: ['settings.read'],
                    managedShop: true,
                    errors: {},
                    firstSteps: state,
                    setupProgress: progress,
                },
            };
            let welcomes = 0;
            await page.route('**/*', async (route) => {
                const req = route.request(),
                    url = new URL(req.url());
                if (url.origin !== 'https://shop.test') return route.abort();
                if (url.pathname.startsWith('/build/assets/')) return route.fulfill({ path: 'public' + url.pathname });
                if (url.pathname === '/admin/first-steps') {
                    const { action } = req.postDataJSON();
                    if (action === 'welcome') {
                        welcomes++;
                        state.welcomed = true;
                    }
                    if (action === 'verify-taxes') state.taxesVerified = true;
                    if (action === 'skip-logo') state.logoSkipped = true;
                    if (action === 'hide') state.hidden = true;
                    if (action === 'show') state.hidden = false;
                    return route.fulfill({ json: { changed: true } });
                }
                if (url.pathname !== '/admin') return route.abort();
                dashboard.url = url.pathname + url.search;
                if (req.isNavigationRequest())
                    return route.fulfill({ contentType: 'text/html', body: html(dashboard) });
                return route.fulfill({ headers: { 'X-Inertia': 'true' }, json: dashboard });
            });
            await page.goto('https://shop.test/admin');
            const dialog = page.getByRole('dialog');
            await dialog
                .getByText(assisted ? 'Il tuo negozio è pronto!' : 'Benvenuto nel tuo nuovo negozio!')
                .waitFor();
            assert.equal(await dialog.getByRole('link').getAttribute('href'), '/admin/settings?section=general');
            assert.ok(await dialog.evaluate((el) => el.scrollWidth <= el.clientWidth));
            await dialog.getByText('Esplora il pannello').click();
            const panel = page.getByRole('region', { name: 'Primi passi' });
            await panel.getByText('Salta', { exact: true }).click();
            await panel.getByText('Ripristina', { exact: true }).waitFor();
            await panel.getByText('Ho verificato', { exact: true }).click();
            await panel.getByText('Da rivedere', { exact: true }).waitFor();
            assert.equal(await panel.getByRole('progressbar').getAttribute('aria-valuenow'), assisted ? '4' : '3');
            assert.ok(await panel.evaluate((el) => el.scrollWidth <= el.clientWidth));
            await panel.getByText('Nascondi suggerimenti').click();
            await panel.waitFor({ state: 'hidden' });
            await page.goto('https://shop.test/admin?first_steps=1');
            await panel.getByText('Mostra nella dashboard').click();
            await panel.getByText('Nascondi suggerimenti').waitFor();
            Object.keys(progress).forEach((key) => (progress[key] = true));
            await page.goto('https://shop.test/admin');
            await page.getByText('Ciao, Anna').waitFor();
            assert.equal(await panel.count(), 0);
            assert.equal(welcomes, 1);
            assert.deepEqual(errors, []);
            await page.close();
            console.log('Primi passi OK', width, assisted ? 'assistito' : 'autonomo');
        }
    }
} finally {
    await browser.close();
}
