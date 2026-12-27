import test from 'node:test';
import assert from 'node:assert/strict';
import {
    guidedParams,
    guidedFilters,
    quickParams,
    matchTargets,
    prepareReview,
    attachAnalysis,
    attachVision,
    needsAnalysis,
    approvedMatches,
    categoryIntent,
    printIntent,
    matchTotals,
    categorySelection,
    conversationScope,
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

test('Remo accepts local AI proposals only for unresolved items and waits for selection', () => {
    const review = prepareReview({
        token: 'abc',
        next: 0,
        leaves: [
            { id: 3, path: 'Sport / Corsa' },
            { id: 5, path: 'Viaggio' },
        ],
        rows: [
            { id: 11, name: 'A', model: 'SKU1', categories: [3], reason: 'nome' },
            { id: 12, name: 'B', model: 'SKU2', categories: null, reason: 'incerto' },
            { id: 13, name: 'C', model: 'SKU3', categories: null, reason: 'incerto' },
        ],
    });
    const prediction = { category: 5, photos: 2, evidence: 'Due foto', partial: false };
    assert.equal(attachAnalysis(review, 11, prediction), false);
    assert.equal(attachAnalysis(review, 12, { ...prediction, category: 71 }), false);
    assert.equal(attachAnalysis(review, 12, prediction), true);
    assert.equal(attachAnalysis(review, 13, { ...prediction, category: 0 }), true);
    assert.deepEqual(review.rows.map(needsAnalysis), [false, false, true]);
    assert.deepEqual(approvedMatches(review), [{ product: 11, override: 0 }]);
    review.rows[1].selected = true;
    assert.deepEqual(approvedMatches(review)[1], { product: 12, override: 5 });
    review.rows[1].override = 3;
    assert.deepEqual(approvedMatches(review)[1], { product: 12, override: 3 });
    assert.equal(attachAnalysis(review, 12, prediction), false);
});

test('Remo distinguishes requests for explanations from category assignment and keeps only excluded IDs', () => {
    for (const text of [
        'Perché non hai potuto assegnare le categorie?',
        'Come mai alcuni prodotti Russel sono rimasti senza categoria?',
        'Spiega il mancato abbinamento categorie',
    ])
        assert.equal(categoryIntent(text), false);
    const filters = productList + '?selection=3';
    assert.equal(conversationScope({ filters }), filters);
    assert.deepEqual(
        Object.fromEntries(new URL(conversationScope({ filters, remaining: '7,11' }), 'http://demo.test').searchParams),
        { selection: '7,11', missing_category: 'true' },
    );
    for (const bad of ['', '0', '7&brand_id=1', '3,7,', Array(501).fill(1).join(',')])
        assert.equal(categorySelection(bad), '');
});

test('Remo distinguishes printing commands and searches, including excluded products', () => {
    for (const q of [
        'Assegna il codice stampa corretto',
        'Abbina codici stampa',
        'Fammi l’abbinamento automatico dei codici di stampa ai prodotti',
        'Associa i codici stampa non assegnati',
        'Match print codes',
    ])
        assert.ok(printIntent(q), q);
    for (const q of [
        'Quali prodotti sono senza codice stampa?',
        'Trova i codici stampa',
        'Non assegnare il codice stampa',
        'Perché non hai potuto assegnare i codici stampa?',
        'Abbina categorie',
    ])
        assert.equal(printIntent(q), false, q);
    const previous = conversationScope({ filters: productList + '?selection=4', remaining: 'print:7,9' });
    assert.deepEqual(Object.fromEntries(new URL(previous, 'http://demo.test').searchParams), {
        selection: '7,9',
        print_code_id: '-1',
    });
    assert.equal(conversationScope({ filters: '', remaining: 'print:3&brand_id=4' }), undefined);
});

test('Remo print review keeps AI suggestions opt-in and blocks non-printable products', () => {
    const review = prepareReview(
        {
            token: 'abc',
            next: 0,
            codes: [{ id: 7, code: 'XP', name: 'Polo e Felpe' }],
            rows: [
                { id: 1, name: 'Polo', model: 'P', code_id: 7, reason: '' },
                { id: 2, name: 'Capo', model: 'C', reason: '' },
                { id: 3, name: 'Base', model: 'B', reason: '', blocked: true },
            ],
        },
        true,
    );
    assert.deepEqual(review.options, [{ id: 7, path: 'XP · Polo e Felpe' }]);
    const evidence = { photos: 1, evidence: 'Polo', partial: false };
    assert.equal(attachAnalysis(review, 2, { ...evidence, category: 7 }), false);
    assert.equal(attachAnalysis(review, 2, { ...evidence, code_id: 99 }), false);
    assert.equal(attachAnalysis(review, 3, { ...evidence, code_id: 7 }), false);
    assert.equal(attachAnalysis(review, 2, { ...evidence, code_id: 7 }), true);
    assert.deepEqual(approvedMatches(review), [{ product: 1, override: 0 }]);
    review.rows[1].selected = true;
    review.rows[2].selected = true;
    review.rows[2].override = 7;
    assert.deepEqual(matchTotals(review), [{ id: 7, path: 'XP · Polo e Felpe', count: 2 }]);
    assert.deepEqual(approvedMatches(review), [
        { product: 1, override: 0 },
        { product: 2, override: 7 },
    ]);
});

test('Guided search carries selection and filters without interpreting keywords as commands', () => {
    const query =
        'selection=7%2C18&missing_category=true&brand_id=12&status=published&type=variable&price_op=gte&price=1.50';
    const form = guidedFilters(query);
    assert.equal(form.category_id, '-1');
    form.q = '  Perché senza categoria?  ';
    form.category_id = '14';
    form.print_code_id = '-1';
    form.depleted = true;
    const result = new URLSearchParams(guidedParams(query, form));
    assert.equal(result.get('selection'), '7,18');
    assert.equal(result.get('q'), 'Perché senza categoria?');
    assert.equal(result.get('include_description'), 'true');
    assert.equal(result.get('category_id'), '14');
    assert.equal(result.has('missing_category'), false);
    assert.equal(result.get('price_op'), 'gte');
    assert.equal(result.get('depleted'), 'true');
    assert.equal(result.get('print_code_id'), '-1');
    const cleared = new URLSearchParams(guidedParams(query, guidedFilters('')));
    assert.deepEqual([...cleared], [['selection', '7,18']]);
    assert.equal(quickParams('id=31', 'depleted'), 'id=31&depleted=true');
    assert.equal(quickParams('brand_id=5', 'status'), 'brand_id=5&status=draft');
    assert.equal(quickParams('selection=13', 'print_code_id'), 'selection=13&print_code_id=-1');
});
test('Category filters and totals include both paths of a dual assignment until overridden', () => {
    const review = prepareReview({
        token: 'a',
        next: 0,
        leaves: [
            { id: 2, path: 'Lei' },
            { id: 4, path: 'Lui' },
        ],
        rows: [
            { id: 10, categories: [2, 4] },
            { id: 15, categories: [4] },
        ],
    });
    assert.deepEqual(matchTargets(review.rows[0]), [2, 4]);
    assert.deepEqual(
        matchTotals(review).map((v) => v.count),
        [1, 2],
    );
    review.rows[0].override = 4;
    review.rows[1].selected = false;
    assert.deepEqual(matchTargets(review.rows[0]), [4]);
    assert.deepEqual(matchTotals(review), [{ id: 4, path: 'Lui', count: 1 }]);
});

test('Remo preserves a manual review instruction until the operator chooses a target', () => {
    const review = prepareReview({
        token: 'preview',
        next: 0,
        leaves: [{ id: 4, path: 'Viaggi' }],
        rows: [{ id: 2, manual: true, instruction: 'Verifica a mano', categories: [] }],
    });
    const row = review.rows[0];
    assert.equal(needsAnalysis(row), true);
    assert.equal(attachAnalysis(review, 2, { category: 4 }), false);
    assert.deepEqual(approvedMatches(review), []);
    row.override = 4;
    row.selected = true;
    assert.deepEqual(approvedMatches(review), [{ product: 2, override: 4 }]);
});

test('visual checks require confirmation, preserve two categories and allow a manual correction', () => {
    const preview = prepareReview({
        token: 'a',
        leaves: [
            { id: 2, path: 'A' },
            { id: 4, path: 'B' },
        ],
        rows: [{ id: 1, visual: true }],
    });
    const row = preview.rows[0];
    assert.equal(attachAnalysis(preview, 1, { category: 4 }), false);
    assert.equal(attachVision(preview, 1, { ids: [2, 4] }), false);
    assert.equal(attachVision(preview, 1, { ids: [2, 9], resolution: 'bad' }), false);
    assert.equal(attachVision(preview, 1, { ids: [2, 4], resolution: 'verified' }), true);
    assert.deepEqual(approvedMatches(preview), []);
    assert.deepEqual(matchTargets(row), [2, 4]);
    row.selected = true;
    assert.deepEqual(approvedMatches(preview), [{ product: 1, override: 0, resolution: 'verified' }]);
    row.override = 4;
    assert.deepEqual(approvedMatches(preview), [{ product: 1, override: 4 }]);
    assert.deepEqual(matchTargets(row), [4]);
});
test('uncertain photo checks do not create print assignments', () => {
    const review = prepareReview(
        { token: 'a', codes: [{ id: 3, code: 'A1', name: 'Polo' }], rows: [{ id: 4, visual: true }] },
        true,
    );
    assert.equal(attachVision(review, 4, { ids: [] }), true);
    assert.equal(needsAnalysis(review.rows[0]), true);
    assert.deepEqual(approvedMatches(review), []);
});
