import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { createRequire } from 'node:module';

const { chromium } = createRequire(import.meta.url)('playwright');
const manifest = JSON.parse(await readFile('public/build/manifest.json', 'utf8'));
const app = manifest['resources/js/app.ts'];
const path = '/admin/catalog/products';
const browser = await chromium.launch({ executablePath: process.env.CHROMIUM_PATH });
try {
    const page = await browser.newPage();
    page.setDefaultTimeout(5000);
    const visits = [];
    await page.route('**/*', (route) => {
        const request = route.request();
        const url = new URL(request.url());
        if (url.origin !== 'https://shop.test') return route.abort();
        if (url.pathname.startsWith('/build/assets/')) return route.fulfill({ path: 'public' + url.pathname });
        if (url.pathname !== path) return route.abort();
        const params = url.searchParams;
        const data = {
            component: 'Admin/Catalog/Products',
            url: path + url.search,
            version: 'test',
            props: {
                name: 'RetePromo',
                admin: { name: 'Gestore', owner: true },
                adminPermissions: [],
                errors: {},
                pageSizes: [20, 500],
                hiddenColumns: [],
                products: { data: [], total: 0 },
                references: { categories: [], brands: [{ id: 7, name: 'Promit', active: true }] },
                filters: {
                    q: '',
                    status: '',
                    type: '',
                    sort: 'name',
                    direction: 'asc',
                    price_op: '',
                    stock_op: '',
                    ...Object.fromEntries(params),
                    brand_id: Number(params.get('brand_id')),
                    per_page: Number(params.get('per_page') || 20),
                },
            },
        };
        if (request.headers()['x-inertia']) {
            visits.push(Object.fromEntries(params));
            return route.fulfill({ headers: { 'X-Inertia': 'true' }, json: data });
        }
        return route.fulfill({
            contentType: 'text/html',
            body: `<!doctype html><script data-page="app" type="application/json">${JSON.stringify(data)}</script>
                <div id="app"></div><script type="module" src="/build/${app.file}"></script>`,
        });
    });

    await page.goto('https://shop.test' + path + '?brand_id=7&sort=name&direction=asc&per_page=500');
    const form = page.getByRole('search');
    const status = form.locator('#status');
    const apply = form.getByRole('button', { name: 'Applica' });
    const submit = async (action) => {
        const [response] = await Promise.all([
            page.waitForResponse((res) => res.headers()['x-inertia'] === 'true'),
            action(),
        ]);
        await page.waitForURL(response.url());
        await apply.waitFor();
        assert.ok(await apply.isEnabled());
    };
    assert.ok(await apply.isEnabled());
    // Native input and change events can run in separate Vue updates.
    await status.press('b');
    assert.equal(await status.inputValue(), 'draft');
    assert.equal(visits.length, 0);
    await submit(() => apply.click());
    assert.deepEqual(visits[0], { brand_id: '7', sort: 'name', direction: 'asc', per_page: '500', status: 'draft' });
    await submit(() => form.locator('#q').press('Enter'));
    assert.deepEqual(visits[1], visits[0]);
    await form.locator('#q').fill('Polo');
    await submit(() => form.locator('#size').press('2'));
    assert.deepEqual(visits[2], { ...visits[0], per_page: '20' });
    assert.equal(await form.locator('#q').inputValue(), 'Polo');
    await submit(() => apply.click());
    assert.deepEqual(visits[3], { ...visits[2], q: 'Polo' });
    await submit(() => form.getByRole('link', { name: 'Azzera' }).click());
    assert.deepEqual(visits[4], {});
    assert.equal(await status.inputValue(), '');
    assert.equal(visits.length, 5);
} finally {
    await browser.close();
}
