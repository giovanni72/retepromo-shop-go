import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

// Run only on a disposable shop seeded with tests/fixtures/header-search.sql.
const { chromium } = createRequire(import.meta.url)('playwright');
const origin = 'http://127.0.0.1:18632';
const browser = await chromium.launch({ executablePath: process.env.CHROMIUM_PATH });
try {
    for (const width of [1366, 390, 320]) {
        const page = await browser.newPage({
            viewport: { width, height: width === 320 ? 640 : 850 },
            locale: 'it-IT',
            reducedMotion: 'reduce',
        });
        page.setDefaultTimeout(7500);
        const errors = [];
        page.on('pageerror', (err) => errors.push(err.message));
        page.on('request', (req) => {
            if (/\/(ai-search|assistant)(\/|$)/.test(req.url())) errors.push(req.url());
        });
        page.on('response', (resp) => {
            if (resp.status() >= 500) errors.push(resp.url());
        });
        const snapshot = async (label) => {
            assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1));
            if (process.env.SEARCH_SCREENSHOTS)
                await page.screenshot({ path: process.env.SEARCH_SCREENSHOTS + '/' + label + '-' + width + '.png' });
        };
        assert.equal((await page.goto(origin + '/products')).status(), 200);
        const launch = page.locator('summary[aria-label="Cerca nel catalogo"]');
        const input = page.locator('#store-catalog-search');
        await launch.click();
        await input.fill('borraccia');
        const panel = page.getByRole('navigation', { name: 'Prodotti suggeriti' });
        await panel.getByText('288 prodotti').waitFor();
        assert.equal(await panel.locator('a[href*="/products/"]').count(), 5);
        await snapshot('shop');
        await input.press('ArrowDown');
        assert.ok(await page.locator('[data-search-choice]:focus').count());
        await page.keyboard.press('ArrowUp');
        assert.ok(await input.evaluate((el) => document.activeElement === el));
        await input.fill('magliete');
        await panel.getByText(/Forse cercavi/).waitFor();
        await input.fill('felpe blu XL disponibili');
        await panel.getByText('Nessun prodotto corrisponde alla ricerca.').waitFor();
        await input.fill('borracce blu disponibili');
        await panel.getByText('72 prodotti').waitFor();
        await panel.getByRole('button', { name: /Mostra tutti/ }).click();
        await page.waitForURL(
            (url) => url.searchParams.get('available') === 'true' && url.searchParams.get('color') === 'blue',
        );
        await page.locator('main a[href*="/products/"]').first().waitFor();
        await launch.click();
        await input.fill('');
        await page.getByText('Ricerche recenti').waitFor();
        await page.getByRole('button', { name: 'borracce blu disponibili', exact: true }).waitFor();
        await page.locator('header').getByRole('button', { name: 'Azzera' }).click();
        assert.equal(await page.getByText('Ricerche recenti').count(), 0);
        await input.press('Escape');
        assert.equal(await input.isVisible(), false);
        await launch.click();
        await input.fill('termineignoto');
        await input.press('Enter');
        await page.waitForURL('**/search/termineignoto*');
        assert.deepEqual(errors, []);
        console.log(width, 'OK');
        await page.close();
    }
} finally {
    await browser.close();
}
