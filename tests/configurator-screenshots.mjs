import assert from 'node:assert/strict';
import { mkdir, readFile, writeFile } from 'node:fs/promises';
import { createRequire } from 'node:module';
import { join } from 'node:path';

const { chromium } = createRequire(import.meta.url)('playwright');
const [input, output] = process.argv.slice(2);
await mkdir(output, { recursive: true });
const browser = await chromium.launch({ executablePath: process.env.CHROMIUM_PATH });
const results = [];
try {
    for (const lang of ['it', 'en']) {
        for (const step of ['product', 'cart', 'checkout']) {
            const name = lang + '-' + step;
            const html = await readFile(join(input, name + '.html'), 'utf8');
            const data = JSON.parse(html.match(/<script data-page="app" type="application\/json">(.*?)<\/script>/s)[1]);
            assert.equal(data.props.storeLocale, lang);
            const page = await browser.newPage({ viewport: { width: 1440, height: 1000 }, locale: lang });
            const errors = [];
            const assets = new Map();
            const moduleFiles = new Set();
            page.on('pageerror', (error) => errors.push(error.message));
            await page.route('**/*', async (route) => {
                const url = new URL(route.request().url());
                if (url.origin !== 'https://shop.test') return route.abort();
                if (route.request().isNavigationRequest())
                    return route.fulfill({ contentType: 'text/html', body: html });
                if (url.pathname.includes('/module-assets/')) moduleFiles.add(url.pathname.split('/').pop());
                if (/\/module-assets\/product-configurator\/[a-f0-9]{64}\/pilot\.(js|css)$/.test(url.pathname)) {
                    const path = join('modules/product-configurator/assets', url.pathname.split('/').pop());
                    assets.set(path, (await readFile(path)).length);
                    return route.fulfill({ path });
                }
                if (/^\/build\/assets\/[\w.-]+$/.test(url.pathname)) {
                    const path = 'public' + url.pathname;
                    assets.set(path, (await readFile(path)).length);
                    return route.fulfill({ path });
                }
                return route.abort();
            });
            await page.goto(new URL(data.url, 'https://shop.test').href);
            await page.locator('#app main').first().waitFor({ timeout: 5000 });
            await page.waitForLoadState('networkidle');
            assert.deepEqual(errors, []);
            const body = await page.locator('body').innerText();
            if (step === 'product') {
                assert.deepEqual(moduleFiles, new Set(['pilot.css', 'pilot.js']));
                const bytes = [...assets.entries()]
                    .filter(([name]) => name.startsWith('modules/'))
                    .reduce((n, [, size]) => n + size, 0);
                assert.ok(bytes > 0 && bytes <= 100000, 'storefront module size: ' + bytes);
                await page
                    .getByText(lang === 'it' ? 'Calcola il tuo preventivo' : 'Build your quote', { exact: true })
                    .waitFor({ timeout: 5000 });
                await page.locator('#product-quote').screenshot({ path: join(output, lang + '-wizard.png') });
            } else {
                assert.match(body, /620[.,]00/);
            }
            await page.screenshot({ fullPage: true, path: join(output, name + '.png') });
            results.push({
                name,
                assets: assets.size,
                bytes: [...assets.values()].reduce((a, b) => a + b, 0),
            });
            await page.setViewportSize({ width: 390, height: 844 });
            if (step === 'product') {
                await page.locator('#product-quote').waitFor({ state: 'visible' });
            }
            await page.screenshot({ fullPage: true, path: join(output, name + '-mobile.png') });
            assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth), name);
            assert.deepEqual(errors, []);
            await page.close();
        }
    }
    await writeFile(join(output, 'assets.json'), JSON.stringify(results, null, 2) + '\n');
} finally {
    await browser.close();
}
