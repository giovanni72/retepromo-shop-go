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
        page.setDefaultTimeout(4000);
        const errors = [];
        page.on('pageerror', (err) => errors.push(err.message));
        const url = '/admin/shops?negozio=shop.test&sezione=gestione';
        const store = {
            reference: 'a'.repeat(32),
            domain: 'shop.test',
            url: 'https://shop.test',
            paypalSandboxWebhook:
                width === 375 ? 'https://demo.trycloudflare.com/api/payments/payment-paypal/webhook' : undefined,
            name: 'Test',
            modules: ['stripe'],
            revision: 3,
            stripeConfigured: true,
            status: 'active',
            createdAt: '2026-01-01',
            contract: { quotaMiB: 10, included: [] },
            database: { added: 0, applied: 133 },
            storefront: '',
        };
        const data = {
            component: 'Admin/Shops',
            url,
            version: 'test',
            props: {
                name: 'RetePromo',
                admin: { name: 'Test', owner: true },
                shopNetwork: true,
                adminPermissions: [],
                stores: [store],
                errors: {},
                moves: [],
                nodes: [],
                creations: [],
                available: [],
                stripeAvailable: true,
                paypalAvailable: true,
                labels: { stripe: 'Stripe', 'payment-paypal': 'PayPal' },
                release: 'test',
                target: 133,
                centralReady: true,
            },
        };
        const requests = [];
        await page.route('**/*', (route) => {
            const req = route.request();
            const target = new URL(req.url());
            if (target.origin !== 'https://shop.test') return route.abort();
            if (target.pathname.startsWith('/build/assets/'))
                return route.fulfill({ path: 'public' + target.pathname });
            if (target.pathname === '/admin/shops')
                return route.fulfill({ contentType: 'text/html', body: html(data) });
            if (target.pathname === '/admin/shops/modules' && req.method() === 'POST') {
                const body = req.postDataJSON();
                requests.push(body);
                return route.fulfill({
                    json: body.verifyPaypal
                        ? { verified: true }
                        : { modules: ['stripe', 'payment-paypal'], paypalConfigured: true, revision: 4 },
                });
            }
            return route.abort();
        });
        await page.goto('https://shop.test' + url);
        await page.getByRole('button', { name: 'Gestisci moduli', exact: true }).click();
        await page.getByRole('checkbox', { name: /^PayPal/ }).check();
        const normalHook = 'https://shop.test/api/payments/payment-paypal/webhook';
        const sandboxHook = store.paypalSandboxWebhook ?? normalHook;
        await page.getByText(sandboxHook, { exact: true }).waitFor();
        await page.getByLabel('Ambiente').selectOption('live');
        await page.getByText(normalHook, { exact: true }).waitFor();
        await page.getByLabel('Ambiente').selectOption('sandbox');
        await page.getByText(sandboxHook, { exact: true }).waitFor();
        const verify = page.getByRole('button', { name: 'Verifica connessione' });
        assert.ok(await verify.isDisabled());
        for (const [label, value] of [
            ['Merchant ID', 'SHOP'],
            ['Client ID', 'CLIENT'],
            ['Client Secret', 'SECRET'],
            ['Webhook ID', 'HOOK'],
            ['Password del proprietario centrale', 'test'],
        ]) {
            await page.getByLabel(label, { exact: true }).fill(value);
        }
        assert.equal(await page.getByLabel('Client Secret').getAttribute('type'), 'password');
        await verify.click();
        await page.getByText(/Credenziali e webhook verificati/).waitFor();
        assert.equal(requests[0].verifyPaypal, true);
        assert.equal(requests[0].paypal.mode, 'sandbox');
        assert.equal(requests[0].stripe, undefined);
        assert.ok(await verify.evaluate((el) => el.parentElement.scrollWidth <= el.parentElement.clientWidth + 1));
        await page.getByRole('button', { name: 'Salva modifiche', exact: true }).click();
        await page.getByText('Modifiche ai moduli salvate.').waitFor();
        assert.deepEqual(requests[1].modules, ['payment-paypal']);
        assert.deepEqual(requests[1].paypal, requests[0].paypal);
        assert.equal(await page.getByLabel('Client Secret').count(), 0);
        assert.deepEqual(errors, []);
        await page.close();
        console.log('PayPal settings OK', width);
    }
} finally {
    await browser.close();
}
