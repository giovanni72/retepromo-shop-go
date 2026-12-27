import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { createRequire } from 'node:module';

const { chromium } = createRequire(import.meta.url)('playwright');
const manifest = JSON.parse(await readFile('public/build/manifest.json', 'utf8'));
const app = manifest['resources/js/app.ts'];
const productPage = {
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
const html = (screen) =>
    `<!doctype html><html lang="it"><head><meta name="viewport" content="width=device-width">${app.css.map((file) => `<link rel="stylesheet" href="/build/${file}">`).join('')}</head><body><script data-page="app" type="application/json">${JSON.stringify(screen)}</script><div id="app"></div><script type="module" src="/build/${app.file}"></script></body></html>`;

async function assertSelectedVisible(selected) {
    const visible = await selected.evaluate(async (el) => {
        const track = el.closest('.overflow-x-auto');
        let previous = track.scrollLeft;
        for (let stable = 0; stable < 3;) {
            await new Promise(requestAnimationFrame);
            stable = previous === track.scrollLeft ? stable + 1 : 0;
            previous = track.scrollLeft;
        }
        const photo = el.getBoundingClientRect();
        const strip = track.getBoundingClientRect();
        return photo.left >= strip.left && photo.right <= strip.right;
    });
    assert(visible, 'The selected thumbnail should stay inside the visible part of the strip');
}

const browser = await chromium.launch({ executablePath: process.env.CHROMIUM_PATH });
try {
    for (const width of [1440, 390]) {
        const screen = structuredClone(productPage);
        const page = await browser.newPage({
            viewport: { width, height: 840 },
            hasTouch: width < 600,
            reducedMotion: 'reduce',
        });
        page.setDefaultTimeout(5000);
        const errors = [];
        page.on('pageerror', (err) => errors.push(err.message));
        await page.route('**/*', (route) => {
            const url = new URL(route.request().url());
            if (url.origin !== 'https://shop.test') return route.abort();
            if (url.pathname.startsWith('/build/assets/')) return route.fulfill({ path: 'public' + url.pathname });
            if (url.pathname === screen.url) return route.fulfill({ contentType: 'text/html', body: html(screen) });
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
        const image = viewer.getByRole('img', { name: 'Felpa' });
        const thumbnails = viewer.getByRole('navigation', { name: 'Immagini prodotto' });
        const selected = thumbnails.locator('[aria-current="true"] img');
        const button = (name) => viewer.getByRole('button', { name, exact: true });
        const press = (element) => (width < 600 ? element.tap() : element.click());
        await press(page.getByRole('link', { name: 'Foto successiva' }));
        await page.waitForURL(/photo=back/);
        await press(open);
        await image.waitFor();
        assert.equal(await image.getAttribute('src'), '/back.svg');
        assert.equal(await selected.getAttribute('src'), '/back.svg');
        assert.equal(await thumbnails.getByRole('link').count(), 3);
        assert.equal(await thumbnails.getByRole('button').count(), 0);
        await press(button('Ingrandisci'));
        await viewer.getByText('150%').waitFor();
        await press(button('Reimposta zoom'));
        await viewer.getByText('100%').waitFor();
        await page.keyboard.press('ArrowRight');
        await viewer.getByText('Foto 3 di 3').waitFor();
        assert.equal(await selected.getAttribute('src'), '/side.svg');
        await press(image);
        await viewer.getByText('200%').waitFor();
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
        await viewer.getByText('Foto 1 di 3').waitFor();
        await viewer.getByText('100%').waitFor();
        await press(button('Foto precedente'));
        await viewer.getByText('Foto 3 di 3').waitFor();
        await press(button('Ingrandisci'));
        await press(thumbnails.getByRole('link').first());
        await viewer.getByText('Foto 1 di 3').waitFor();
        await viewer.getByText('100%').waitFor();
        assert.equal(await image.getAttribute('src'), '/front.svg');
        await press(thumbnails.getByRole('link').last());
        await viewer.getByText('Foto 3 di 3').waitFor();
        assert.equal(await image.getAttribute('src'), '/side.svg');
        assert.equal(await selected.getAttribute('src'), '/side.svg');
        await page.keyboard.press('Escape');
        await viewer.waitFor({ state: 'hidden' });
        assert(await open.evaluate((el) => el === document.activeElement));
        assert.equal(await open.locator('img').getAttribute('src'), '/side.svg');
        assert.equal(await page.locator('section > nav [aria-current="true"] img').getAttribute('src'), '/side.svg');
        for (let i = 4; i <= 31; i++) {
            const url = `/color-${i}.svg`;
            screen.props.gallery.push(url);
            screen.props.photoKeys[url] = String(i);
        }
        await page.goto('https://shop.test' + screen.url);
        const strip = page.getByRole('navigation', { name: 'Immagini prodotto' });
        const track = strip.locator('.overflow-x-auto');
        await press(strip.getByRole('button', { name: 'Scorri le foto del prodotto a destra' }));
        const position = await track.evaluate((el) => el.scrollLeft);
        assert(position > 0);
        await page.locator('#cart-quantity').fill('2');
        await strip.locator('a[href*="quantity=2"]').first().waitFor();
        assert.equal(await track.evaluate((el) => el.scrollLeft), position);

        await press(open);
        await page.emulateMedia({ reducedMotion: 'no-preference' });
        await press(button('Scorri le foto del prodotto a destra'));
        await thumbnails
            .getByRole('button', { name: 'Scorri le foto del prodotto a sinistra', disabled: false })
            .waitFor();
        assert.equal(await image.getAttribute('src'), '/front.svg');
        await page.keyboard.press('ArrowRight');
        await viewer.getByText('Foto 2 di 31').waitFor();
        await assertSelectedVisible(selected);
        await press(button('Foto precedente'));
        await viewer.getByText('Foto 1 di 31').waitFor();
        await press(button('Foto precedente'));
        await viewer.getByText('Foto 31 di 31').waitFor();
        assert.equal(await selected.getAttribute('src'), '/color-31.svg');
        await page.setViewportSize({ width: width === 1440 ? 360 : 1440, height: 800 });
        await thumbnails
            .getByRole('button', { name: 'Scorri le foto del prodotto a destra', disabled: true })
            .waitFor();
        await assertSelectedVisible(selected);
        assert.deepEqual(errors, []);
        await page.close();
    }
} finally {
    await browser.close();
}
