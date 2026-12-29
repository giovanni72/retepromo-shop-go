import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

// Run against the local demo with AI search and the classic configurator enabled.
const { chromium } = createRequire(import.meta.url)('playwright');
const origin = 'http://demo.localhost:8000';
const browser = await chromium.launch({ executablePath: process.env.CHROMIUM_PATH });
try {
    for (const width of [1366, 390, 320]) {
        const page = await browser.newPage({
            viewport: { width, height: 850 },
            locale: 'it-IT',
            reducedMotion: 'reduce',
        });
        const errors = [];
        page.on('pageerror', (err) => errors.push(err.message));
        page.on('request', (req) => {
            if (/\/assistant\/|\/CommercialAssistant-/.test(req.url())) errors.push(req.url());
        });
        const snap = async (label) => {
            await page.evaluate(() => document.fonts.ready);
            assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1));
            assert.equal(await page.locator('#launch, .remo-panel, .quote-toggle').count(), 0);
            if (process.env.REMO_SCREENSHOTS)
                await page.screenshot({ path: process.env.REMO_SCREENSHOTS + '/' + label + '-' + width + '.png' });
        };
        const status = page.waitForResponse(origin + '/ai-search');
        assert.equal((await page.goto(origin + '/')).status(), 200);
        assert.deepEqual(await (await status).json(), { enabled: true, assistant: false });
        const search = page.locator('summary[aria-label="Cerca con Remo"]');
        await search.waitFor();
        await search.click();
        const input = page.locator('#store-catalog-search');
        await input.waitFor();
        await snap('search');
        if (width !== 320) {
            const query = 'borracce blu disponibili';
            await input.fill(query);
            const ai = page.waitForResponse(
                (response) => response.url() === origin + '/ai-search' && response.request().method() === 'POST',
            );
            await input.press('Enter');
            const response = await ai;
            assert.equal(response.status(), 200);
            const filters = await response.json();
            console.log(width, filters);
            assert.equal(filters.color, 'blue');
            assert.equal(filters.available, true);
            await page.waitForURL(
                (url) => url.searchParams.get('color') === 'blue' && url.searchParams.get('available') === 'true',
            );
            const edit = page.getByRole('button', { name: 'Modifica la ricerca con Remo' });
            await edit.waitFor();
            await page.locator('main a[href*="/products/"]').first().waitFor();
            await snap('results');
            await edit.click();
            assert.equal(await input.inputValue(), query);
            await input.press('Escape');
            await search.click();
        }
        await input.fill('PRM-PC484');
        const product = page.locator('header a[href*="/products/borracce-alum-drink-500-pc484-"]').first();
        await product.click();
        await page.waitForURL('**/products/borracce-alum-drink-500-pc484-*');
        const quote = page.locator('#product-quote');
        const supply = quote
            .locator('fieldset button')
            .filter({ hasText: /personalizzat/i })
            .first();
        await supply.waitFor();
        await quote.scrollIntoViewIfNeeded();
        await snap('classic');
        await supply.click();
        const quantity = quote.locator('input[type="number"]:enabled:visible').first();
        await quantity.waitFor();
        const priced = page.waitForResponse(
            (response) => response.url().endsWith('/quote') && response.request().method() === 'POST',
        );
        await quantity.fill('100');
        const amount = await priced;
        assert.equal(amount.status(), 200);
        const prices = await amount.json();
        assert.ok(Number(prices.goods_gross) > 0 && prices.options.some((option) => option.allows_upload));
        assert.deepEqual(errors, []);
        console.log('OK', width, 'PRM-PC484', prices.goods_gross, prices.options.length);
        await page.close();
    }
} finally {
    await browser.close();
}
