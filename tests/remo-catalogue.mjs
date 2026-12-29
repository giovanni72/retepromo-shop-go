import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { createRequire } from 'node:module';

const { chromium } = createRequire(import.meta.url)('playwright');
const manifest = JSON.parse(await readFile('public/build/manifest.json', 'utf8'));
const app = manifest['resources/js/app.ts'];
const report = await readFile(process.env.REMO_UI_REPORT ?? 'docs/modulo-ai/catalogo-reale-omlx.jsonl', 'utf8');
const rows = report
    .trim()
    .split('\n')
    .map((line) => JSON.parse(line));
const browser = await chromium.launch({ executablePath: process.env.CHROMIUM_PATH });
try {
    for (const viewport of [
        { width: 320, height: 660 },
        { width: 1366, height: 850 },
        { width: 390, height: 844 },
    ]) {
        const page = await browser.newPage({ viewport, locale: 'it-IT', reducedMotion: 'reduce' });
        page.setDefaultTimeout(5000);
        const errors = [];
        page.on('pageerror', (error) => errors.push(error.message));
        page.on('console', (m) => {
            if (m.type() === 'error') console.error(m.text().slice(0, 200));
        });
        let current;
        let operator = false;
        const publicChatRequests = [];
        page.on('request', (req) => {
            if (!operator && /\/assistant\/|\/CommercialAssistant-/.test(req.url())) publicChatRequests.push(req.url());
        });
        const requests = [];
        await page.route('**/*', (route) => {
            const req = route.request();
            const url = new URL(req.url());
            if (url.origin !== 'https://shop.test') return route.abort();
            if (url.pathname.startsWith('/build/assets/')) return route.fulfill({ path: 'public' + url.pathname });
            if (url.pathname === '/ai-search') return route.fulfill({ json: { enabled: true, assistant: true } });
            if (url.pathname === '/assistant/conversation') {
                const input = req.postDataJSON();
                requests.push(input);
                current = rows.find((row) => row.conversation.message === input.message);
                if (!current) return route.fulfill({ status: 422 });
                return route.fulfill({ json: current.advice });
            }
            if (url.pathname === '/assistant/recommendations') {
                const items = current.items.map((row) => ({
                    ...row,
                    brand_name: '',
                    image: '',
                    price_cents: Math.round(row.estimate.gross / row.estimate.quantity),
                }));
                return route.fulfill({
                    json: {
                        items,
                        total: items.length,
                        quantity: current.id === 'idee' ? 0 : (items[0]?.estimate.quantity ?? 80),
                        printed: true,
                        explicit: current.id.startsWith('tazze'),
                        budget: current.id !== 'idee',
                        next_pack: current.next_pack,
                        page: 1,
                        last: 1,
                    },
                });
            }
            if (url.pathname.startsWith('/assistant/products/')) {
                const { estimate } = current.items[0];
                return route.fulfill({
                    json: {
                        axes: [],
                        colors: [],
                        variants: [
                            { id: estimate.variant_id, sku: estimate.sku, values: [], limit: estimate.quantity },
                        ],
                        managed: true,
                        minimum: 1,
                        packs: 1,
                    },
                });
            }
            if (url.pathname !== '/' && !url.pathname.startsWith('/products/')) return route.fulfill({ status: 204 });
            const home = {
                component: 'Home',
                url: url.pathname,
                version: 'test',
                props: {
                    name: 'Remo',
                    storeStyle: { assistant_mode: 'full', assistant_name: 'Mia' },
                    catalogOperator: operator ? { name: 'Operatore', panel: '/admin', canEdit: true } : undefined,
                    aiSearch: true,
                    storeLocale: 'it',
                    errors: {},
                    home: { heading: 'Remo' },
                    banners: [],
                    featured: [],
                },
            };
            if (req.headers()['x-inertia']) return route.fulfill({ headers: { 'X-Inertia': 'true' }, json: home });
            return route.fulfill({
                contentType: 'text/html',
                body: `<!doctype html><html lang="it"><head><meta name="viewport" content="width=device-width">${app.css.map((file) => `<link rel="stylesheet" href="/build/${file}">`).join('')}</head><body><script data-page="app" type="application/json">${JSON.stringify(home)}</script><div id="app"></div><script type="module" src="/build/${app.file}"></script></body></html>`,
            });
        });
        // A legacy store can still report both the old mode and an available chat.
        await page.goto('https://shop.test/');
        await page.locator('summary[aria-label="Cerca con Mia"]').waitFor();
        assert.equal(await page.locator('#launch, .remo-panel').count(), 0);
        assert.deepEqual(publicChatRequests, []);
        operator = true;
        await page.goto('https://shop.test/');
        await page.locator('#launch').click();
        if (viewport.width > 720) {
            await page.getByRole('button', { name: 'Espandi finestra' }).click();
            assert.ok(await page.locator('dialog.expanded').isVisible());
            await page.getByRole('button', { name: 'Riduci finestra' }).click();
        }
        const submit = async (id) => {
            const input = page.locator('dialog input').first();
            await input.fill(rows.find((row) => row.id === id).conversation.message);
            await input.press('Enter');
        };
        const cards = page.locator('dialog .proposals .card');
        await submit('idee');
        await cards.nth(2).waitFor();
        assert.ok((await cards.first().innerText()).includes('Esempio'));
        assert.ok(!(await page.locator('dialog .best').count()));
        assert.ok((await page.locator('#messages .msg').last().innerText()).includes('borracce'));
        await page.locator('#reset').click();
        await submit('fiera');
        await cards.nth(2).waitFor();
        assert.equal(await cards.count(), 3);
        const reply = await page.locator('#messages .msg').last().innerText();
        const totals = current.items.map((row) => row.estimate.gross);
        for (const amount of [Math.min(...totals), Math.max(...totals)]) {
            assert.ok(reply.includes((amount / 100).toFixed(2).replace('.', ',')), reply);
        }
        for (const [index, row] of current.items.entries()) {
            const text = await cards.nth(index).innerText();
            assert.ok(text.includes(row.estimate.sku), text);
            assert.ok(text.includes((row.estimate.gross / 100).toFixed(2).replace('.', ',')), text);
        }
        assert.ok(
            await page
                .locator('dialog .comparison-note')
                .getByText(/Differenza/)
                .isVisible(),
        );
        assert.ok(await page.locator('dialog .content').evaluate((node) => node.scrollWidth <= node.clientWidth + 1));
        if (process.env.REMO_SCREENSHOTS)
            await page.screenshot({ path: process.env.REMO_SCREENSHOTS + '/cards-' + viewport.width + '.png' });
        const requestCount = requests.length;
        const chat = async (text) => {
            const input = page.locator('dialog form input').first();
            await input.fill(text);
            await input.press('Enter');
        };
        await chat('Confronta la prima e la terza');
        await page.locator('.comparing').waitFor();
        assert.equal(await cards.count(), 2);
        assert.ok((await cards.nth(1).innerText()).includes(current.items[2].estimate.sku));
        await chat('Perché la seconda?');
        assert.ok(
            (await page.locator('#messages .msg').last().innerText()).includes(
                current.items[2].name.split(' - ').at(-1),
            ),
        );
        assert.equal(requests.length, requestCount);
        assert.ok(await page.locator('dialog.remo-panel').evaluate((n) => n.scrollWidth <= n.clientWidth + 1));
        await page.locator('#reset').click();
        await submit('tazze');
        await page.getByRole('button', { name: 'Verifica 96 pezzi' }).click();
        await cards.first().waitFor();
        assert.equal(requests.at(-1).message, 'Verifica 96 pezzi');
        assert.equal(requests.at(-1).history.length, 1);
        assert.equal(await cards.count(), 1);
        assert.ok((await cards.first().innerText()).includes('96 pz'));
        assert.ok(!(await page.locator('dialog .best').count()));
        const chosen = current.items[0];
        await Promise.all([page.waitForRequest('https://shop.test/products/' + chosen.slug), cards.first().click()]);
        const draft = await page.evaluate(() => JSON.parse(sessionStorage.getItem('commercial-assistant:it:false')));
        assert.equal(draft.slug, chosen.slug);
        assert.equal(draft.supply, 'printed');
        assert.deepEqual(draft.amounts, { [chosen.estimate.variant_id]: 96 });
        assert.equal(draft.technique, chosen.estimate.technique);
        assert.equal(draft.position, chosen.estimate.position);
        assert.equal(draft.filter.q, chosen.model);
        assert.equal(draft.estimate, undefined);
        assert.deepEqual(errors, []);
        console.log('OK', viewport.width);
        await page.close();
    }
} finally {
    await browser.close();
}
