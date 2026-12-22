import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { createRequire } from 'node:module';
import { join } from 'node:path';

const { chromium } = createRequire(import.meta.url)('playwright');
const dir = process.argv[2];
const browser = await chromium.launch({ executablePath: process.env.CHROMIUM_PATH });
try {
    for (const width of [390, 1440]) {
        const page = await browser.newPage({ viewport: { width, height: 820 } });
        page.setDefaultTimeout(4000);
        const errors = [];
        page.on('pageerror', (err) => {
            errors.push(err.message);
            console.error(err.message);
        });
        const file = {
            id: 42,
            folder_id: 1,
            name: 'campagna.png',
            content_type: 'image/png',
            width: 900,
            height: 300,
            byte_size: 1200,
        };
        const editors = { '/admin/content/banners/new': 'banner', '/admin/catalog/brands/new': 'brand' };
        const submissions = [];
        await page.route('**/*', async (route) => {
            const url = new URL(route.request().url());
            if (url.origin !== 'https://shop.test') return route.abort();
            if (url.pathname.startsWith('/build/')) return route.fulfill({ path: join('public', url.pathname) });
            if (url.pathname === '/admin/content/popups' && route.request().method() === 'POST')
                return route.fulfill({ status: 204 });
            if (url.pathname === '/admin/media/files') {
                if (route.request().method() === 'POST')
                    return route.fulfill({ status: 201, json: { ...file, id: 43, name: 'nuova.png' } });
                return route.fulfill({
                    json: {
                        files: { data: [file], current_page: 1, last_page: 1, total: 1 },
                        folders: [{ id: 1, name: 'Root', parent_id: null }],
                        root_id: 1,
                    },
                });
            }
            if (['/admin/media/files/42/preview', '/admin/media/files/43/preview'].includes(url.pathname))
                return route.fulfill({
                    contentType: 'image/svg+xml',
                    body: '<svg xmlns="http://www.w3.org/2000/svg" width="900" height="300"/>',
                });
            if (editors[url.pathname]) {
                if (route.request().method() === 'POST') {
                    submissions.push(url.pathname);
                    return route.fulfill({ status: 204 });
                }
                return route.fulfill({
                    contentType: 'text/html',
                    body: await readFile(join(dir, editors[url.pathname] + '.html')),
                });
            }
            if (url.pathname === '/en') {
                const html = await readFile(join(dir, 'english.html'), 'utf8');
                const body = html.replace(
                    /(<script data-page="app" type="application\/json">)(.*?)(<\/script>)/s,
                    (_, start, json, end) => {
                        const data = JSON.parse(json);
                        for (const p of data.props.popups) {
                            p.revision++;
                            p.expires_at = 1893456005;
                            if (p.kind === 'slide') p.delay = 10;
                        }
                        return start + JSON.stringify(data) + end;
                    },
                );
                return route.fulfill({ contentType: 'text/html', body });
            }
            if (route.request().isNavigationRequest())
                return route.fulfill({
                    contentType: 'text/html',
                    body: await readFile(join(dir, url.pathname === '/' ? 'shop.html' : 'admin.html')),
                });
            return route.abort();
        });
        await page.goto('https://shop.test/');
        const dialog = page.getByRole('dialog', { name: 'Test modal' });
        await dialog.waitFor();
        await page.keyboard.press('Escape');
        await dialog.waitFor({ state: 'detached' });
        for (const kind of ['slide', 'banner']) {
            const strip = page
                .locator('section')
                .filter({ hasText: 'Test ' + kind })
                .last();
            await strip.getByRole('button', { name: 'Chiudi messaggio' }).click();
            await strip.waitFor({ state: 'detached' });
        }
        await page.reload();
        await page.getByText('Test fixed', { exact: true }).waitFor();
        assert.equal(await page.getByText(/^Test (slide|banner|modal)$/).count(), 0);
        await page.clock.install({ time: new Date('2030-01-01T00:00:00Z') });
        await page.goto('https://shop.test/en');
        await dialog.waitFor();
        assert.equal(await dialog.getByRole('link').getAttribute('href'), '/en/promotions');
        await page.clock.fastForward(11000);
        await dialog.waitFor({ state: 'detached' });
        assert.equal(await page.getByText(/^Test (fixed|slide|banner|modal)$/).count(), 0);
        const picker = page.getByRole('dialog', { name: 'Scegli un’immagine' });
        async function chooseImage() {
            const choose = page.getByRole('button', { name: 'Scegli dalla libreria' });
            await choose.click();
            await picker.getByText('Carica immagini').waitFor();
            await page.keyboard.press('Escape');
            await picker.waitFor({ state: 'detached' });
            await choose.click();
            await picker.getByRole('button', { name: /campagna.png/ }).click();
            await picker.getByRole('button', { name: 'Usa immagine' }).click();
            await picker.waitFor({ state: 'detached' });
            await page.getByRole('button', { name: 'Sostituisci dalla libreria' }).waitFor();
        }
        for (const [path, editor] of Object.entries(editors)) {
            await page.goto('https://shop.test' + path);
            const banner = editor === 'banner';
            const name = page.locator(banner ? '#banner-label' : '#name');
            await name.fill('Bozza');
            await chooseImage();
            assert.equal(await name.inputValue(), 'Bozza');
            const value = await name.evaluate(
                (input, key) => new FormData(input.form).get(key),
                banner ? 'media_id' : 'logo_key',
            );
            assert.equal(value, banner ? '42' : 'media:42');
            if (banner) {
                await page.getByText('campagna.png · 900 × 300 px').waitFor();
                await page.getByRole('button', { name: 'Sostituisci dalla libreria' }).click();
                await picker.locator('input[type=file]').setInputFiles({
                    name: 'nuova.png',
                    mimeType: 'image/png',
                    buffer: Buffer.from('upload'),
                });
                await picker.getByText('Immagine caricata.').waitFor();
                await picker.getByRole('button', { name: 'Usa immagine' }).click();
                await page.getByText('nuova.png · 900 × 300 px').waitFor();
                assert.equal(await page.locator('input[name=media_id]').inputValue(), '43');
                assert.equal(await name.inputValue(), 'Bozza');
            }
        }
        assert.deepEqual(submissions, []);
        await page.goto('https://shop.test/admin/content/popups');
        await page.getByRole('button', { name: 'Nuovo messaggio' }).click();
        await page.getByLabel('Messaggio', { exact: true }).fill('Messaggio di prova');
        await page.getByText('Messaggio di prova', { exact: true }).first().waitFor();
        assert.equal(await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth), false);
        await chooseImage();
        await page.getByLabel('Ritardo in secondi').fill('');
        await page.getByRole('combobox', { name: 'Formato' }).selectOption('fixed');
        const submission = page.waitForRequest(
            (request) => request.method() === 'POST' && request.url() === 'https://shop.test/admin/content/popups',
        );
        await page.getByRole('button', { name: 'Salva messaggio' }).click();
        const data = (await submission).postDataJSON();
        assert.equal(data.body, 'Messaggio di prova');
        assert.equal(data.media_id, 42);
        assert.equal(data.kind, 'fixed');
        assert.equal(data.delay, 0);
        assert.equal(data.active, false);
        assert.deepEqual(errors, []);
        console.log(width, 'OK');
        await page.close();
    }
} finally {
    await browser.close();
}
