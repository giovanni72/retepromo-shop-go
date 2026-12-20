import test from 'node:test';
import assert from 'node:assert/strict';
import {
    backupOutcome,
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
    assert.deepEqual(readShopsUrl('/admin/shops'), { tab: 'panoramica', shop: '', section: 'generale' });
    assert.deepEqual(readShopsUrl('/admin/shops?tab=backup'), { tab: 'backup', shop: '', section: 'generale' });
    assert.deepEqual(readShopsUrl('/admin/shops?tab=sconosciuta'), {
        tab: 'panoramica',
        shop: '',
        section: 'generale',
    });
    assert.deepEqual(readShopsUrl('/admin/shops?negozio=uno.test&sezione=database'), {
        tab: 'negozi',
        shop: 'uno.test',
        section: 'database',
    });
    assert.equal(shopsUrl('/admin/shops', { tab: 'panoramica', shop: '', section: 'generale' }), '/admin/shops');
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
