import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { createRequire } from 'node:module';

const { chromium } = createRequire(import.meta.url)('playwright');
const manifest = JSON.parse(await readFile('public/build/manifest.json', 'utf8'));
const app = manifest['resources/js/app.ts'];
const screen = {
    component: 'Shop/Products/Show',
    url: '/products/felpa',
    version: 'test',
    props: {
        errors: {},
        storeLocale: 'it',
        storeCurrency: 'EUR',
        product: {
            id: 1,
            slug: 'felpa',
            name: 'Felpa',
            image: '/front.svg',
            available: true,
            totals: { net: 1000, tax: 220, gross: 1220 },
        },
        gallery: ['/back.svg', '/side.svg'],
        photoKeys: { '/front.svg': 'front', '/back.svg': 'back', '/side.svg': 'side' },
        photoSizes: {},
        selection: { values: [], photo: '', quantity: 1 },
        tariff: { country: 'IT', basis_points: 2200 },
        defaultTaxCountry: 'IT',
        taxCountries: [],
        minimumQuantity: 1,
        firstQuantity: 1,
        packs: 1,
        axes: [],
        variants: [],
        specifications: [],
        related: [],
    },
};
const html = `<!doctype html><html lang="it"><head><meta name="viewport" content="width=device-width">${app.css.map((file) => `<link rel="stylesheet" href="/build/${file}">`).join('')}</head><body><script data-page="app" type="application/json">${JSON.stringify(screen)}</script><div id="app"></div><script type="module" src="/build/${app.file}"></script></body></html>`;
const browser = await chromium.launch({ executablePath: process.env.CHROMIUM_PATH });
try {
    for (const width of [1440, 390]) {
        const page = await browser.newPage({ viewport: { width, height: 840 }, hasTouch: width < 600 });
        page.setDefaultTimeout(5000);
        const errors = [];
        page.on('pageerror', (err) => errors.push(err.message));
        await page.route('**/*', (route) => {
            const url = new URL(route.request().url());
            if (url.origin !== 'https://shop.test') return route.abort();
            if (url.pathname.startsWith('/build/assets/')) return route.fulfill({ path: 'public' + url.pathname });
            if (url.pathname === screen.url) return route.fulfill({ contentType: 'text/html', body: html });
            if (Object.hasOwn(screen.props.photoKeys, url.pathname)) {
                return route.fulfill({
                    contentType: 'image/svg+xml',
                    body: '<svg xmlns="http://www.w3.org/2000/svg" width="900" height="1200"><rect width="900" height="1200" fill="skyblue"/></svg>',
                });
            }
            return route.abort();
        });
        await page.goto('https://shop.test' + screen.url);
        const open = page.getByRole('button', { name: 'Ingrandisci immagine di Felpa' });
        const viewer = page.getByRole('dialog', { name: 'Galleria del prodotto' });
        const button = (name) => viewer.getByRole('button', { name, exact: true });
        const press = (element) => (width < 600 ? element.tap() : element.click());
        await press(page.getByRole('link', { name: 'Foto successiva' }));
        await page.waitForURL(/photo=back/);
        await press(open);
        await viewer.locator('img[src="/back.svg"]').waitFor();
        await press(button('Ingrandisci'));
        await viewer.getByText('150%').waitFor();
        await press(button('Reimposta zoom'));
        await viewer.getByText('100%').waitFor();
        await page.keyboard.press('ArrowRight');
        await viewer.locator('img[src="/side.svg"]').waitFor();
        await press(viewer.locator('img'));
        await viewer.getByText('200%').waitFor();
        const image = viewer.locator('img');
        const before = await image.boundingBox();
        const x = before.x + before.width / 2;
        const y = before.y + before.height / 2;
        await page.mouse.move(x, y);
        await page.mouse.down();
        await page.mouse.move(x, y + 80, { steps: 4 });
        assert((await image.boundingBox()).y > before.y);
        await page.mouse.move(x, y, { steps: 4 });
        await page.mouse.up();
        await viewer.getByText('200%').waitFor();
        await press(button('Foto successiva'));
        await viewer.locator('img[src="/front.svg"]').waitFor();
        await viewer.getByText('100%').waitFor();
        await press(button('Foto precedente'));
        await viewer.locator('img[src="/side.svg"]').waitFor();
        await page.keyboard.press('Escape');
        await viewer.waitFor({ state: 'hidden' });
        assert(await open.evaluate((el) => el === document.activeElement));
        assert.equal(await open.locator('img').getAttribute('src'), '/side.svg');
        assert.equal(await page.locator('section nav [aria-current="true"] img').getAttribute('src'), '/side.svg');
        assert.deepEqual(errors, []);
        await page.close();
    }
} finally {
    await browser.close();
}
