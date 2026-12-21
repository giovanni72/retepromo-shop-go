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
            status: 'assisted',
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
            if (target.pathname === '/admin/shops' && req.method() === 'POST')
                return route.fulfill({ json: { store, code: 'fixture' } });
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
        await page.getByRole('button', { name: 'Nuovo negozio' }).click();
        await page.getByLabel('Nome del negozio').fill('Nuovo');
        await page.getByPlaceholder('negozio.esempio.it').fill('nuovo.test');
        await page.getByLabel('Email del proprietario').fill('owner@nuovo.test');
        await page.getByRole('checkbox', { name: 'Stripe' }).check();
        await page.getByRole('checkbox', { name: 'PayPal' }).check();
        await page.getByText(/Dopo la creazione, configura le credenziali/).waitFor();
        await page.getByLabel('La tua password di amministratore').fill('fixture');
        const creation = page.waitForRequest((req) => req.method() === 'POST' && req.url().endsWith('/admin/shops'));
        await page.locator('form button[type="submit"]').click();
        assert.deepEqual((await creation).postDataJSON().modules, ['stripe', 'payment-paypal']);
        await page.goto('https://shop.test' + url);
        await page.getByRole('button', { name: 'Gestisci moduli', exact: true }).click();
        await page.getByRole('checkbox', { name: /^PayPal/ }).check();
        await page.getByLabel('Configura durante l’allestimento').check();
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
        const owner = await browser.newPage({ viewport: { width, height: 900 } });
        owner.setDefaultTimeout(5000);
        owner.on('pageerror', (err) => errors.push(err.message));
        const payments = '/admin/settings/payments';
        const cards = ['stripe', 'payment-paypal'].map((provider) => ({
            provider,
            account: '',
            mode: '',
            url: 'https://shop.test/api/payments/' + provider + '/webhook',
        }));
        let result = '';
        const submissions = [];
        await owner.route('**/*', (route) => {
            const req = route.request(),
                target = new URL(req.url());
            if (target.origin !== 'https://shop.test') return route.abort();
            if (target.pathname.startsWith('/build/assets/'))
                return route.fulfill({ path: 'public' + target.pathname });
            if (target.pathname === payments)
                return route.fulfill({
                    contentType: 'text/html',
                    body: html({
                        ...data,
                        component: 'Admin/Checkout/MethodDirectory',
                        url: payments,
                        props: {
                            ...data.props,
                            ownerPayments: true,
                            family: 'payments',
                            path: payments,
                            methods: [],
                            currency: 'EUR',
                        },
                    }),
                });
            if (target.pathname === '/admin/payment-connections') {
                if (req.method() === 'POST') {
                    const input = req.postDataJSON();
                    submissions.push(input);
                    if (input.reveal) return route.fulfill({ json: { value: 'sk_test_fixture' } });
                    result = input.verify ? 'verified' : 'saved';
                    if (!input.verify) {
                        cards[0].account = '••••demo';
                        cards[0].mode = 'test';
                    }
                    return route.fulfill({ status: 202, json: { result: '' } });
                }
                return route.fulfill({ json: { connections: cards, revision: 1, result } });
            }
            return route.abort();
        });
        await owner.goto('https://shop.test' + payments);
        await owner.getByRole('button', { name: 'Configura Stripe' }).click();
        await owner.getByLabel('ID conto Stripe').fill('acct_demo');
        await owner.getByLabel('Chiave segreta').fill('sk_test_fixture');
        await owner.getByLabel('Segreto di firma webhook').fill('whsec_fixture');
        await owner.getByLabel('Password personale').fill('fixture');
        await owner.getByRole('button', { name: 'Verifica connessione' }).click();
        await owner.getByText(/Conto Stripe verificato/).waitFor();
        await owner.getByLabel('Password personale').fill('fixture');
        await owner.getByRole('button', { name: 'Salva credenziali' }).click();
        await owner.getByRole('button', { name: 'Gestisci Stripe' }).waitFor();
        assert.equal(submissions.length, 2);
        assert.equal(submissions[1].stripe.account, 'acct_demo');
        assert.equal(submissions[1].domain, undefined);
        assert.equal(await owner.getByLabel('Chiave segreta').count(), 0);
        await owner.getByRole('button', { name: 'Gestisci Stripe' }).click();
        const saved = owner.getByLabel('Chiave segreta', { exact: true });
        assert.equal(await saved.getAttribute('type'), 'password');
        assert.equal(await saved.inputValue(), '••••••••••••');
        await owner.getByRole('button', { name: 'Mostra Chiave segreta' }).click();
        assert.equal(submissions.length, 2);
        await owner.getByLabel('Password personale').fill('fixture');
        await owner.getByRole('button', { name: 'Mostra valore' }).click();
        await owner.getByRole('button', { name: 'Nascondi Chiave segreta' }).waitFor();
        assert.equal(submissions[2].reveal, 'secret');
        assert.equal(await saved.inputValue(), 'sk_test_fixture');
        await owner.getByRole('button', { name: 'Nascondi Chiave segreta' }).click();
        assert.equal(await saved.inputValue(), '••••••••••••');
        await owner.getByLabel('Password personale').fill('fixture');
        await owner.getByRole('button', { name: 'Mostra Chiave segreta' }).click();
        await owner.getByRole('button', { name: 'Nascondi Chiave segreta' }).waitFor();
        await owner.getByRole('heading', { name: 'Conti di pagamento' }).click();
        await owner.keyboard.press('Escape');
        await owner.getByRole('button', { name: 'Mostra Chiave segreta' }).waitFor();
        assert.equal(await saved.inputValue(), '••••••••••••');
        await owner.getByRole('button', { name: 'Configura PayPal' }).click();
        await owner.getByLabel('Ambiente').selectOption('live');
        await owner.getByText(/incassi reali/).waitFor();
        assert.equal(await owner.evaluate(() => document.documentElement.scrollWidth > window.innerWidth), false);
        assert.deepEqual(errors, []);
        await owner.close();
        console.log('Owner payments OK', width);
    }
} finally {
    await browser.close();
}
