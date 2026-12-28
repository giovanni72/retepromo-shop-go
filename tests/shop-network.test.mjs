import test from 'node:test';
import assert from 'node:assert/strict';
import {
    backupOutcome,
    filterEntries,
    groupByNode,
    latestBackup,
    overdueFullBackups,
    nodeIssues,
    readShopsUrl,
    shopEntries,
    shopsUrl,
    storeIssues,
} from '../resources/js/composables/shopNetwork.ts';

const store = (patch = {}) => ({
    nodeId: 'local',
    reference: 'a1',
    domain: 'uno.test',
    name: 'Uno',
    email: 'uno@example.test',
    status: 'active',
    storefront: '',
    commercial: 'Attivo',
    smtpReady: true,
    healthAt: '2026-12-20T10:00:00Z',
    modules: [],
    contract: { plan: 'Base', ends: '2027-01-01' },
    database: { applied: 1, added: 0 },
    ...patch,
});
const row = (patch = {}) => ({
    domain: 'due.test',
    node: 'rp-node2',
    name: 'Due',
    email: 'due@example.test',
    reference: 'b2',
    status: 'active',
    storefront: '',
    commercial: '',
    modules: null,
    contract: { plan: '', ends: '' },
    space: null,
    stale: false,
    moving: false,
    ...patch,
});

test('La scheda e il negozio scelti si leggono e si scrivono nell’indirizzo', () => {
    assert.deepEqual(readShopsUrl('/admin/shops'), { tab: 'panoramica', shop: '', section: 'generale', node: '' });
    assert.deepEqual(readShopsUrl('/admin/shops?tab=backup'), {
        tab: 'backup',
        shop: '',
        section: 'generale',
        node: '',
    });
    assert.deepEqual(readShopsUrl('/admin/shops?tab=sconosciuta'), {
        tab: 'panoramica',
        shop: '',
        section: 'generale',
        node: '',
    });
    assert.deepEqual(readShopsUrl('/admin/shops?negozio=uno.test&sezione=database'), {
        tab: 'negozi',
        shop: 'uno.test',
        section: 'database',
        node: '',
    });
    assert.deepEqual(readShopsUrl('/admin/shops?nodo=rp-node2'), {
        tab: 'infrastruttura',
        shop: '',
        section: 'generale',
        node: 'rp-node2',
    });
    assert.equal(
        shopsUrl('/admin/shops', { tab: 'infrastruttura', shop: '', section: 'generale', node: 'rp-node2' }),
        '/admin/shops?nodo=rp-node2',
    );
    assert.equal(
        shopsUrl('/admin/shops', { tab: 'panoramica', shop: '', section: 'generale', node: '' }),
        '/admin/shops',
    );
    assert.equal(
        shopsUrl('/admin/shops', { tab: 'infrastruttura', shop: 'uno.test', section: 'database' }),
        '/admin/shops?tab=infrastruttura',
    );
    assert.equal(
        shopsUrl('/admin/shops', { tab: 'negozi', shop: 'uno.test', section: 'database' }),
        '/admin/shops?negozio=uno.test&sezione=database',
    );
});

test('I problemi del negozio distinguono errori, avvisi e attività da completare', () => {
    assert.deepEqual(storeIssues(store()), []);
    const issues = storeIssues(
        store({ status: 'assisted', smtpReady: false, commercial: 'In scadenza', database: { failure: 'x' } }),
    );
    assert.deepEqual(
        issues.map((issue) => issue.tone + ':' + issue.text),
        [
            'error:Aggiornamento database non riuscito',
            'warning:Contratto in scadenza',
            'warning:Invio email da configurare',
            'info:Da consegnare al cliente',
        ],
    );
    assert.deepEqual(storeIssues(store({ removal: 'none', database: { failure: 'x' } })), [
        { tone: 'warning', text: 'Eliminazione da completare' },
    ]);
});

test('L’elenco unico unisce inventario di rete e negozi locali senza duplicati', () => {
    const local = store();
    const entries = shopEntries(
        [local, store({ reference: 'c3', domain: 'nuovo.test', name: 'Nuovo' })],
        [row({ node: 'local', domain: 'uno.test', reference: 'a1' }), row({ stale: true, commercial: 'Scaduto' })],
    );
    assert.deepEqual(
        entries.map((entry) => [entry.domain, entry.node, entry.tone, !!entry.local, !!entry.remote]),
        [
            ['nuovo.test', 'local', 'ok', true, false],
            ['uno.test', 'local', 'ok', true, true],
            ['due.test', 'rp-node2', 'error', false, true],
        ],
    );
    assert.equal(entries[2].status, 'Da verificare');
});

