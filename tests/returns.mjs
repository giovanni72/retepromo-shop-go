import assert from 'node:assert/strict';
import { createRequire } from 'node:module';
import { readFile } from 'node:fs/promises';

const { chromium } = createRequire(import.meta.url)('playwright');
const manifest = JSON.parse(await readFile('public/build/manifest.json', 'utf8'));
const app = manifest['resources/js/app.ts'];
const screen = {
    component: 'Admin/Returns/Show',
    url: '/admin/returns/42',
    version: 'test',
    props: {
        name: 'Forma',
        admin: { name: 'Anna', owner: true },
        adminPermissions: [
            'returns.read',
            'returns.write',
            'returns.receive',
            'payments.refund',
            'payments.read',
            'orders.read',
        ],
        errors: {},
        order: {
            reference: 'ORD-2026-1048',
            customer: 'Cliente',
            email: 'cliente@example.test',
            currency: 'EUR',
            method: 'Carta',
            shipping: 'Corriere',
            payment: 'paid',
        },
        lineDetails: {
            0: {
                image: '',
                product_image: '',
                prints: [{ position: 'Fronte', technique: 'Serigrafia', format: '10 cm' }],
            },
        },
        entry: {
            id: 42,
            order_id: 1048,
            stage: 'receiving',
            kind: 'return',
            version: 2,
            physical: true,
            created_at: '2026-12-26T14:00:00Z',
            items: [
                {
                    position: 0,
                    name: 'Maglietta',
                    code: 'TS-BLU-M',
                    variant: 'Blu M',
                    reason: 'Taglia',
                    ordered: 10,
                    requested: 2,
                    approved: 2,
                    received: 0,
                    resell: 0,
                    managed: true,
                    gross: 2196,
                    tax: 396,
                    discount: 200,
                },
            ],
        },
        balance: {
            paid: 11590,
            refunded: 0,
            reserved: 0,
            remaining: 11590,
            shipping: 610,
            suggested: 0,
            online: true,
            held: false,
            refunds: [],
        },
        events: [],
    },
};
const browser = await chromium.launch({ executablePath: process.env.CHROMIUM_PATH });
try {
    for (const width of [375, 1440]) {
        const page = await browser.newPage({ viewport: { width, height: 820 } });
        const errors = [],
            writes = [];
        page.on('pageerror', (err) => errors.push(err.message));
        page.setDefaultTimeout(5000);
        const model = structuredClone(screen);
        await page.route('**/*', async (route) => {
            const req = route.request(),
                url = new URL(req.url());
            if (url.origin !== 'https://shop.test') return route.abort();
            if (url.pathname.startsWith('/build/assets/')) return route.fulfill({ path: 'public' + url.pathname });
            if (url.pathname !== screen.url) return route.abort();
            if (req.method() === 'POST') {
                const data = req.postDataJSON();
                writes.push(data);
                if (data.action === 'receive') {
                    model.props.entry.items[0].received = 2;
                    model.props.entry.items[0].resell = 1;
                    model.props.entry.stage = 'refund';
                    model.props.entry.version++;
                    model.props.balance.suggested = 2196;
                }
                return route.fulfill({ headers: { 'X-Inertia': 'true' }, json: model });
            }
            const html = `<!doctype html><html lang="it"><head><meta name="viewport" content="width=device-width">${app.css.map((file) => `<link rel="stylesheet" href="/build/${file}">`).join('')}</head><body><script data-page="app" type="application/json">${JSON.stringify(model)}</script><div id="app"></div><script type="module" src="/build/${app.file}"></script></body></html>`;
            return route.fulfill({ contentType: 'text/html', body: html });
        });
        await page.goto('https://shop.test' + screen.url);
        try {
            await page.getByText('Fronte · Serigrafia · 10 cm').waitFor();
            await page.getByLabel('Di cui rivendibili').fill('1');
            await page.getByRole('button', { name: 'Registra rientro e aggiorna giacenza' }).click();
            const amount = page.getByLabel('Importo merce');
            assert.equal(await amount.inputValue(), '21,96');
            assert.deepEqual(writes[0].lines, [{ position: 0, quantity: 2, resell: 1 }]);
            await page.getByRole('button', { name: 'Rivedi rimborso' }).click();
            const confirm = page.getByRole('checkbox', { name: /Autorizzo/ });
            await confirm.check();
            await amount.fill('15,50');
            await confirm.waitFor({ state: 'hidden' });
            await page.getByRole('button', { name: 'Rivedi rimborso' }).click();
            assert.equal(await confirm.isChecked(), false);
            assert.equal(await page.getByRole('button', { name: 'Esegui rimborso' }).isDisabled(), true);
            assert.equal(writes.length, 1);
            assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth), true);
            assert.deepEqual(errors, []);
            console.log('Resi', width, 'OK');
        } catch (err) {
            console.error(errors, (await page.locator('body').innerText()).slice(-800));
            throw err;
        }
        await page.close();
    }
} finally {
    await browser.close();
}
