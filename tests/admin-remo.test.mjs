import test from 'node:test';
import assert from 'node:assert/strict';
import {
    prepareReview,
    approvedMatches,
    categoryIntent,
    panelPosition,
    productContext,
    productList,
    productParams,
} from '../resources/js/types/adminRemo.ts';

test('Remo keeps the original query when Inertia changes page or clears selection', () => {
    const url = productList + '?status=draft&page=4&q=penna+blu';
    const selection = [17, 21];
    assert.equal(productContext(url, []).scope, 'page');
    assert.equal(productParams('page', url, []), 'status=draft&q=penna+blu');
    const active = productParams(productContext(url, selection).scope, url, selection);
    selection.splice(0, 2, 58);
    assert.equal(active, 'selection=17%2C21');
    assert.equal(productContext('/admin/orders', selection).scope, 'all');
    assert.equal(productContext('/admin/orders?work=shipment', selection).orders, true);
    assert.equal(productContext('/admin/orders/1', selection).orders, false);
    assert.equal(productParams('all', url, selection), '');
    assert.equal(productParams('previous', url, selection, productList + '?missing_image=true'), 'missing_image=true');
});

test('Remo targets the current product, never the creation form or a stale list selection', () => {
    const url = productList + '/44/edit?tab=variants';
    assert.equal(productContext(url, [73]).scope, 'product');
    assert.equal(productParams('product', url, [73]), 'id=44');
    assert.equal(productContext(productList + '/new', []).scope, 'all');
});

test('Remo centres on the available workspace and keeps dragged windows inside after resize', () => {
    const area = { width: 900, height: 776 };
    assert.deepEqual(panelPosition(area, { width: 568, height: 66 }), { left: 450, bottom: 22 });
    assert.deepEqual(panelPosition(area, { width: 720, height: 473 }, { x: -1, y: 2 }), { left: 368, bottom: 295 });
    assert.deepEqual(panelPosition({ width: 320, height: 400 }, { width: 304, height: 384 }, { x: 1, y: -1 }), {
        left: 160,
        bottom: 8,
    });
});

test('Remo distinguishes matching requests from catalogue searches', () => {
    for (const q of [
        'Fammi l’abbinamento di tutti i prodotti non assegnati alle categorie corrette',
        'assegna le categorie',
        'Abbina categorie',
        'Categorizza la selezione',
        'associa i prodotti alle categorie',
    ])
        assert.ok(categoryIntent(q), q);
    for (const q of [
        'Trova articoli senza categoria',
        'Elenca i prodotti associati alla categoria Borse',
        'prodotti non abbinati alle categorie',
        'Assegna il codice stampa',
    ])
        assert.equal(categoryIntent(q), false, q);
});

test('Remo requires a deliberate choice for unresolved rows and respects exclusions', () => {
    const review = prepareReview({
        token: 'abc',
        leaves: [{ id: 2, path: 'Polo' }],
        next: 0,
        rows: [
            { id: 3, name: 'Polo', model: 'P', categories: [2], reason: '' },
            { id: 7, name: 'Incerto', model: 'U', categories: null, reason: '' },
        ],
    });
    assert.deepEqual(approvedMatches(review), [{ product: 3, override: 0 }]);
    review.rows[0].selected = false;
    review.rows[1].selected = true;
    assert.deepEqual(approvedMatches(review), []);
    review.rows[1].override = 2;
    assert.deepEqual(approvedMatches(review), [{ product: 7, override: 2 }]);
});
