import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

const { chromium } = createRequire(import.meta.url)('playwright');
const [origin, phase] = process.argv.slice(2);
const browser = await chromium.launch({ executablePath: process.env.CHROMIUM_PATH });
try {
    for (const [prefix, width] of [
        ['', 1440],
        ['/en', 390],
    ]) {
        const page = await browser.newPage({ viewport: { width, height: 850 } });
        const errors = [];
        const assets = new Set();
        page.setDefaultTimeout(6000);
        page.on('pageerror', (error) => errors.push(error.message));
        await page.route('**/*', (route) =>
            new URL(route.request().url()).origin === origin ? route.continue() : route.abort(),
        );
        page.on('response', (response) => {
            const url = new URL(response.url());
            if (url.pathname.startsWith('/module-assets/product-configurator/') && response.ok()) {
                assets.add(url.pathname.split('/').pop());
            }
        });
        const response = await page.goto(origin + prefix + '/products/maglia-stampa');
        assert.equal(response.status(), 200);
        await page.getByRole('link', { name: prefix ? /Get a quote/ : /Calcola preventivo/ }).click();
        const wizard = page.locator('#product-quote');
        await wizard.getByRole('button', { name: prefix ? /Personalised supply/ : /Fornitura personalizzata/ }).click();
        await wizard.locator('input[type=number]').first().waitFor();
        assert.equal(assets.has('pilot.js'), phase === 'module');
        assert.equal(assets.has('pilot.css'), phase === 'module');
        assert.equal(assets.size, phase === 'module' ? 2 : 0);
        assert.deepEqual(errors, []);
        await page.close();
    }
    console.log(phase, 'HTTP + wizard IT/EN OK');
} finally {
    await browser.close();
}