test('Nodi e backup segnalano solo i problemi reali', () => {
    assert.equal(backupOutcome({ kind: 'full', finished: 'a', verified: 'a' }), 'ok');
    assert.equal(backupOutcome({ kind: 'full', finished: null, verified: null }), 'running');
    assert.equal(backupOutcome({ kind: 'database', finished: 'a', verified: 'b' }), 'error');
    assert.equal(backupOutcome({ kind: 'repository', finished: 'a', verified: 'a' }), 'error');
    const node = { id: 'n', name: 'Nodo', online: true, status: 'active', alerts: [], backups: [] };
    assert.deepEqual(nodeIssues(node), []);
    assert.deepEqual(nodeIssues({ ...node, online: false, alerts: ['disco'] }), [
        { tone: 'error', text: 'Nodo irraggiungibile' },
    ]);
    assert.deepEqual(
        nodeIssues({ ...node, alerts: ['disco'], backups: [{ kind: 'full', finished: 'a', verified: null }] }).map(
            (issue) => issue.tone,
        ),
        ['warning', 'error'],
    );
});

test('Ricerca e filtri dell’albero considerano anche moduli e problemi', () => {
    const entries = shopEntries(
        [store({ modules: ['stripe'] }), store({ domain: 'tre.test', name: 'Tre', smtpReady: false })],
        [row({ commercial: 'Scaduto' })],
    );
    const domains = (filter, search = '') =>
        filterEntries(entries, filter, search, { stripe: 'Carte' }).map((entry) => entry.domain);
    assert.deepEqual(domains(''), ['uno.test', 'tre.test', 'due.test']);
    assert.deepEqual(domains('attention'), ['tre.test', 'due.test']);
    assert.deepEqual(domains('errors'), ['due.test']);
    assert.deepEqual(domains('due'), ['due.test']);
    assert.deepEqual(domains('status:Attivo'), ['due.test']);
    assert.deepEqual(domains('', ' CARTE '), ['uno.test']);
    assert.deepEqual(domains('', 'invio email'), ['tre.test']);
});

test('L’albero raggruppa i negozi per nodo e conserva quelli di nodi sconosciuti', () => {
    const entries = shopEntries([store()], [row(), row({ domain: 'perso.test', node: 'rimosso' })]);
    const nodes = [
        { id: 'local', name: 'Centrale' },
        { id: 'rp-node2', name: 'Secondo' },
        { id: 'vuoto', name: 'Vuoto' },
    ];
    assert.deepEqual(
        groupByNode(entries, nodes).map((group) => [group.name, group.known, group.entries.map((e) => e.domain)]),
        [
            ['Centrale', true, ['uno.test']],
            ['Secondo', true, ['due.test']],
            ['Vuoto', true, []],
            ['rimosso', false, ['perso.test']],
        ],
    );
});

test('L’ultimo backup considera solo le copie verificate del negozio', () => {
    const copy = (domain, finished, verified = finished) => ({ domain, kind: 'full', finished, verified });
    const backups = [
        copy('uno.test', '2026-12-19T02:00:00Z'),
        copy('uno.test', '2026-12-20T02:00:00Z'),
        copy('uno.test', '2026-12-21T02:00:00Z', null),
        copy('due.test', '2026-12-22T02:00:00Z'),
    ];
    assert.equal(latestBackup(backups, 'uno.test'), '2026-12-20T02:00:00Z');
    assert.equal(latestBackup(backups, 'tre.test'), '');
});

test('Segnala completi mancanti o oltre 26 ore anche con database recente', () => {
    const now = Date.parse('2026-12-22T12:00:00Z');
    const domains = ['a.test', 'b.test', 'c.test'];
    assert.deepEqual(overdueFullBackups(domains, [], now), domains);
    assert.deepEqual(
        overdueFullBackups(
            domains,
            [
                { domain: 'a.test', kind: 'full', verified: '2026-12-21T10:00:00Z' },
                { domain: 'b.test', kind: 'full', verified: '2026-12-21T09:59:59Z' },
                { domain: 'c.test', kind: 'database', verified: '2026-12-22T11:00:00Z' },
            ],
            now,
        ),
        ['b.test', 'c.test'],
    );
});
