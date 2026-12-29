import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { createRequire } from 'node:module';
import { createInterface } from 'node:readline';

const { chromium } = createRequire(import.meta.url)('playwright');
const model = process.argv[2];
const origin = 'http://demo.localhost:8000';
const build = new URL('../public/build/', import.meta.url);
const manifest = JSON.parse(await readFile(new URL('manifest.json', build), 'utf8'));
const app = manifest['resources/js/app.ts'];
const input = createInterface({ input: process.stdin });
const replies = input[Symbol.asyncIterator]();
const browser = await chromium.launch({ executablePath: process.env.CHROMIUM_PATH });
const errors = [];
const mobile = model !== 'qwen4-35b';
const page = await browser.newPage({
    viewport: mobile ? { width: 390, height: 844 } : { width: 1366, height: 850 },
    locale: 'it-IT',
    reducedMotion: 'reduce',
});
page.setDefaultTimeout(15000);
page.on('pageerror', (err) => errors.push(err.message));
let turns = 0,
    checked = 0;
try {
    await page.route('**/*', async (route) => {
        const req = route.request(),
            url = new URL(req.url()),
            path = url.pathname;
        if (url.origin !== origin) return route.abort();
        if (path.startsWith('/build/assets/')) return route.fulfill({ path: new URL(path.slice(7), build).pathname });
        if (path === '/' && req.isNavigationRequest()) {
            const response = await route.fetch();
            assert.equal(response.status(), 200);
            const initial = (await response.text()).match(/<script [^>]*data-page="app"[^>]*>.*?<\/script>/s)?.[0];
            assert.ok(initial, 'missing Inertia data');
            return route.fulfill({
                response,
                contentType: 'text/html',
                body: `<!doctype html><html lang="it"><meta charset="utf-8"><meta name="viewport" content="width=device-width">${app.css.map((f) => '<link rel="stylesheet" href="/build/' + f + '">').join('')}<body>${initial}<div id="app"></div><script type="module" src="/build/${app.file}"></script></body></html>`,
            });
        }
        if (
            req.method() === 'POST' &&
            ['/assistant/recommendations', '/assistant/conversation', '/ai-search'].includes(path)
        ) {
            const data = req.postDataJSON();
            if (path === '/assistant/conversation') turns++;
            process.stdout.write(JSON.stringify({ path, data }) + '\n');
            const json = JSON.parse((await replies.next()).value);
            // On the first page, also check the actual shop's prices for the very same request.
            if (path === '/assistant/recommendations' && !data.omit && json.quantity && json.items.length) {
                const live = await route.fetch({ maxRedirects: 0 });
                assert.equal(live.status(), 200);
                const prices = (r) =>
                    r.items.map((c) => [
                        c.slug,
                        c.estimate.sku,
                        c.estimate.quantity,
                        c.estimate.gross,
                        c.estimate.print_gross,
                    ]);
                assert.deepEqual(prices(await live.json()), prices(json));
                checked += json.items.length;
            }
            return route.fulfill({ json });
        }
        if (req.method() !== 'GET' && !/^\/products\/[^/]+\/quote$/.test(path)) return route.abort();
        return route.continue();
    });
    await page.goto(origin + '/', { waitUntil: 'domcontentloaded' });
    await page.locator('#launch').click();
    const cards = page.locator('dialog .proposals .card');
    const inputBox = page.locator('dialog.remo-panel form input').first();
    const snap = async (label) => {
        await page.evaluate(() => document.fonts.ready);
        await page
            .locator('dialog .pic img')
            .evaluateAll((imgs) => Promise.all(imgs.map((img) => img.decode().catch(() => {}))));
        const overflow = await page
            .locator('dialog, dialog #workspace,dialog .content,dialog .card')
            .evaluateAll((nodes) => nodes.filter((n) => n.scrollWidth > n.clientWidth + 1).map((n) => n.className));
        assert.deepEqual(overflow, []);
        if (process.env.REMO_SCREENSHOTS)
            await page.screenshot({
                path: process.env.REMO_SCREENSHOTS + '/' + label + '-' + page.viewportSize().width + '.png',
            });
    };
    async function check(action) {
        const done = page.waitForResponse((r) => r.url().endsWith('/assistant/recommendations'), { timeout: 100000 });
        await action();
        const response = await done;
        assert.equal(response.status(), 200);
        const data = await response.json();
        await page.locator('dialog.remo-panel:not(.thinking)').waitFor();
        assert.equal(await cards.count(), data.items.length);
        for (const [index, c] of data.items.entries())
            assert.ok((await cards.nth(index).innerText()).includes(c.estimate.sku));
        console.error(
            'proposte',
            data.quantity,
            data.limits,
            data.items.map((c) => [c.model, c.estimate.gross]),
        );
        return data;
    }
    await snap('welcome');
    const first = await check(() => page.getByRole('button', { name: /Regali aziendali/ }).click());
    assert.ok(first.printed && first.items.length > 0 && first.items.every((c) => c.estimate.example));
    await snap('ideas');
    const fair = await check(async () => {
        await inputBox.fill('Per una fiera, 500 pezzi, massimo 2 euro l’uno.');
        await inputBox.press('Enter');
    });
    assert.equal(fair.occasion, 'event');
    assert.equal(fair.limits.unit, 200);
    assert.ok(
        fair.printed &&
            fair.items.length >= 2 &&
            fair.items.every((c) => c.estimate.quantity === 500 && c.estimate.gross <= 100000),
    );
    assert.ok((await page.locator('.brief').innerText()).includes('2,00'));
    await snap('fair');
    const last = Math.max(
        1,
        fair.items.findIndex((c) => c.estimate.gross !== fair.items[0].estimate.gross),
    );
    await page.locator('.pick').first().click();
    await page.locator('.pick').nth(last).click();
    await page.locator('.toolbar .pill').click();
    assert.equal(await cards.count(), 2);
    const amounts = [fair.items[0].estimate.gross, fair.items[last].estimate.gross];
    const saving = Math.abs(amounts[1] - amounts[0]);
    const advice = await page.locator('.advice').innerText();
    console.error('confronto', advice);
    if (saving) assert.ok(advice.includes((saving / 100).toFixed(2).replace('.', ',')));
    assert.ok(advice.includes(((100000 - Math.min(...amounts)) / 100).toFixed(2).replace('.', ',')));
    assert.equal(turns, 2);
    if (!mobile) await page.getByRole('button', { name: 'Espandi finestra' }).click();
    await snap('comparison');
    await inputBox.fill('Perché la seconda?');
    await inputBox.press('Enter');
    const reason = await page.locator('#messages .msg').last().innerText();
    assert.ok(
        reason.includes(fair.items[last].name.split(' - ').at(-1)) || reason.includes(fair.items[last].model),
        reason,
    );
    assert.equal(turns, 2);
    await page.locator('.toolbar .pill').click();
    const other = await check(() => page.getByRole('button', { name: /Mostrami alternative/ }).click());
    assert.ok(other.total > 0 && other.items.every((c) => !fair.items.some((f) => f.slug === c.slug)));
    assert.equal(other.quantity, 500);
    assert.ok(other.printed && other.limits.unit === 200);
    assert.equal(turns, 2);
    const again = await check(() => page.getByRole('button', { name: /Prime proposte/ }).click());
    assert.deepEqual(
        fair.items.map((c) => c.slug),
        again.items.map((c) => c.slug),
    );
    await page
        .locator('.brief')
        .getByRole('button', { name: /Massimo/ })
        .click();
    await page.getByRole('button', { name: 'Al pezzo', exact: true }).click();
    const newBudget = await check(async () => {
        await page.keyboard.insertText('1,50');
        assert.equal(await inputBox.inputValue(), 'Massimo 1,50 € al pezzo');
        await inputBox.press('Enter');
    });
    assert.equal(newBudget.limits.unit, 150);
    assert.equal(newBudget.quantity, 500);
    assert.ok(newBudget.items.length && newBudget.printed);
    const brief = page.locator('.brief');
    await brief.getByRole('button', { name: /500 pezzi/ }).click();
    const resized = await check(() => brief.getByRole('button', { name: '200 pezzi', exact: true }).click());
    assert.equal(resized.quantity, 200);
    assert.ok(resized.total && resized.printed && resized.limits.unit === 150);
    await brief.getByRole('button', { name: /Con logo/ }).click();
    const plain = await check(() => brief.getByRole('button', { name: 'Senza stampa', exact: true }).click());
    assert.ok(!plain.printed && plain.quantity === 200 && plain.limits.unit === 150 && plain.total);
    assert.ok(plain.items.every((c) => !c.estimate.combination && !c.estimate.print_gross));
    await brief.getByRole('button', { name: /Senza stampa/ }).click();
    const printed = await check(() => brief.getByRole('button', { name: 'Con logo', exact: true }).click());
    assert.ok(
        printed.printed &&
            printed.items.every((c) => c.estimate.combination) &&
            printed.quantity === 200 &&
            printed.limits.unit === 150 &&
            printed.total,
    );
    assert.equal(turns, 2);
    await snap('updated');
    const choice = printed.items[0];
    const product = page.waitForResponse((r) => r.url() === origin + '/products/' + choice.slug);
    await cards.first().click();
    assert.equal((await product).status(), 200);
    await page.waitForURL('**/products/' + choice.slug);
    const draft = await page.evaluate(() => JSON.parse(sessionStorage.getItem('commercial-assistant:it:false')));
    assert.equal(draft.slug, choice.slug);
    assert.equal(draft.supply, 'printed');
    assert.deepEqual(draft.amounts, { [choice.estimate.variant_id]: 200 });
    assert.equal(draft.technique, choice.estimate.technique);
    assert.equal(draft.position, choice.estimate.position);
    assert.deepEqual(errors, []);
    console.error('OK', model, 'turni', turns, 'riscontri sulla demo', checked, choice.slug);
} finally {
    input.close();
    process.stdin.unref();
    await browser.close();
}
