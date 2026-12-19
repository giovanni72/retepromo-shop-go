import assert from 'node:assert/strict';
import { createRequire } from 'node:module';
import { readFile } from 'node:fs/promises';

const { chromium } = createRequire(import.meta.url)('playwright');
const manifest = JSON.parse(await readFile('public/build/manifest.json', 'utf8'));
const app = manifest['resources/js/app.ts'];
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
                    body: `<!doctype html><html lang="it"><head><meta name="viewport" content="width=device-width"><link rel="stylesheet" href="/build/${app.css[0]}"></head><body><script data-page="app" type="application/json">${JSON.stringify(dashboard)}</script><div id="app"></div><script type="module" src="/build/${app.file}"></script></body></html>`,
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
    }
} finally {
    await browser.close();
}
