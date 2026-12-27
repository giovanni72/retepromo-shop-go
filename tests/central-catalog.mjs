import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { createRequire } from 'node:module';

const { chromium } = createRequire(import.meta.url)('playwright');
const manifest = JSON.parse(await readFile('public/build/manifest.json', 'utf8'));
const app = manifest['resources/js/app.ts'];
const path = '/admin/catalog/central';
const browser = await chromium.launch({ executablePath: process.env.CHROMIUM_PATH });
try {
    const page = await browser.newPage();
    const posts = [];
    const products = Array.from({ length: 501 }, (_, i) => ({
        id: i + 1,
        name: 'Polo',
        model: 'TEST-' + (i + 1),
        local_id: 0,
        variants: 0,
        brand: '',
        category: '',
        thumbnail: '',
        has_options: false,
        price_cents: 1200,
        basis_points: 2200,
    }));
    await page.route('**/*', (route) => {
        const request = route.request();
        const url = new URL(request.url());
        if (url.origin !== 'https://shop.test') return route.abort();
        if (url.pathname.startsWith('/build/assets/')) return route.fulfill({ path: 'public' + url.pathname });
        if (url.pathname !== path) return route.abort();
        if (request.method() === 'POST') {
            const { id, action } = request.postDataJSON();
            posts.push({ id, action });
            if (posts.length === 501) return route.fulfill({ status: 429, json: { status: 429 } });
            products.shift();
            return route.fulfill({ json: { created: true, missing_colors: [] } });
        }
        const perPage = Number(url.searchParams.get('per_page') ?? 100);
        const catalog = {
            component: 'Admin/Catalog/Central',
            url: path + url.search,
            version: 'test',
            props: {
                admin: { name: 'Anna', owner: true },
                managedShop: true,
                centralCatalogEnabled: true,
                errors: {},
                brands: [],
                brand: 0,
                search: '',
                after: 0,
                currency: 'EUR',
                localCurrency: 'EUR',
                centralMode: 'inclusive',
                localMode: 'inclusive',
                importStatus: 'pending',
                pageSizes: [10, 25, 50, 100, 200, 500],
                perPage,
                items: products.slice(0, perPage),
                more: products.length > perPage,
            },
        };
        if (request.headers()['x-inertia']) return route.fulfill({ headers: { 'X-Inertia': 'true' }, json: catalog });
        return route.fulfill({
            contentType: 'text/html',
            body: `<!doctype html><html lang="it"><head>${app.css.map((file) => `<link rel="stylesheet" href="/build/${file}">`).join('')}</head><body><script data-page="app" type="application/json">${JSON.stringify(catalog)}</script><div id="app"></div><script type="module" src="/build/${app.file}"></script></body></html>`,
        });
    });
    await page.goto('https://shop.test' + path);
    const size = page.locator('select[name="per_page"]');
    assert.equal(await size.inputValue(), '100');
    await size.selectOption('500');
    await page.locator('#central-product-500').waitFor();
    for (const count of [500, 1]) {
        await page.getByLabel(`Seleziona tutti in pagina (${count})`, { exact: true }).check();
        await page.getByRole('button', { name: `Importa in bozza (${count})` }).click();
        await page.getByRole('dialog').getByText('Torna al catalogo').click();
        if (count === 500) {
            await page.locator('#central-product-501').waitFor();
            assert.deepEqual(
                posts,
                Array.from({ length: 500 }, (_, i) => ({ id: i + 1, action: 'import' })),
            );
        }
    }
    assert.deepEqual(posts.slice(500), [
        { id: 501, action: 'import' },
        { id: 501, action: 'import' },
    ]);
    assert.equal(products.length, 0);
} finally {
    await browser.close();
}
