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
    const sample = Array.from({ length: 1082 }, (_, i) => ({
        id: i + 1,
        name: 'Blu ' + (i + 1),
        name_en: '',
        source: '',
        hex_codes: [],
        photo_id: 0,
        review_only: false,
    }));
    Object.assign(sample[0], { source: 'palette', hex_codes: ['#098765'] });
    Object.assign(sample[1], { source: 'photo', hex_codes: ['#012478'], photo_id: 7 });
    Object.assign(sample[2], { source: 'pattern' });
    Object.assign(sample[3], { review_only: true });
    const groups = [];
    const estimates = new Map();
    let automatic = false;
    let usedOnly = false;
    let pauseTrial = false;
    let failTrial = false;
    const writes = [];
    const previews = [];
    const analyses = [];
    await page.route('**/*', async (route) => {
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
        if (url.pathname === '/admin/remo/color-analysis') {
            const data = request.postDataJSON();
            analyses.push(data);
            if (automatic && estimates.has(data.token)) {
                if (pauseTrial && data.offset === 0 && data.token === 'group1')
                    await new Promise((resolve) => setTimeout(resolve, 350));
                if (failTrial && data.token === 'group2') return route.fulfill({ status: 503 });
                return route.fulfill({
                    json: { model: 'qwen4-35b', rows: estimates.get(data.token).slice(data.offset, data.offset + 8) },
                });
            }
            if (data.token === 'all' && analyses.length === 2) return route.fulfill({ status: 503 });
            const rows =
                data.token === 'all'
                    ? [{ id: 45, hex_codes: ['#9CAF88'] }]
                    : [
                          { id: 13, hex_codes: ['#002299', '#FDFDFD'] },
                          { id: 22, hex_codes: ['#012478'] },
                      ];
            return route.fulfill({ json: { model: 'qwen4-35b', rows } });
        }
        if (url.pathname === '/admin/remo/color-matches') {
            if (request.method() === 'POST') {
                const { scope, after, ids, snapshot } = request.postDataJSON();
                if (automatic && (ids || snapshot)) {
                    assert.equal(url.searchParams.get('brand'), '7');
                    assert.equal(url.searchParams.get('q'), 'blu');
                    assert.equal(scope, usedOnly ? 'used' : 'all');
                    if (snapshot) return route.fulfill({ json: { ids: sample.map((row) => row.id) } });
                    groups.push(ids);
                    const token = 'group' + groups.length;
                    const rows = ids.map((id) => sample[id - 1]);
                    const candidates = rows.filter((row) => !['pattern', 'palette'].includes(row.source));
                    estimates.set(
                        token,
                        candidates.map(({ id }) => ({
                            id,
                            hex_codes: id === 1082 ? [] : ['#9CAF88'],
                            proof: id === 51 ? '' : 'ok-' + id,
                        })),
                    );
                    return route.fulfill({
                        json: { token, rows, next: 0, remaining: rows.length, ai_count: candidates.length },
                    });
                }
                previews.push({ ...Object.fromEntries(url.searchParams), scope, after });
                if (scope === 'all' && after)
                    return route.fulfill({
                        json: { token: 'last', rows: [proposals[0]], next: 0, remaining: 1, ai_count: 0 },
                    });
                if (scope === 'all')
                    return route.fulfill({
                        json: {
                            token: 'all',
                            rows: [{ id: 45, name: 'Verde salvia', source: '', hex_codes: [], photo_id: 0 }],
                            next: 45,
                            remaining: 2,
                            ai_count: 1,
                        },
                    });
                const rows = proposals.map((p) => ({ photo_id: 0, ...p }));
                return route.fulfill({
                    json: { token: 'preview', rows, next: 0, remaining: rows.length, ai_count: 2 },
                });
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
    await page.getByText('#fdfdfd').waitFor();
    await button('Seleziona proposte').click();
    assert.ok(await check('Blu bianco').isChecked());
    assert.ok(!(await check('Blu X99').isChecked()));
    assert.ok(await check('Blu fantasia').isDisabled());
    if (process.env.REMO_SCREENSHOTS) await page.screenshot({ path: process.env.REMO_SCREENSHOTS + '/colors.png' });
    await button('Deseleziona proposte').click();
    await button('Tutti i mancanti').click();
    await page.getByText(/AI locale non disponibile/).waitFor();
    await button('Riprova con AI').click();
    await page.getByText('#9caf88').waitFor();
    assert.ok(!(await check('Verde salvia').isChecked()));
    assert.deepEqual(analyses, [
        { token: 'preview', offset: 0 },
        { token: 'all', offset: 0 },
        { token: 'all', offset: 0 },
    ]);
    await check('Verde salvia').check();
    await button('Rivedi selezione').click();
    assert.equal(writes.length, 0);
    await button('Conferma e applica').click();
    await check('Blu rosso').waitFor();
    assert.equal(await button('Tutti i mancanti').getAttribute('aria-pressed'), 'true');
    assert.deepEqual(writes, [{ token: 'all', confirm: true, selected: [{ id: 45, hex_codes: ['#9caf88'] }] }]);
    writes.length = 0;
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
        { brand: '7', q: 'blu', scope: 'used', after: 0 },
        { brand: '7', q: 'blu', scope: 'all', after: 0 },
        { brand: '7', q: 'blu', scope: 'all', after: 45 },
        { brand: '7', q: 'blu', scope: 'used', after: 0 },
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
    automatic = true;
    writes.length = 0;
    async function prepare() {
        await button('Remo · Completa colori').click();
        await check('Blu rosso').waitFor();
        await button('Tutti i mancanti').click();
        await check('Verde salvia').waitFor();
        await button('Elabora in automatico').click();
        await page.getByText('Elabora 1082 colori in «Example»').waitFor();
        assert.equal(writes.length, 0);
    }
    await prepare();
    await button('Indietro').click();
    assert.equal(writes.length, 0);
    await button('Elabora in automatico').click();
    await button('Avvia e salva gli HEX affidabili').click();
    await page.getByText('Elaborazione completata').waitFor({ timeout: 20000 });
    assert.equal(groups.length, 22);
    assert.deepEqual(
        groups.flat(),
        sample.map((row) => row.id),
    );
    assert.equal(groups.at(-1).length, 32);
    assert.equal(writes.length, 22);
    assert.ok(writes.every((w) => w.automatic && w.confirm && w.selected.length <= 50));
    const uncertainIds = [2, 3, 4, 51, 1082];
    const automaticChoices = writes.flatMap((w) => w.selected);
    assert.deepEqual(
        automaticChoices.map((item) => item.id),
        sample.map((row) => row.id).filter((id) => !uncertainIds.includes(id)),
    );
    assert.ok(
        automaticChoices.every(
            (c) =>
                !c.media_id &&
                !c.use_image &&
                (c.id === 1 ? c.hex_codes[0] === '#098765' : c.proof === 'ok-' + c.id && c.hex_codes[0] === '#9caf88'),
        ),
    );
    await page.getByText('1077', { exact: true }).waitFor();
    if (process.env.REMO_SCREENSHOTS) await page.screenshot({ path: process.env.REMO_SCREENSHOTS + '/complete.png' });
    const calls = analyses.length;
    await button('Verifica incerti').click();
    await check('Blu 51').waitFor();
    assert.deepEqual(groups.at(-1), uncertainIds);
    assert.equal(analyses.length, calls);
    assert.equal(await dialog.getByRole('listitem').count(), 5);
    for (const id of uncertainIds) assert.ok(!(await check('Blu ' + id).isChecked()));
    await check('Blu 51').check();
    await button('Rivedi selezione').click();
    await button('Conferma e applica').click();
    await dialog.waitFor({ state: 'hidden' });
    assert.deepEqual(writes.at(-1), {
        token: 'group23',
        confirm: true,
        selected: [{ id: 51, hex_codes: ['#9caf88'] }],
    });
    // A pause and a failed inference must not repeat a committed batch.
    await page.setViewportSize({ width: 1150, height: 840 });
    groups.length = writes.length = 0;
    pauseTrial = failTrial = true;
    await prepare();
    await button('Avvia e salva gli HEX affidabili').click();
    await button('Pausa').click();
    await page.getByText('In pausa', { exact: true }).waitFor();
    assert.equal(writes.length, 1);
    await button('Riprendi').click();
    await page.getByText(/Elaborazione sospesa/).waitFor();
    assert.equal(writes.length, 1);
    failTrial = false;
    await button('Riprendi').click();
    await page.getByText('Elaborazione completata').waitFor({ timeout: 20000 });
    assert.equal(writes.length, 22);
    assert.deepEqual(groups[1], groups[2]);
    assert.deepEqual(
        writes.flatMap((w) => w.selected),
        automaticChoices,
    );
    // Even a full batch without any eligible choice must advance to the next one.
    await page.keyboard.press('Escape');
    await dialog.waitFor({ state: 'hidden' });
    groups.length = writes.length = 0;
    usedOnly = true;
    sample.length = 51;
    for (const row of sample) Object.assign(row, { source: 'pattern', hex_codes: [], review_only: true });
    await button('Remo · Completa colori').click();
    await check('Blu rosso').waitFor();
    await button('Elabora in automatico').click();
    await page.getByText('Elabora 51 colori in «Example»').waitFor();
    await button('Avvia e salva gli HEX affidabili').click();
    await page.getByText('Elaborazione completata').waitFor();
    assert.equal(writes.length, 0);
    assert.deepEqual(
        groups.map((g) => g.length),
        [50, 1],
    );
    await button('Verifica incerti').click();
    await check('Blu 50').waitFor();
    await button('Lotto successivo').click();
    await check('Blu 51').waitFor();
    assert.equal(writes.length, 0);
    assert.deepEqual(errors, []);
} finally {
    await browser.close();
}
