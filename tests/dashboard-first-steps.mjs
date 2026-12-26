import assert from 'node:assert/strict';
import { createRequire } from 'node:module';
import { readFile } from 'node:fs/promises';

const { chromium } = createRequire(import.meta.url)('playwright');
const manifest = JSON.parse(await readFile('public/build/manifest.json', 'utf8'));
const app = manifest['resources/js/app.ts'];
const html = (dashboard) =>
    `<!doctype html><html lang="it"><head><meta name="viewport" content="width=device-width">${app.css.map((file) => `<link rel="stylesheet" href="/build/${file}">`).join('')}</head><body><script data-page="app" type="application/json">${JSON.stringify(dashboard)}</script><div id="app"></div><script type="module" src="/build/${app.file}"></script></body></html>`;
const browser = await chromium.launch({ executablePath: process.env.CHROMIUM_PATH });
try {
    for (const width of [375, 1440]) {
        for (const assisted of [true, false]) {
            const page = await browser.newPage({ viewport: { width, height: 800 } });
            page.setDefaultTimeout(5000);
            const errors = [];
            page.on('pageerror', (err) => errors.push(err.message));
            const state = {
                operator: false,
                assisted,
                welcomed: false,
                hidden: false,
                logoSkipped: false,
                taxesVerified: false,
            };
            const progress = {
                identity: assisted,
                logo: false,
                email: false,
                shipping: false,
                payment: false,
                product: false,
            };
            const dashboard = {
                component: 'Admin/Dashboard',
                url: '/admin',
                version: 'test',
                props: {
                    name: 'Forma',
                    admin: { name: 'Anna', owner: true },
                    adminPermissions: ['settings.read'],
                    managedShop: true,
                    errors: {},
                    firstSteps: state,
                    setupProgress: progress,
                },
            };
            let welcomes = 0;
            let progressReads = 0;
            await page.route('**/*', async (route) => {
                const req = route.request(),
                    url = new URL(req.url());
                if (url.origin !== 'https://shop.test') return route.abort();
                if (url.pathname.startsWith('/build/assets/')) return route.fulfill({ path: 'public' + url.pathname });
                if (url.pathname === '/admin/first-steps') {
                    if (req.method() === 'GET') {
                        progressReads++;
                        return route.fulfill({ json: { state, progress } });
                    }
                    const { action } = req.postDataJSON();
                    if (action === 'welcome') {
                        welcomes++;
                        state.welcomed = true;
                    }
                    if (action === 'verify-taxes') state.taxesVerified = true;
                    if (action === 'skip-logo') state.logoSkipped = true;
                    if (action === 'hide') state.hidden = true;
                    if (action === 'show') state.hidden = false;
                    return route.fulfill({ json: { changed: true } });
                }
                if (url.pathname === '/admin/catalog/central') {
                    if (req.method() === 'POST') {
                        const { action, id } = req.postDataJSON();
                        assert.equal(action, 'import');
                        assert.equal(id, 12);
                        progress.draft = { id: 37, name: 'Tazza di prova' };
                        return route.fulfill({ json: { created: true, missing_colors: [] } });
                    }
                    const catalog = {
                        ...dashboard,
                        component: 'Admin/Catalog/Central',
                        url: url.pathname + url.search,
                        props: {
                            ...dashboard.props,
                            items: progress.draft
                                ? []
                                : [
                                      {
                                          id: 12,
                                          name: 'Tazza di prova',
                                          model: 'TAZZA',
                                          brand: '',
                                          category: '',
                                          thumbnail: '',
                                          variants: 0,
                                          has_options: false,
                                          price_cents: 500,
                                          basis_points: 2200,
                                          local_id: 0,
                                      },
                                  ],
                            brands: [],
                            brand: 0,
                            perPage: 25,
                            pageSizes: [25],
                            search: url.searchParams.get('q') ?? '',
                            after: 0,
                            currency: 'EUR',
                            localCurrency: 'EUR',
                            centralMode: 'inclusive',
                            localMode: 'exclusive',
                            importStatus: 'pending',
                            more: false,
                        },
                    };
                    if (req.headers()['x-inertia-partial-data']) {
                        catalog.props = { items: catalog.props.items, more: false };
                    }
                    return route.fulfill({ headers: { 'X-Inertia': 'true' }, json: catalog });
                }
                if (url.pathname === '/admin/settings/email') {
                    const email = {
                        ...dashboard,
                        component: 'Admin/Settings/Email',
                        url: url.pathname + url.search,
                        props: {
                            ...dashboard.props,
                            view: 'log',
                            settings: { recipients: [] },
                            preview: { kind: 'receipt', locale: 'it' },
                            templates: [],
                            attempts: null,
                            selected: 1,
                            log: {
                                current_page: 1,
                                last_page: 1,
                                total: 1,
                                data: [
                                    {
                                        id: 1,
                                        kind: 'test',
                                        locale: 'it',
                                        recipient: 'test@example.test',
                                        state: progress.email
                                            ? 'accepted'
                                            : progress.emailPending
                                              ? 'queued'
                                              : 'failed',
                                    },
                                ],
                            },
                        },
                    };
                    if (req.isNavigationRequest())
                        return route.fulfill({ contentType: 'text/html', body: html(email) });
                    return route.fulfill({ headers: { 'X-Inertia': 'true' }, json: email });
                }
                if (url.pathname === '/admin/settings') {
                    const settings = {
                        ...dashboard,
                        component: 'Admin/Settings/Index',
                        url: url.pathname + url.search,
                        props: {
                            ...dashboard.props,
                            current: {
                                identity: { name: 'Forma', revision: 0, logo_media_id: null, favicon_media_id: null },
                                regional: { revision: 0, time_zone: 'UTC', date_format: 'dmy' },
                                taxes: { country: 'IT', currency: 'EUR' },
                            },
                            pending: { section: url.searchParams.get('section') },
                            countries: ['IT'],
                            allowGeneral: true,
                            allowTaxes: true,
                            canUseMedia: false,
                            publicOrigin: url.origin,
                            csrfToken: 'test',
                        },
                    };
                    if (req.isNavigationRequest())
                        return route.fulfill({ contentType: 'text/html', body: html(settings) });
                    return route.fulfill({ headers: { 'X-Inertia': 'true' }, json: settings });
                }
                if (url.pathname === '/admin/settings/shipping') {
                    const shipping = {
                        ...dashboard,
                        component: 'Admin/Checkout/MethodDirectory',
                        url: url.pathname + url.search,
                        props: {
                            ...dashboard.props,
                            family: 'shipping',
                            path: url.pathname,
                            methods: [],
                            currency: 'EUR',
                            notice: null,
                        },
                    };
                    if (req.isNavigationRequest())
                        return route.fulfill({ contentType: 'text/html', body: html(shipping) });
                    return route.fulfill({ headers: { 'X-Inertia': 'true' }, json: shipping });
                }
                if (url.pathname !== '/admin') return route.abort();
                dashboard.url = url.pathname + url.search;
                if (req.isNavigationRequest())
                    return route.fulfill({ contentType: 'text/html', body: html(dashboard) });
                return route.fulfill({ headers: { 'X-Inertia': 'true' }, json: dashboard });
            });
            const panel = page.getByRole('region', { name: 'Primi passi' });
            if (assisted) {
                state.operator = true;
                await page.goto('https://shop.test/admin');
                await panel.getByText('I progressi sono condivisi con il cliente.').waitFor();
                assert.equal(await panel.getByText('Nascondi suggerimenti').count(), 0);
                await panel.getByText('Salta', { exact: true }).click();
                await panel.getByText('Ripristina', { exact: true }).waitFor();
                assert.equal(welcomes, 0);
                state.operator = false;
            }
            await page.goto('https://shop.test/admin');
            const dialog = page.getByRole('dialog');
            await dialog
                .getByText(assisted ? 'Il tuo negozio è pronto!' : 'Benvenuto nel tuo nuovo negozio!')
                .waitFor();
            assert.equal(
                await dialog.getByRole('link').getAttribute('href'),
                assisted
                    ? '/admin/settings?section=taxes&guide=taxes'
                    : '/admin/settings?section=general&guide=identity',
            );
            assert.ok(await dialog.evaluate((el) => el.scrollWidth <= el.clientWidth));
            await dialog.getByText('Esplora il pannello').click();
            if (!assisted) await panel.getByText('Salta', { exact: true }).click();
            await panel.getByText('Ripristina', { exact: true }).waitFor();
            await panel.getByText('Ho verificato', { exact: true }).click();
            await panel.getByText('Da rivedere', { exact: true }).waitFor();
            assert.equal(await panel.getByRole('progressbar').getAttribute('aria-valuenow'), assisted ? '4' : '3');
            assert.ok(await panel.evaluate((el) => el.scrollWidth <= el.clientWidth));
            await panel.getByText('Nascondi suggerimenti').click();
            await panel.waitFor({ state: 'hidden' });
            await page.goto('https://shop.test/admin?first_steps=1');
            await panel.getByText('Mostra nella dashboard').click();
            await panel.getByText('Nascondi suggerimenti').waitFor();
            const guide = page.getByRole('complementary', { name: 'Guida alla configurazione' });
            await panel.getByRole('link', { name: 'Configura Spedizioni e ritiro' }).click();
            await guide.getByText(/Crea o modifica/).waitFor();
            assert.ok(await guide.evaluate((el) => el.scrollWidth <= el.clientWidth));
            progress.shipping = true;
            await page.goto('https://shop.test/admin/settings/shipping');
            await guide.getByText('Passaggio completato.').waitFor();
            assert.equal(
                await guide.getByText(/Prosegui/).getAttribute('href'),
                assisted
                    ? '/admin/settings/email?view=transport&guide=email'
                    : '/admin/settings?section=general&guide=identity',
            );
            await guide.getByText('Torna a Primi passi').click();
            await panel.waitFor();
            await page.goto('https://shop.test/admin/settings/shipping');
            await page.getByText('Metodi di consegna', { exact: true }).first().waitFor();
            assert.equal(await guide.count(), 0);
            state.taxesVerified = false;
            state.logoSkipped = false;
            await page.goto('https://shop.test/admin/settings?section=general&guide=identity');
            if (!assisted) {
                await guide.getByText(/In Generale inserisci/).waitFor();
                progress.identity = true;
                await page.goto('https://shop.test/admin/settings?section=general');
            }
            await guide.getByText('Prosegui · Logo del negozio').click();
            await guide.getByText('Salta', { exact: true }).click();
            await guide.getByText('Prosegui · Impostazioni fiscali').click();
            await guide.getByText('Ho verificato').click();
            await guide.getByText('Prosegui · Email del negozio').waitFor();
            assert.ok(state.taxesVerified && state.logoSkipped);
            await page.clock.install();
            progress.emailPending = true;
            await page.goto('https://shop.test/admin/settings/email?view=log&guide=email');
            await guide.getByText(/Controllo automatico/).waitFor();
            await page.getByText('In coda', { exact: true }).waitFor();
            if (assisted) {
                await page.clock.fastForward(121000);
                await guide.getByText(/Invio ancora in attesa/).waitFor();
                const reads = progressReads;
                await page.clock.fastForward(15000);
                assert.equal(progressReads, reads);
            }
            progress.emailPending = false;
            progress.email = true;
            if (assisted) await guide.getByText('Aggiorna stato').click();
            else await page.clock.fastForward(5100);
            await page.getByText('Accettata dal server', { exact: true }).waitFor();
            await guide.getByText('Prosegui · Metodi di pagamento').waitFor();
            progress.payment = true;
            await page.goto('https://shop.test/admin');
            const resume = panel.getByRole('link', { name: 'Continua la configurazione' });
            assert.equal(await resume.getAttribute('href'), '/admin/catalog/products/new?guide=product');
            dashboard.props.centralCatalogEnabled = true;
            const centralHref = '/admin/catalog/central?guide=product';
            await page.goto('https://shop.test/admin/settings/shipping?guide=shipping');
            assert.equal(
                await guide.getByText('Prosegui · Primo prodotto pubblicato').getAttribute('href'),
                centralHref,
            );
            await guide.getByText('Torna a Primi passi').click();
            assert.equal(await resume.getAttribute('href'), centralHref);
            await panel.getByRole('link', { name: /Scegli dal catalogo centrale/ }).click();
            assert.equal(
                await guide.getByText('Crea un prodotto da zero').getAttribute('href'),
                '/admin/catalog/products/new?guide=product',
            );
            await page.getByLabel('Cerca per nome o modello').fill('Tazza');
            await page.getByRole('button', { name: 'Applica', exact: true }).click();
            await page.waitForURL((url) => url.searchParams.get('q') === 'Tazza');
            assert.equal(new URL(page.url()).searchParams.get('guide'), 'product');
            await guide.getByText('Crea un prodotto da zero').waitFor();
            await page.getByRole('checkbox', { name: /Tazza di prova/ }).check();
            await page.getByRole('button', { name: /Importa in bozza/ }).click();
            await dialog.getByText('Torna al catalogo').click();
            const draftHref = '/admin/catalog/products/37?section=organization&guide=product';
            assert.equal(await guide.getByText('Apri la bozza').getAttribute('href'), draftHref);
            assert.ok(await guide.evaluate((el) => el.scrollWidth <= el.clientWidth));
            await guide.getByText('Torna a Primi passi').click();
            await panel.getByText(/Riprendi la bozza «Tazza di prova»/).waitFor();
            assert.equal(await resume.getAttribute('href'), draftHref);
            assert.equal(await panel.getByRole('link', { name: /Riprendi bozza/ }).getAttribute('href'), draftHref);
            dashboard.props.purchaseCheck = { status: 'unknown', stale: true, checked_at: null, issues: 0 };
            dashboard.props.adminPermissions.push('operations.read');
            progress.product = true;
            progress.draft = null;
            await page.goto('https://shop.test/admin');
            await page.getByText('Ciao, Anna').waitFor();
            assert.equal(await panel.count(), 0);
            const checkLink = { name: 'Verifica il funzionamento del negozio' };
            assert.equal(await page.getByRole('link', checkLink).getAttribute('href'), '/admin/diagnostics');
            await page.goto('https://shop.test/admin?first_steps=1');
            assert.equal(await panel.getByRole('link', checkLink).getAttribute('href'), '/admin/diagnostics');
            await panel.getByText('Hai completato tutti i passaggi.').waitFor();
            assert.equal(await panel.getByRole('progressbar').getAttribute('aria-valuenow'), '8');
            await panel.getByRole('link', { name: 'Chiudi' }).click();
            await panel.waitFor({ state: 'hidden' });
            state.operator = true;
            await page.goto('https://shop.test/admin');
            await panel.getByText('Hai completato tutti i passaggi.').waitFor();
            assert.equal(await panel.getByRole('link', { name: 'Chiudi' }).count(), 0);
            assert.equal(welcomes, 1);
            assert.deepEqual(errors, []);
            await page.close();
            console.log('Primi passi OK', width, assisted ? 'assistito' : 'autonomo');
        }
    }
} finally {
    await browser.close();
}
