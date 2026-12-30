import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { createRequire } from 'node:module';

const { chromium } = createRequire(import.meta.url)('playwright');
const manifest = JSON.parse(await readFile('public/build/manifest.json', 'utf8'));
const app = manifest['resources/js/app.ts'];
const styles = app.css.map((file) => '<link rel="stylesheet" href="/build/' + file + '">').join('');
const path = '/admin/catalog/colors';
const browser = await chromium.launch({ executablePath: process.env.CHROMIUM_PATH });
try {
    const page = await browser.newPage();
    page.setDefaultTimeout(5000);
    const errors = [];
    page.on('pageerror', (e) => errors.push(e.message));
    const proposals = [
        { id: 8, name: 'Blu rosso', source: 'palette', example: 'Blu/Rosso', hex_codes: ['#002299', '#f01423'] },
        { id: 13, name: 'Blu bianco', source: 'name', hex_codes: ['#0000ff', '#ffffff'] },
        { id: 22, name: 'Blu X99', source: 'photo', hex_codes: ['#012478'], photo_id: 7 },
        { id: 32, name: 'Blu fantasia', source: 'pattern', hex_codes: [] },
    ];
    const writes = [];
    const previews = [];
    await page.route('**/*', (route) => {
        const request = route.request();
        const url = new URL(request.url());
        if (url.origin !== 'https://shop.test') return route.abort();
        if (url.pathname.startsWith('/build/assets/')) return route.fulfill({ path: 'public' + url.pathname });
        if (url.pathname === '/admin/remo/messages')
            return route.fulfill({ json: { settings: { enabled: true }, messages: [], tools: [] } });
        if (url.pathname === '/admin/remo/overview') return route.fulfill({ json: { counts: { total: 0 } } });
        if (url.pathname === '/admin/media/files')
            return route.fulfill({
                json: {
                    root_id: 1,
                    folders: [{ id: 1, parent_id: null, name: 'Media' }],
                    files: {
                        current_page: 1,
                        last_page: 1,
                        data: [{ id: 9, name: 'tartan.png', width: 80, height: 80 }],
                    },
                },
            });
        if (['/admin/media/files/7/preview', '/admin/media/files/9/preview'].includes(url.pathname))
            return route.fulfill({
                contentType: 'image/svg+xml',
                body: '<svg xmlns="http://www.w3.org/2000/svg" width="64" height="64"><circle cx="32" cy="32" r="20" fill="#012478"/></svg>',
            });
        if (url.pathname === '/admin/remo/color-matches') {
            if (request.method() === 'POST') {
                previews.push(Object.fromEntries(url.searchParams));
                const rows = proposals.map((p) => ({ photo_id: 0, ...p }));
                return route.fulfill({ json: { token: 'preview', rows, next: 0 } });
            }
            writes.push(request.postDataJSON());
            return route.fulfill({ json: { count: writes.at(-1).selected.length } });
        }
        if (url.pathname !== path) return route.abort();
        const data = {
            component: 'Admin/Catalog/Colors',
            url: path + url.search,
            version: 'test',
            props: {
                name: 'RetePromo',
                admin: { name: 'Gestore', owner: true },
                errors: {},
                adminPermissions: ['products.read', 'products.write', 'products.bulk', 'media.read'],
                brands: [{ id: 7, name: 'Example' }],
                filter: { brand: 7, q: 'blu', missing: true },
                values: { data: [], total: 0, current_page: 1, last_page: 1 },
            },
        };
        if (request.headers()['x-inertia']) return route.fulfill({ headers: { 'X-Inertia': 'true' }, json: data });
        return route.fulfill({
            contentType: 'text/html',
            body: `<!doctype html><meta name="viewport" content="width=device-width">${styles}<script data-page="app" type="application/json">${JSON.stringify(data)}</script>
                <div id="app"></div><script type="module" src="/build/${app.file}"></script>`,
        });
    });
    await page.goto('https://shop.test' + path + '?brand=7&q=blu&missing=1&page=2');
    const button = (name) => page.getByRole('button', { name, exact: true });
    const check = (name) => page.getByRole('checkbox', { name, exact: true });
    const dialog = page.getByRole('dialog');
    await button('Apri Remo').click();
    await button('Completa colori mancanti').click();
    await check('Blu rosso').waitFor();
    assert.ok(await check('Blu rosso').isChecked());
    assert.ok(!(await check('Blu bianco').isChecked()));
    await button('Seleziona da palette e nome').click();
    assert.ok(await check('Blu bianco').isChecked());
    assert.ok(!(await check('Blu X99').isChecked()));
    assert.ok(await check('Blu fantasia').isDisabled());
    if (process.env.REMO_SCREENSHOTS) await page.screenshot({ path: process.env.REMO_SCREENSHOTS + '/colors.png' });
    await page.keyboard.press('Escape');
    await dialog.waitFor({ state: 'hidden' });
    assert.equal(writes.length, 0);
    await page.setViewportSize({ width: 375, height: 730 });
    await button('Remo · Completa colori').click();
    await button('Modifica Blu X99').click();
    await button('Usa foto variante').click();
    await page.getByLabel('Esadecimale 1').fill('#xyz');
    assert.ok(await check('Blu X99').isDisabled());
    await page.getByLabel('Esadecimale 1').fill('#0a3456');
    assert.ok(await check('Blu X99').isChecked());
    if (process.env.REMO_SCREENSHOTS)
        await page.screenshot({ path: process.env.REMO_SCREENSHOTS + '/colors-mobile.png' });
    assert.ok(
        await dialog.evaluate(
            (el) =>
                el.scrollWidth <= el.clientWidth &&
                el.querySelector('ul').scrollWidth <= el.querySelector('ul').clientWidth,
        ),
    );
    await button('Rimuovi immagine').click();
    assert.ok(await check('Blu X99').isChecked());
    await button('Modifica Blu fantasia').click();
    await button('Scegli dalla libreria').click();
    await page.getByText('tartan.png').click();
    await button('Usa immagine').click();
    assert.ok(await check('Blu fantasia').isChecked());
    await button('Rivedi selezione').click();
    assert.equal(await dialog.getByRole('listitem').count(), 3);
    assert.equal(writes.length, 0);
    await button('Conferma e applica').click();
    await dialog.waitFor({ state: 'hidden' });
    assert.deepEqual(previews, [
        { brand: '7', q: 'blu' },
        { brand: '7', q: 'blu' },
    ]);
    assert.deepEqual(writes, [
        {
            token: 'preview',
            confirm: true,
            selected: [
                { id: 8, hex_codes: ['#002299', '#f01423'] },
                { id: 22, hex_codes: ['#0a3456'] },
                { id: 32, hex_codes: [], use_image: true, media_id: 9 },
            ],
        },
    ]);
    assert.deepEqual(errors, []);
} finally {
    await browser.close();
}
