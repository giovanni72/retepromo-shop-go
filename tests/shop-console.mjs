import { execFileSync } from 'node:child_process';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';
import { readFile } from 'node:fs/promises';

const { chromium } = createRequire(import.meta.url)('playwright');
const manifest = JSON.parse(await readFile('public/build/manifest.json', 'utf8'));
const app = manifest['resources/js/app.ts'];
const html = (data) =>
    `<!doctype html><html lang="it"><head><meta name="viewport" content="width=device-width">${app.css.map((file) => `<link rel="stylesheet" href="/build/${file}">`).join('')}</head><body><script data-page="app" type="application/json">${JSON.stringify(data)}</script><div id="app"></div><script type="module" src="/build/${app.file}"></script></body></html>`;
const contract = { customer: '', code: '', contact: '', plan: 'Pro', starts: '2026-01-01', ends: '2027-01-31' };
const store = (i, domain, name, patch = {}) => ({
    nodeId: 'local',
    generation: 1,
    revision: 1,
    reference: String(i).repeat(32),
    domain,
    url: 'https://' + domain,
    name,
    email: 'titolare@' + domain,
    status: 'active',
    commercial: 'Attivo',
    storefront: '',
    smtpReady: true,
    healthAt: '2026-12-21T07:00:00Z',
    createdAt: '2026-01-10T10:00:00Z',
    modules: [],
    contract: { ...contract, version: 1, quotaMiB: 0, included: [], trial: false },
    database: { checkedAt: '2026-12-21T07:00:00Z', applied: 142, added: 0 },
    ...patch,
});
const stores = [
    store(1, 'demo.test', 'Demo'),
    store(2, 'luna.test', 'Moda Luna', {
        modules: ['stripe', 'central-catalog'],
        stripeConfigured: true,
        database: { checkedAt: '2026-12-21T07:00:00Z', applied: 141, added: 0, failure: 'Migrazione non riuscita' },
    }),
    store(3, 'bassi.test', 'Ferramenta Bassi', { status: 'assisted', commercial: 'In scadenza' }),
];
const remote = {
    ...store(4, 'sole.test', 'Ceramiche Sole'),
    node: 'vps2',
    overLimit: true,
    release: '0.4.0',
    space: { used: 5242880, limit: 10485760 },
    backup: '2026-12-21T02:00:00Z',
    seen: '2026-12-21T07:00:00Z',
    stale: false,
    moving: false,
};
const node = (id, name, shops, patch = {}) => ({
    id,
    name,
    online: true,
    status: 'active',
    alerts: [],
    backups: [],
    monthlyCents: 0,
    shops,
    maxShops: 0,
    budget: 72,
    release: '0.4.0',
    domains: [],
    freeMiB: 600,
    resources: { cpu: 1, totalRAM: 2048, availableRAM: 1024, diskMiB: 1024 },
    ...patch,
});
const data = {
    component: 'Admin/Shops',
    url: '/admin/shops',
    version: 'test',
    props: {
        name: 'RetePromo',
        admin: { name: 'Gestore', owner: true },
        shopNetwork: true,
        adminPermissions: [],
        errors: {},
        fleet: true,
        stores,
        nodes: [node('local', 'VPS centrale', 3), node('vps2', 'VPS due', 1, { domains: ['sole.test'] })],
        moves: [],
        creations: [],
        available: ['central-catalog'],
        stripeAvailable: true,
        paypalAvailable: false,
        labels: { stripe: 'Stripe', 'central-catalog': 'Catalogo centrale' },
        today: '2026-12-22',
        defaultPlan: 1,
        subscriptions: [1, 2].map((id) => ({
            id,
            published: 1,
            code: 'pro' + id,
            current: {
                terms: {
                    name: 'Pro ' + id,
                    support: 'Standard',
                    trialDays: 0,
                    rates: { monthly: { mode: 'fixed', cents: 9900 }, annual: { mode: 'fixed', cents: 99000 } },
                    modules: { stripe: { mode: 'included' } },
                    limits: {
                        products: { value: 20, warningPercent: 90, blocking: true },
                        mediaMiB: { value: 20480, warningPercent: 90, blocking: true },
                    },
                },
            },
        })),
        release: '0.4.0',
        target: 142,
        centralReady: true,
    },
};
const browser = await chromium.launch({ executablePath: process.env.CHROMIUM_PATH });
try {
    for (const width of [375, 1440]) {
        const page = await browser.newPage({ viewport: { width, height: 900 } });
        page.setDefaultTimeout(5000);
        const errors = [];
        page.on('pageerror', (err) => errors.push(err.message));
        const posts = [];
        const recipient = 'age1' + 'a'.repeat(58);
        const publicKey = 'ssh-ed25519 fixture';
        delete data.props.storageRecipient;
        const account = {};
        data.props.nodes[0].resources.account = account;
        let installed = null;
        let manual = {};
        const selectedID = 'b'.repeat(64);
        data.props.nodes[0].backups = [
            {
                domain: 'demo.test',
                kind: 'database',
                verified: '2026-12-21T02:00:00Z',
                started: '2026-12-21T01:58:00Z',
                snapshot: selectedID,
                bytes: 1024,
            },
        ];
        data.props.nodes[0].resources.box = { state: 'online', databaseTarget: true };
        await page.route('**/*', (route) => {
            const req = route.request();
            const url = new URL(req.url());
            if (url.origin !== 'https://shop.test') return route.abort();
            if (url.pathname.startsWith('/build/assets/')) return route.fulfill({ path: 'public' + url.pathname });
            if (req.method() !== 'GET') posts.push([url.pathname, req.postDataJSON()]);
            if (url.pathname === '/admin/shops/backups') {
                if (req.method() === 'POST') {
                    const input = req.postDataJSON();
                    assert.equal(input.archive, 'database:' + selectedID);
                    assert.equal(input.domain, 'demo.test');
                    manual = {
                        id: 'manual-test',
                        domain: input.domain,
                        restore: true,
                        archive: input.archive,
                        stage: 'Recupero database isolato',
                        state: 'running',
                        started: new Date().toISOString(),
                    };
                }
                if (req.method() === 'DELETE') {
                    assert.equal(req.postDataJSON().id, manual.id);
                    manual = { ...manual, stage: 'Interrotto', state: 'interrupted' };
                }
                return route.fulfill({ json: manual });
            }
            if (url.pathname === '/admin/shops/storage-authorizations') {
                const payload = req.postDataJSON();
                assert.equal(payload.publicKey, publicKey);
                assert.equal(payload.current_password, 'fixture');
                assert.equal(payload.node, payload.installer ? 'node' : 'local');
                assert.equal(payload.user, payload.installer ? 'u123-sub2' : 'u123-sub1');
                if (payload.password === 'bad') return route.fulfill({ json: { result: 'authorization' } });
                assert.equal(payload.password, 'lab-box');
                if (payload.installer) return route.fulfill({ json: { result: 'ok' } });
                account.pending.tested = new Date().toISOString();
                return route.fulfill({ json: { result: 'ok', status: account } });
            }
            if (url.pathname === '/admin/shops/storage-connections') {
                const payload = req.postDataJSON();
                if (payload.replace) {
                    assert.equal(payload.replace, account.active.id);
                    assert.equal(payload.current_password, 'fixture');
                    assert.equal(payload.recipient, recipient);
                    assert.equal(payload.user, 'u123-sub3');
                    account.active = {
                        ...account.active,
                        id: 'c'.repeat(24),
                        user: payload.user,
                        host: payload.user + '.your-storagebox.de',
                    };
                    return route.fulfill({ json: account });
                }
                assert.deepEqual(Object.keys(payload).sort(), [
                    'current_password',
                    'node',
                    'password',
                    'recipient',
                    'user',
                ]);
                assert.equal(payload.current_password, 'fixture');
                assert.equal(payload.password, 'auto-fixture');
                assert.match(payload.recipient, /^age1[a-z0-9]{58}$/);
                return route.fulfill({ json: { error: 'authorization' } });
            }
            if (url.pathname === '/admin/shops/storage-accounts') {
                const { action, node } = req.postDataJSON();
                assert.equal(node, 'local');
                if (action.operation === 'disconnect') {
                    assert.equal(action.id, account.active.id);
                    assert.equal(req.postDataJSON().password, 'fixture');
                    account.disconnected = account.active;
                    delete account.active;
                } else if (action.operation === 'prepare') {
                    assert.equal(action.account.host, 'u123-sub1.your-storagebox.de');
                    assert.equal(action.account.recipient, recipient);
                    account.pending = { ...action.account, id: 'a'.repeat(24), publicKey };
                } else {
                    assert.equal(action.id, account.pending.id);
                    if (action.operation === 'test') account.pending.tested = new Date().toISOString();
                    if (action.operation === 'activate') {
                        assert.ok(account.pending.tested);
                        account.active = { ...account.pending, snapshot: 'b'.repeat(64), folder: 'rp-local-example' };
                        delete account.pending;
                    }
                }
                return route.fulfill({ json: account });
            }
            if (url.pathname === '/admin/shops/installations') {
                if (req.method() === 'GET')
                    return route.fulfill({ json: { jobs: installed ? { node: installed } : {} } });
                const { request } = req.postDataJSON();
                if (request.action === 'identify')
                    return route.fulfill({ json: { fingerprint: 'SHA256:fixture', approval: 'grant1' } });
                if (request.action === 'inspect')
                    return route.fulfill({ json: { info: 'Ubuntu 24.04', approval: 'grant2' } });
                if (request.action === 'install')
                    installed = {
                        State: 'paused',
                        Done: 4,
                        Total: 8,
                        ID: 'node',
                        IP: request.ip,
                        Storage: request.storage,
                        StorageKey: publicKey,
                    };
                return route.fulfill({ json: { info: 'node' } });
            }
            if (url.pathname === '/admin/shops' && req.headers()['x-inertia'])
                return route.fulfill({
                    headers: { 'X-Inertia': 'true' },
                    json: { ...data, url: url.pathname + url.search },
                });
            if (url.pathname === '/admin/shops/resources')
                return route.fulfill({
                    json: {
                        version: 1,
                        measured: '2026-12-22T10:00:00Z',
                        products: 18,
                        admins: 1,
                        reserved: true,
                        mediaBytes: null,
                        recovery:
                            url.searchParams.get('domain') === 'luna.test' &&
                            posts.some(([u]) => u === '/admin/shops/contracts')
                                ? {
                                      id: 14,
                                      step: 'prepared',
                                      target: {
                                          plan: 'Pro',
                                          included: ['stripe'],
                                          subscription: { quote: { totalCents: 9900, limits: {} } },
                                      },
                                  }
                                : undefined,
                    },
                });
            if (url.pathname === '/admin/shops/offer') {
                const offer = req.postDataJSON();
                const selection = offer.selection;
                const total = selection.totalCents ?? (selection.period === 'annual' ? 99000 : 9900);
                return route.fulfill({
                    json: {
                        offer: { ...offer, ends: '2027-01-21' },
                        quote: {
                            included: ['stripe'],
                            limits: selection.limits,
                            extrasCents: 0,
                            calculatedCents: total,
                            totalCents: total,
                        },
                    },
                });
            }
            if (['/admin/shops', '/admin/shops/contracts'].includes(url.pathname) && req.method() === 'POST')
                return route.fulfill({
                    status: 422,
                    json: { errors: { domain: ['Test interrotto dopo la conferma'] } },
                });
            if (url.pathname === '/admin/shops')
                return route.fulfill({
                    contentType: 'text/html',
                    body: html({ ...data, url: url.pathname + url.search }),
                });
            if (url.pathname === '/admin/shops/directory') return route.fulfill({ json: [remote] });
            if (url.pathname === '/admin/shops/health') return route.fulfill({ json: stores[0] });
            if (url.pathname === '/admin/shops/storefront') return route.fulfill({ json: { storefront: 'suspended' } });
            if (url.pathname === '/admin/shops/remote')
                return route.fulfill({ json: { message: 'Servizi operativi' } });
            if (url.pathname === '/admin/shops/transfers') return route.fulfill({ json: {} });
            if (url.pathname === '/admin/shops/recommendation') return route.fulfill({ json: { proposal: null } });
            return route.fulfill({ json: [] });
        });
        const shot = async (name) => {
            if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/${name}-${width}.png` });
        };
        const fits = async () =>
            assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), 'overflow');
        await page.goto('https://shop.test/admin/shops');
        const tree = page.getByRole('navigation', { name: 'Negozi e infrastruttura' });
        const log = page.getByRole('log');
        await tree.getByRole('button', { name: /sole.test/ }).waitFor();
        await log.getByText('Nessuna operazione').waitFor();
        await shot('panoramica');
        await fits();

        await page.getByRole('button', { name: 'Nuovo negozio' }).click();
        const plans = page.getByLabel('Piano di abbonamento');
        assert.equal(await plans.inputValue(), '1');
        await page.getByLabel('Server di destinazione').selectOption('vps2');
        await page.getByText(/Totale · 99/).waitFor();
        assert.equal(await page.getByText(/Consenti importazioni Koala/).count(), 0);
        await page.getByRole('button', { name: 'Modifica Spazio privato (MiB)' }).click();
        await page.getByLabel('Spazio privato (MiB)', { exact: true }).fill('35840');
        await page.getByRole('combobox', { name: /Canone/ }).selectOption('total');
        await page.getByLabel('Totale concordato (€)').fill('199');
        await plans.selectOption('2');
        await page.getByRole('button', { name: 'Mantieni personalizzazioni compatibili' }).click();
        await page.getByText(/Totale · 199/).waitFor();
        await fits();
        await page.getByLabel('Nome del negozio').fill('Cliente personalizzato');
        await page.getByLabel('Dominio o sottodominio').fill('personalizzato.test');
        await page.getByLabel('Email del proprietario').fill('cliente@personalizzato.test');
        await page.getByLabel('La tua password di amministratore').fill('test');
        await page.getByRole('button', { name: 'Crea negozio', exact: true }).click();
        await page.getByRole('alert').filter({ hasText: 'Test interrotto dopo la conferma' }).first().waitFor();
        const payload = posts.find(([url]) => url === '/admin/shops')[1];
        assert.equal(payload.node, 'vps2');
        assert.equal(payload.offer.planId, 2);
        assert.equal(payload.offer.selection.features?.koalaImport, undefined);
        assert.equal(payload.offer.expected, 19900);
        assert.equal(payload.offer.selection.limits.mediaMiB.value, 35840);
        await page.goto('https://shop.test/admin/shops');
        await tree.getByRole('button', { name: /sole.test/ }).waitFor();
        const search = page.getByRole('searchbox', { name: 'Cerca negozi' });
        await search.fill('moda');
        assert.equal(await tree.getByRole('button', { name: /^Apri / }).count(), 1);
        await search.press('Enter');
        await page.getByRole('article', { name: 'Dettaglio di Moda Luna' }).waitFor();
        assert.match(page.url(), /negozio=luna\.test/);
        await shot('negozio');
        await fits();
        await page.getByRole('button', { name: 'Contratto e quota' }).click();
        await page.getByText(/Un posto riservato/).waitFor();
        await page.getByText('Consumo non disponibile').waitFor();
        await plans.selectOption('1');
        assert.equal(await page.getByText(/Importazione Koala/).count(), 0);
        await page.getByText(/assegnazione manuale/).waitFor();
        await page.getByRole('button', { name: 'Mantieni Catalogo centrale' }).click();
        assert.equal(await page.getByLabel(/Confermo la rimozione/).count(), 0);
        await page.getByText('Catalogo centrale', { exact: true }).filter({ visible: true }).last().click();
        await page.getByLabel(/Confermo la rimozione/).check();
        await page.getByLabel('Applica al rinnovo').check();
        await page.getByLabel('Cliente o ragione sociale').fill('Cliente esistente');
        await page.getByLabel('Email commerciale').fill('cliente@luna.test');
        await page.getByRole('button', { name: 'Modifica Prodotti', exact: true }).click();
        await page.getByLabel('Prodotti', { exact: true }).fill('10');
        await page.getByText('Oltre il nuovo limite di 8').waitFor();
        const confirmation = page.getByLabel(/Confermo la riduzione/);
        await confirmation.check();
        await page.getByLabel('Prodotti', { exact: true }).fill('9');
        await page.getByText('Oltre il nuovo limite di 9').waitFor();
        assert.equal(await confirmation.isChecked(), false);
        await confirmation.check();
        await page.getByLabel('Password centrale').fill('test');
        await page.getByText(/Totale · 99/).waitFor();
        await fits();
        await page.getByRole('button', { name: 'Programma cambio' }).click();
        await page.getByRole('alert').filter({ hasText: 'Test interrotto dopo la conferma' }).first().waitFor();
        const change = posts.find(([url]) => url === '/admin/shops/contracts')[1].change;
        assert.equal(change.confirmExcess, true);
        assert.equal(change.confirmRemoval, true);
        assert.equal(change.moduleRevision, 1);
        assert.equal(change.action, 'schedule');
        assert.equal(change.offer.selection.starts, '2027-02-01');
        await page.getByText(/Da riallineare · Pro/).waitFor();
        await page.getByLabel('Riprendi lo stesso intervento').check();
        await page.getByLabel('Password centrale').fill('test');
        await page.getByRole('button', { name: 'Riprendi cambio' }).click();
        await page.getByRole('alert').filter({ hasText: 'Test interrotto dopo la conferma' }).first().waitFor();
        const resumed = posts.filter(([url]) => url === '/admin/shops/contracts').at(-1)[1].change;
        assert.equal(resumed.action, 'retry');
        assert.equal(resumed.retryId, 14);
        await page.getByLabel('Password centrale').fill('test');
        await page.getByRole('button', { name: 'Abbandona intervento' }).click();
        await page.getByRole('alert').filter({ hasText: 'Test interrotto dopo la conferma' }).first().waitFor();
        const discarded = posts.filter(([url]) => url === '/admin/shops/contracts').at(-1)[1].change;
        assert.equal(discarded.action, 'discard');
        assert.equal(discarded.retryId, 14);
        await page.getByRole('button', { name: 'Contratto e quota' }).click();
        await page.getByRole('button', { name: 'Gestisci moduli' }).click();
        await page.getByText('Moduli di luna.test').waitFor();
        await shot('moduli');
        await search.fill('');
        await tree.getByLabel('Filtra per stato').selectOption('errors');
        assert.equal(await tree.getByRole('button', { name: /^Apri / }).count(), 1);
        await tree.getByLabel('Filtra per stato').selectOption('');

        await tree.getByRole('button', { name: /demo.test/ }).click();
        await page.getByRole('button', { name: 'Verifica servizi' }).click();
        await log.getByText('demo.test: servizi verificati').waitFor();
        await page.getByRole('button', { name: 'Cambia stato' }).click();
        await page.getByLabel(/Stato di demo.test/).selectOption('suspended');
        await page.getByLabel('Password centrale').fill('prova');
        await page.getByRole('button', { name: 'Sospendi' }).click();
        await log.getByText('demo.test: vetrina sospesa').waitFor();
        await page.getByRole('button', { name: 'Riavvia negozio' }).click();
        await page.getByText('Conferma il riavvio').waitFor();
        await shot('riavvio');
        await fits();
        await page.getByRole('button', { name: 'Annulla' }).click();
        await page.getByRole('button', { name: 'Crea backup' }).click();
        assert.equal(await page.getByRole('combobox', { name: /^Negozio/ }).inputValue(), stores[0].reference);

        await tree.getByLabel('Filtra per stato').selectOption('excess');
        assert.equal(await tree.getByRole('button', { name: /^Apri / }).count(), 1);
        await tree.getByRole('button', { name: /sole.test/ }).click();
        const usageRequest = page.waitForRequest((req) => req.url().includes('/admin/shops/resources?'));
        await page.getByRole('button', { name: 'Contratto e quota' }).click();
        const query = new URL((await usageRequest).url()).searchParams;
        assert.equal(query.get('node'), 'vps2');
        assert.equal(query.get('generation'), '1');
        await page.getByText(/Un posto riservato/).waitFor();
        await plans.selectOption('1');
        await page.getByText(/Totale · 99/).waitFor();
        await page.getByRole('button', { name: 'Chiudi contratto' }).click();
        await tree.getByLabel('Filtra per stato').selectOption('');
        await page.getByRole('button', { name: 'Verifica servizi' }).click();
        await page.getByLabel('Password del proprietario').fill('prova');
        await shot('remoto');
        await page.locator('form button[type=submit]:visible').click();
        await log.getByText('sole.test: Servizi operativi').waitFor();
        assert.equal(posts.at(-1)[1].Command.Action, 'check');
        await page.getByRole('button', { name: 'Trasferisci' }).click();
        await page.getByText('Trasferisci sole.test').waitFor();
        assert.match(page.url(), /nodo=vps2/);
        await page.getByLabel('Destinazione').selectOption('local');
        await page.getByLabel('Password del proprietario').fill('prova');
        await shot('trasferimento');
        await fits();
        await page.getByRole('button', { name: 'Conferma trasferimento' }).click();
        await log.getByText('sole.test: trasferimento avviato').waitFor();
        const move = posts.find(([path]) => path === '/admin/shops/transfers')[1];
        assert.equal(move.password, 'prova');
        assert.equal(move.cancel, false);
        assert.deepEqual([move.source, move.target, move.domain], ['vps2', 'local', 'sole.test']);

        data.props.moves = ['copy', 'route'].map((step) => ({
            id: 'test-' + step,
            step,
            paused: true,
            source: 'vps2',
            target: 'local',
            domain: 'sole.test',
            elapsedMs: 2000,
        }));
        await page.goto('https://shop.test/admin/shops?tab=infrastruttura');
        const cancel = page.getByRole('button', { name: 'Annulla trasferimento', exact: true });
        await cancel.click();
        await page.getByLabel('Password del proprietario').fill('prova');
        await fits();
        await page.getByRole('button', { name: 'Conferma annullamento' }).click();
        await log.getByText('sole.test: trasferimento in annullamento').waitFor();
        const abort = posts.filter(([url]) => url === '/admin/shops/transfers').at(-1)[1];
        assert.equal(abort.id, 'test-copy');
        assert.equal(abort.password, 'prova');
        assert.equal(abort.cancel, true);
        data.props.moves = [
            { ...data.props.moves[0], step: 'done', paused: false, cancelled: true, cleanupPending: true },
        ];
        await page.goto('https://shop.test/admin/shops?tab=infrastruttura');
        await page.getByText(/Pulizia della destinazione in attesa/).waitFor();
        assert.equal(await cancel.count(), 0);
        await fits();
        data.props.moves = [];
        await page.goto('https://shop.test/admin/shops?tab=infrastruttura');
        await page.getByRole('button', { name: 'Verifica assegnazione' }).click();
        await page.getByLabel('Dominio del negozio').fill('sole.test');
        await page.getByLabel('Password del proprietario').fill('prova');
        await fits();
        await page.getByRole('button', { name: 'Verifica e correggi' }).click();
        await log.getByText(/Assegnazione verificata per sole.test/).waitFor();
        assert.equal(posts.find(([url]) => url === '/admin/shops/placement-checks')[1].domain, 'sole.test');

        await page.goto('https://shop.test/admin/shops?tab=attivita');
        await log.getByText('demo.test: vetrina sospesa').waitFor();
        assert.doesNotMatch(await page.evaluate(() => sessionStorage.getItem('shop-console')), /prova/);
        stores[2].contract.pending = {
            id: 'due',
            next: { plan: 'Start', starts: '2026-12-22', subscription: { quote: { totalCents: 2900, limits: {} } } },
        };
        await page.goto('https://shop.test/admin/shops');
        await tree.getByRole('button', { name: /bassi.test/ }).click();
        await page.getByRole('button', { name: 'Contratto e quota' }).click();
        await page.getByLabel('Password centrale').fill('test');
        await page.getByRole('button', { name: 'Annulla cambio in attesa' }).click();
        await page.getByRole('alert').filter({ hasText: 'Test interrotto dopo la conferma' }).first().waitFor();
        assert.equal(posts.filter(([url]) => url === '/admin/shops/contracts').at(-1)[1].change.action, 'cancel');
        delete stores[2].contract.pending;
        await page.goto('https://shop.test/admin/shops?negozio=demo.test&sezione=elimina');
        const domain = page.getByLabel('Digita demo.test per confermare');
        await domain.waitFor();
        assert.equal(await domain.getAttribute('type'), 'text');
        assert.ok((await domain.boundingBox()).width <= 384);
        const remove = page.getByRole('button', { name: 'Crea backup ed elimina' });
        await domain.fill('demo.test');
        assert.ok(await remove.isDisabled());
        await page.getByLabel('Password del proprietario centrale').fill('test');
        assert.ok(await remove.isEnabled());
        await domain.fill('demo.testx');
        assert.ok(await remove.isDisabled());
        await domain.press('Enter');
        assert.ok(!posts.some(([url]) => url === '/admin/shops/deletions'));
        await page.goto('https://shop.test/admin/shops?tab=backup');
        const button = (name) => page.getByRole('button', { name, exact: true });
        await button('Backup e ripristino').click();
        await page.getByText('Ripristino', { exact: true }).click();
        await page.getByLabel('Punto di recupero del nodo centrale').selectOption('database:' + selectedID);
        await page.getByLabel('Password amministratore centrale').filter({ visible: true }).fill('test-owner');
        await button('Ripristino isolato').click();
        await page.getByText('Recupero database isolato').waitFor();
        await fits();
        await page.reload();
        await button('Backup e ripristino').click();
        await button('Interrompi').click();
        await page.getByText('Interrotto', { exact: true }).waitFor();
        await button('Prepara nuovo tentativo').click();
        assert.equal(
            await page.getByLabel('Password amministratore centrale').filter({ visible: true }).inputValue(),
            '',
        );
        await button('Storage Box').click();
        await button('Configura').first().click();
        await page.getByLabel('Subaccount SFTP Hetzner').fill('u123-sub1');
        await page.getByLabel('Password del subaccount Hetzner').fill('auto-fixture');
        const downloaded = page.waitForEvent('download', { timeout: 6000 });
        await button('Scarica kit di recupero').click();
        const path = await (await downloaded).path();
        const kit = page.locator('input[type=file]:visible');
        await kit.setInputFiles({ name: 'invalid.agekey', mimeType: 'text/plain', buffer: Buffer.from('bad') });
        await page.getByText(/Controlla il kit di recupero/).waitFor();
        assert.ok(await button('Collega Storage Box').isDisabled());
        await kit.setInputFiles(path);
        await page.getByText('Kit di recupero verificato').waitFor();
        await page.getByLabel('Password del proprietario', { exact: true }).filter({ visible: true }).fill('fixture');
        await fits();
        await button('Collega Storage Box').click();
        await page.getByText(/Controlla password del subaccount/).waitFor();
        const sent = posts.find(([url]) => url.endsWith('storage-connections'))[1];
        assert.ok((await readFile(path, 'utf8')).includes(sent.recipient));
        if (process.env.CHECK_AGE === '1') {
            const encrypted = execFileSync('age', ['-r', sent.recipient], { input: 'recovery-test' });
            assert.equal(execFileSync('age', ['-d', '-i', path], { input: encrypted }).toString(), 'recovery-test');
        }
        assert.ok(!JSON.stringify(posts).includes('AGE-SECRET-KEY'));
        assert.equal(await page.getByLabel('Password del subaccount Hetzner').inputValue(), '');
        await page.getByLabel('Impostazioni avanzate').check();
        await page.getByLabel('Subaccount SFTP Hetzner').fill('u123-sub1');
        assert.equal(await page.getByLabel('Hostname SFTP · porta 23').inputValue(), 'u123-sub1.your-storagebox.de');
        const recoveryKey = page.getByLabel('Chiave pubblica age per il recupero');
        assert.equal(
            await recoveryKey.evaluate((field) => field.form.querySelectorAll('input[type=password]').length),
            0,
        );
        const confirm = () =>
            page.getByLabel('Password del proprietario', { exact: true }).filter({ visible: true }).fill('fixture');
        await confirm();
        await recoveryKey.fill('owner@example.test');
        await button('Salva e genera chiave').click();
        assert.ok(await recoveryKey.evaluate((field) => field.matches(':invalid') && field === document.activeElement));
        assert.ok(!posts.some(([url]) => url === '/admin/shops/storage-accounts'));
        await recoveryKey.fill(recipient);
        await fits();
        await shot('storage');
        await button('Salva e genera chiave').click();
        await page.getByText(publicKey).waitFor();
        await confirm();
        assert.ok(await button('Attiva backup').isDisabled());
        const authorize = async (pw) => {
            const secret = page.getByLabel('Password del subaccount Hetzner');
            const form = page.locator('form').filter({ has: secret });
            await secret.fill(pw);
            await form.getByLabel('Password del proprietario', { exact: true }).fill('fixture');
            await button('Aggiungi e verifica chiave').click();
        };
        await button('Autorizza SSH su Hetzner').click();
        await authorize('bad');
        await page.getByText(/Controlla password del subaccount/).waitFor();
        assert.equal(await page.getByLabel('Password del subaccount Hetzner').inputValue(), '');
        await authorize('lab-box');
        await page.getByText(/Ultimo test riuscito/).waitFor();
        await confirm();
        await button('Test SFTP').click();
        await page.getByText(/Ultimo test riuscito/).waitFor();
        await confirm();
        await button('Attiva backup').click();
        await page.getByText(/Prima copia verificata ·/).waitFor();
        await button('Cambia subaccount').click();
        await page.getByLabel('Subaccount SFTP Hetzner').fill('u123-sub3');
        await page.getByLabel('Password del subaccount Hetzner').fill('auto-fixture');
        await confirm();
        await button('Cambia subaccount').click();
        await page.getByText('Profilo attivo · u123-sub3').waitFor();
        await button('Scollega subaccount').click();
        assert.ok(await button('Conferma scollegamento').isDisabled());
        await confirm();
        await button('Conferma scollegamento').click();
        await button('Collega Storage Box').waitFor();
        assert.equal(account.disconnected.user, 'u123-sub3');
        assert.equal(await button('Scarica kit di recupero').count(), 0);
        data.props.storageRecipient = recipient;
        await fits();
        for (const tab of ['Strategia globale', 'Backup e ripristino', 'Monitoraggio']) await button(tab).click();
        await page.goto('https://shop.test/admin/shops?tab=infrastruttura');
        await button('Configura nuova VPS').click();
        await page.getByLabel('Indirizzo IP').fill('192.0.2.10');
        await confirm();
        await button('Leggi impronta SSH').click();
        await page.getByLabel(/Ho verificato l’impronta/).check();
        await page.getByLabel('Password SSH o chiave privata').fill('test');
        await button('Verifica VPS').click();
        await page.getByLabel('Configura lo Storage Box per questa VPS').check();
        await page.getByLabel('Subaccount SFTP Hetzner').fill('u123-sub2');
        await page.getByLabel('Password del subaccount Hetzner').fill('fixture-box');
        await button('Avvia installazione').click();
        await page.getByText(publicKey).waitFor();
        assert.equal(installed.Storage.host, 'u123-sub2.your-storagebox.de');
        assert.equal(installed.Storage.recipient, recipient);
        const installation = posts.filter(([url]) => url.endsWith('installations')).map(([, p]) => p);
        assert.deepEqual(
            installation.map((p) => p.approval),
            ['', 'grant1', 'grant2'],
        );
        assert.deepEqual(
            installation.map((p) => p.password),
            ['fixture', '', ''],
        );
        assert.equal(installation[2].current_password, 'fixture-box');
        await button('Autorizza SSH su Hetzner').click();
        await authorize('lab-box');
        await page.getByText(/Chiave verificata. Riprendi/).waitFor();
        assert.ok(
            !posts.some(
                ([url, data]) =>
                    url !== '/admin/shops/storage-authorizations' && JSON.stringify(data).includes('lab-box'),
            ),
        );
        await fits();
        assert.deepEqual(errors, []);
        await page.close();
        console.log('Shop console OK', width);
    }
} finally {
    await browser.close();
}
