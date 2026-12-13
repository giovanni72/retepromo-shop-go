import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { createServer } from 'node:http';
import { createRequire } from 'node:module';
import { join } from 'node:path';
import render from '../bootstrap/ssr/app.js';

const { chromium } = createRequire(import.meta.url)('playwright');
const dir = process.argv[2];
async function fixture(name) {
    const html = await readFile(join(dir, name + '.html'), 'utf8');
    const page = JSON.parse(html.match(/<script data-page="app"[^>]*>(.*?)<\/script>/s)[1]);
    return { html, page };
}
async function run() {
    const browser = await chromium.launch({ executablePath: process.env.CHROMIUM_PATH });
    const catalog = await fixture('catalog');
    for (const surface of ['product', 'admin']) {
        const first = await fixture('1.0.0-' + surface);
        const second = await fixture('1.1.0-' + surface);
        const rendered = await render(first.page);
        const html = first.html.replace(/<script data-page="app".*?<div id="app"><\/div>/s, () => rendered.body);
        const hits = new Map();
        let partial;
        const server = createServer(async (req, res) => {
            const path = new URL(req.url, 'http://localhost').pathname;
            const send = (type, body, headers = {}) => {
                res.writeHead(200, { 'Content-Type': type, ...headers });
                res.end(body);
            };
            if (/^\/build\/assets\/[\w.-]+\.(js|css)$/.test(path))
                return send(path.endsWith('.js') ? 'text/javascript' : 'text/css', await readFile('public' + path));
            const match = path.match(
                /^(\/admin)?\/module-assets\/product-configurator\/([a-f0-9]{64})\/(pilot\.(js|css))$/,
            );
            if (match && !!match[1] === (surface === 'admin')) {
                hits.set(path, (hits.get(path) ?? 0) + 1);
                return send(
                    match[4] === 'js' ? 'text/javascript' : 'text/css',
                    await readFile(join(dir, match[2], match[3])),
                    { 'Cache-Control': 'private, max-age=31536000, immutable' },
                );
            }
            if (req.headers['x-inertia']) {
                if (path === '/products')
                    return send('application/json', JSON.stringify(catalog.page), { 'X-Inertia': 'true' });
                partial = req.headers['x-inertia-partial-data'];
                return send(
                    'application/json',
                    JSON.stringify({ ...second.page, props: { productExtension: second.page.props.productExtension } }),
                    { 'X-Inertia': 'true' },
                );
            }
            if (surface === 'admin' && req.headers.accept?.includes('application/json'))
                return send('application/json', JSON.stringify(second.page.props.inventory));
            if (path === first.page.url.split('?')[0]) return send('text/html; charset=utf-8', html);
            res.writeHead(404);
            res.end();
        });
        await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve));
        const url = 'http://127.0.0.1:' + server.address().port + first.page.url;
        const errors = [];
        const page = await browser.newPage({ ignoreHTTPSErrors: false });
        page.setDefaultTimeout(5000);
        page.on('pageerror', (err) => errors.push(err.message));
        await page.goto(url, { waitUntil: 'domcontentloaded' });
        const pilot = page.locator('.pilot');
        await pilot.getByText('v1.0.0').waitFor();
        assert.equal(
            await pilot.evaluate(
                (el) =>
                    el.getRootNode() instanceof ShadowRoot &&
                    getComputedStyle(el).backgroundColor === 'rgb(242, 248, 246)',
            ),
            true,
        );
        await page.reload({ waitUntil: 'domcontentloaded' });
        await pilot.getByText('v1.0.0').waitFor();
        await pilot.locator('button').first().click();
        await pilot.getByText('Aggiorna', { exact: true }).click();
        await pilot.getByText('v1.1.0').waitFor();
        assert.equal(await pilot.count(), 1);
        if (surface === 'product') {
            assert.equal(partial, 'productExtension');
            await page.locator('li a[href="/products"]').filter({ hasText: 'Prodotti' }).last().click();
            await page.waitForURL('**/products');
            assert.equal(await pilot.count(), 0);
            await page.goBack();
            await pilot.getByText('v1.1.0').waitFor();
            const plain = await browser.newPage({ javaScriptEnabled: false });
            await plain.goto(url, { waitUntil: 'domcontentloaded' });
            assert.equal(await plain.locator('form[action="/cart/items"]').count(), 1);
            assert.equal(await plain.locator('.pilot').count(), 0);
            await plain.close();
        }
        assert.deepEqual(errors, []);
        assert.deepEqual([...hits.values()], [1, 1, 1, 1]);
        console.log(surface, 'SSR, cache, 1.0.0 -> 1.1.0 OK');
        await page.close();
        server.close();
    }
    await browser.close();
}
try {
    await run();
    process.exit(0);
} catch (error) {
    console.error(error);
    process.exit(1);
}
