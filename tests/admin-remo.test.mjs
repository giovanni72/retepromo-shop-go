import test from 'node:test';
import assert from 'node:assert/strict';
import {
    guidedParams,
    guidedFilters,
    quickParams,
    analysisLimits,
    nextPassProducts,
    nextPassQuery,
    confirmedPass,
    analysisProducts,
    reviewFilters,
    visibleMatches,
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

test('Remo restricts the current page to the exact visible IDs independently of checked rows and list filters', () => {
    const url = productList + '?brand_id=5&sort=name&direction=asc&page=14&per_page=100';
    const rows = [{ id: 33 }, { id: 17 }, { id: 91 }];
    assert.equal(productContext(url, []).scope, 'page');
    assert.equal(productContext(url, [17]).scope, 'selected');
    const page = productParams('currentPage', url, [17], productList + '?selection=5', rows);
    assert.deepEqual(Object.fromEntries(new URLSearchParams(page)), { selection: '33,17,91' });
    assert.equal(new URLSearchParams(quickParams(page, 'print_code_id')).get('selection'), '33,17,91');
    assert.equal(productParams('selected', url, [17], undefined, rows), 'selection=17');
    assert.equal(productParams('page', url, [], undefined, rows), 'brand_id=5&sort=name&direction=asc&per_page=100');
});

test('Remo limits each AI run after filtering and resumes after completed rows, even without a match', () => {
    assert.deepEqual(analysisLimits, [10, 25, 50, 100, 200, 500]);
    for (const printing of [false, true]) {
        const rows = Array.from({ length: 18 }, (_, i) => ({ id: i + 1, name: 'Test', model: 'SKU', reason: '' }));
        const review = prepareReview({ token: 'abc', next: 0, rows }, printing);
        review.rows[1].blocked = true;
        review.rows[2].manual = true;
        review.rows[3].override = 7;
        review.rows[4].targets = [7];
        const visible = review.rows.slice(1);
        assert.deepEqual(
            analysisProducts(visible, review.filters.analysisLimit),
            rows.slice(5).map((row) => row.id),
        );
        const first = analysisProducts(visible, 10);
        assert.deepEqual(first, [6, 7, 8, 9, 10, 11, 12, 13, 14, 15]);
        for (const id of first) {
            assert.ok(attachAnalysis(review, id, { category: 0, code_id: 0, evidence: '', photos: 0, partial: false }));
        }
        assert.deepEqual(analysisProducts(visible, 10), [16, 17, 18]);
        assert.deepEqual(analysisProducts(review.rows, 500), [1, 16, 17, 18]);
    }
});

test('Remo keeps preview filters on resume and recalculation, retaining only the limit for the next batch', () => {
    const data = {
        token: 'first',
        next: 41,
        rows: [
            { id: 2, name: 'Felpa', model: 'AB', reason: '', categories: [8] },
            { id: 3, name: 'Polo', model: 'CD', reason: '' },
            { id: 4, name: 'Felpa', model: 'EF', reason: '' },
        ],
    };
    const filters = reviewFilters();
    const review = prepareReview(data, false, filters);
    review.filters.term = ' FELPA ';
    review.filters.status = 'review';
    review.filters.analysisLimit = 10;
    const pending = (r) => analysisProducts(visibleMatches(r), r.filters.analysisLimit);
    assert.deepEqual(pending(review), [4]);
    const refreshed = prepareReview({ ...data, token: 'second' }, false, filters);
    assert.deepEqual(pending(refreshed), [4]);
    assert.equal(refreshed.filters.analysisLimit, 10);
    refreshed.filters.status = 'selected';
    refreshed.filters.target = 8;
    assert.deepEqual(
        visibleMatches(refreshed).map((r) => r.id),
        [2],
    );
    assert.deepEqual(pending(refreshed), []);
    const next = prepareReview(data, false, reviewFilters(filters.analysisLimit));
    assert.deepEqual(pending(next), [3, 4]);
    assert.equal(next.filters.analysisLimit, 10);
    assert.equal(prepareReview(data).filters.analysisLimit, 0);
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

for (const printing of [false, true]) {
    test(
        'Remo progressive passes only retry unresolved products within the confirmed scope · ' +
            (printing ? 'print' : 'category'),
        () => {
            const sample = {
                next: 0,
                token: 't1',
                codes: [{ id: 8, code: 'A1', name: 'Polo' }],
                leaves: [{ id: 8, path: 'Polo' }],
                rows: Array.from({ length: 100 }, (_, i) => ({ id: i + 1, name: 'Polo ' + i, model: 'P', reason: '' })),
            };
            const proposed = printing ? { code_id: 8 } : { categories: [8] };
            Object.assign(sample.rows[0], proposed);
            Object.assign(sample.rows[1], proposed, { example: true });
            sample.rows[2].manual = true;
            sample.rows[3].blocked = true;
            const review = prepareReview(sample, printing, reviewFilters(10));
            assert.equal(review.session.enabled, false);
            assert.equal(review.session.maximum, 3);
            assert.equal(review.session.preferExamples, true);
            assert.deepEqual(nextPassProducts(review), []);
            review.session.enabled = true;
            assert.deepEqual(nextPassProducts(review), [5, 6, 7, 8, 9, 10, 11, 12, 13, 14]);
            for (const id of nextPassProducts(review)) {
                const choice = id < 8 ? 8 : 0;
                assert.equal(
                    attachAnalysis(review, id, {
                        [printing ? 'code_id' : 'category']: choice,
                        photos: 0,
                        evidence: '',
                        partial: false,
                    }),
                    true,
                );
            }
            review.rows[4].selected = true;
            review.rows[5].override = 8;
            review.rows[5].selected = true;
            review.filters.status = 'selected';
            const selected = approvedMatches(review);
            assert.deepEqual(
                selected.map((x) => x.product),
                [1, 2, 5, 6],
            );
            const summary = confirmedPass(review, selected);
            assert.deepEqual(summary, { rules: 1, examples: 1, ai: 1, manual: 1 });
            assert.deepEqual(nextPassProducts(review), [8, 9, 10, 11, 12, 13, 14]);
            for (const invalid of [undefined, '', 'print:', '7,9&brand_id=3', printing ? '8,9' : 'print:8,9'])
                assert.equal(nextPassQuery(review, invalid), '');
            const prefix = printing ? 'print:' : '';
            assert.equal(nextPassQuery(review, prefix + '3,4,7,8,10,20,500'), categorySelection('8,10', printing));
            review.session.passes.push(summary);
            const second = prepareReview(
                { ...sample, token: 't2', rows: sample.rows.slice(7, 14) },
                printing,
                reviewFilters(10),
                review.session,
            );
            assert.deepEqual(approvedMatches(second), []);
            assert.deepEqual(nextPassProducts(second), [8, 9, 10, 11, 12, 13, 14]);
            second.session.passes.push(summary);
            assert.deepEqual(nextPassProducts(second), []);
            assert.equal(prepareReview(sample, printing).session.passes.length, 0);
        },
    );
}
