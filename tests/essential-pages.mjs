import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { createRequire } from 'node:module';

const { chromium } = createRequire(import.meta.url)('playwright');
const manifest = JSON.parse(await readFile('public/build/manifest.json', 'utf8'));
const app = manifest['resources/js/app.ts'];
const html = (data) =>
    `<!doctype html><html lang="it"><head><meta name="viewport" content="width=device-width">${app.css.map((file) => `<link rel="stylesheet" href="/build/${file}">`).join('')}</head><body><script data-page="app" type="application/json">${JSON.stringify(data)}</script><div id="app"></div><script type="module" src="/build/${app.file}"></script></body></html>`;
const topics = ['terms', 'privacy', 'cookies', 'shipping', 'returns'].map((kind, i) => ({
    kind,
    page_name: i === 0 ? 'Contratto' : '',
    page_id: i === 0 ? 8 : 0,
    version: i === 0 ? 1 : 0,
    revision: i === 0 ? 4 : 0,
    published: i === 0,
    changes: i === 0 ? ['partita_iva'] : [],
    missing: i === 0 ? ['en', 'fr'] : [],
}));
const templates = topics.map(({ kind }) => ({ kind, version: 2, body: 'Nuovo testo', body_en: 'New text' }));
const admin = {
    admin: { name: 'Anna', owner: true },
    adminPermissions: ['pages.read', 'pages.write', 'settings.read'],
    adminLocale: 'it',
    shopNetwork: false,
    templates,
};
const publicProps = {
    storeLocale: 'en',
    contentNavigation: [{ name: 'Dati', name_en: 'Data', roles: 'cookies,privacy', slug: 'dati', footer_menu: true }],
};
const totals = { gross: '1000', net: '820', tax: '180' };
const browser = await chromium.launch({ executablePath: process.env.CHROMIUM_PATH });
try {
    for (const width of [375, 1440]) {
        const page = await browser.newPage({ viewport: { width, height: 900 } });
        page.setDefaultTimeout(5000);
        const errors = [];
        page.on('pageerror', (err) => errors.push(err.message));
        let view, submitted;
        await page.route('**/*', async (route) => {
            const request = route.request(),
                url = new URL(request.url());
            if (url.origin !== 'https://shop.test') return route.abort();
            if (url.pathname.startsWith('/build/assets/')) return route.fulfill({ path: 'public' + url.pathname });
            if (request.method() === 'POST') {
                submitted = { path: url.pathname, data: request.postDataJSON() };
                return route.fulfill({ status: 204 });
            }
            if (url.pathname === view.url) return route.fulfill({ contentType: 'text/html', body: html(view) });
            return route.abort();
        });
        async function visit(component, url, props) {
            view = { component, url, version: 'test', props: { name: 'Forma', errors: {}, ...props } };
            await page.goto('https://shop.test' + url);
            await page.locator('h1').first().waitFor();
            assert.deepEqual(errors, []);
            assert.ok(
                await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
                component + ' overflow',
            );
        }
        await visit('Admin/Content/Pages', '/admin/content/pages', {
            ...admin,
            coverage: { ready: 0, items: topics, required: true },
            pages: {
                data: [{ id: 7, revision: 0, slug: 'contatti', name: 'Contatti', published: true }],
                total: 1,
                last_page: 1,
                current_page: 1,
            },
            comparison: { kind: 'terms', body: 'Testo vigente', body_en: 'Current text' },
        });
        await page.getByText('Testo vigente', { exact: true }).waitFor();
        await page.getByText('Nuovo testo', { exact: true }).waitFor();
        const terms = page.locator('#topic-terms');
        await terms.getByText('Da rivedere', { exact: true }).waitFor();
        assert.equal(
            await terms.getByText('EN', { exact: true }).getAttribute('href'),
            '/admin/content/pages/8?language=en',
        );
        assert.match(await terms.getByText('FR', { exact: true }).getAttribute('href'), /kind=pages&locale=fr/);
        assert.equal(await page.getByRole('button', { name: 'Crea da modello' }).count(), 4);
        await page.getByRole('combobox', { name: /Associa argomento/ }).selectOption('privacy');
        const sent = page.waitForRequest((r) => r.method() === 'POST');
        await page.getByRole('button', { name: 'Associa argomento' }).click();
        await sent;
        assert.equal(submitted.path, '/admin/content/pages/assignments');
        assert.deepEqual(submitted.data, { kind: 'privacy', revision: 0, page_id: 7, page_revision: 0 });
        const entry = {
            id: 8,
            revision: 1,
            name: 'Contratto',
            slug: 'vendita',
            body: '<p>Condizioni</p>',
            rich: true,
            name_en: 'Terms',
            body_en: '<p>Terms</p>',
            rich_en: true,
            sort_order: 0,
            published: true,
        };
        await visit('Admin/Content/PageForm', '/admin/content/pages/8', {
            ...admin,
            entry,
            form: entry,
            canWrite: true,
            canReadMedia: false,
            termsPage: true,
            changes: ['partita_iva'],
            reviewToken: 'revision-data',
            activeLanguage: 'it',
            action: '/admin/content/pages/8',
            linked: true,
            csrfToken: 'test',
        });
        await page.getByText('Partita IVA', { exact: true }).waitFor();
        assert.equal(await page.locator('button[name="picker_action"]').count(), 0);
        const verify = page.getByRole('checkbox', { name: /Ho verificato i dati/ });
        assert.ok(!(await verify.isChecked()));
        await verify.check();
        assert.equal(await verify.getAttribute('value'), 'revision-data');
        await visit('Admin/Content/Pages', '/admin/content/pages', {
            ...admin,
            shopNetwork: true,
            pages: { data: [], total: 0, last_page: 1, current_page: 1 },
        });
        await page.locator('a[href="/admin/content/templates"]').first().waitFor();
        assert.equal(await page.locator('#topic-terms').count(), 0);
        await visit('Admin/Content/Templates', '/admin/content/templates', {
            ...admin,
            shopNetwork: true,
            variables: ['nome_negozio'],
        });
        await page.getByRole('button', { name: /Informativa privacy/ }).click();
        const publish = page.getByRole('button', { name: 'Pubblica nuova versione' });
        assert.ok(await publish.isDisabled());
        await page.locator('textarea:visible').first().fill('Testo rivisto');
        assert.ok(await publish.isEnabled());
        const saved = page.waitForRequest((r) => r.method() === 'POST');
        await publish.click();
        const published = await saved;
        assert.equal(new URL(published.url()).pathname, '/admin/content/templates');
        assert.deepEqual(published.postDataJSON(), {
            kind: 'privacy',
            version: 2,
            body: 'Testo rivisto',
            body_en: 'New text',
        });
        await visit('Shop/Auth/Register', '/en/register', {
            ...publicProps,
            fields: [],
            choices: {},
            registrationMode: 'immediate',
            csrfToken: 'test',
            initialType: 'private',
            initialValues: {},
        });
        assert.equal(
            await page.getByRole('link', { name: 'Read the privacy policy' }).getAttribute('href'),
            '/en/pages/dati',
        );
        await visit('Shop/Cart/Checkout', '/en/checkout', {
            ...publicProps,
            terms: { title: 'Terms of sale', locale: 'en', body: 'Exact edition', digest: 'abc' },
            quote: { shipping: [], payment: [], currency: 'EUR', cart: { lines: [], country: 'IT', totals }, totals },
            selection: { country: 'IT', address: 0, shipping: 1, payment: 2 },
            countries: ['IT'],
            addresses: [],
            cartRevision: 1,
            detailsSaved: true,
            reviewToken: 'review',
        });
        assert.equal(await page.locator('footer a[href="/en/pages/dati"]').count(), 1);
        assert.equal(
            await page.getByRole('link', { name: 'Read the privacy policy' }).getAttribute('href'),
            '/en/pages/dati',
        );
        const order = page.locator('form[action="/en/checkout/guest-orders"] button[type="submit"]');
        await page.locator('input[name="confirm"]').check();
        assert.ok(await order.isDisabled());
        await page.getByText('Terms of sale', { exact: true }).click();
        await page.getByText('Exact edition', { exact: true }).waitFor();
        await page.locator('input[name="accept_terms"]').check();
        assert.ok(await order.isEnabled());
        const placed = page.waitForRequest((r) => r.method() === 'POST');
        await order.click();
        const req = await placed;
        assert.equal(req.postDataJSON().accept_terms, true);
        assert.deepEqual(errors, []);
        await page.close();
    }
} finally {
    await browser.close();
}
