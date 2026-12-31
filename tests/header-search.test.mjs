import assert from 'node:assert/strict';
import test from 'node:test';
import { headerSearchMode, recentQueries, searchHighlights } from '../resources/js/components/catalog/headerSearch.ts';

test('Single words use the current suggestion result or check the catalogue on immediate submit', () => {
    assert.equal(headerSearchMode('biro'), 'probe');
    assert.equal(headerSearchMode('biro', { term: 'biro', found: false }), 'interpret');
    assert.equal(headerSearchMode('biro', { term: 'biro', found: true }), 'direct');
    assert.equal(headerSearchMode('biro', { term: 'bir', found: false }), 'probe');
    for (const term of ['penna', 'shopper', 'k-way', 'caffè', 'T-shirt']) {
        assert.equal(headerSearchMode(term, { term, found: true }), 'direct');
        assert.equal(headerSearchMode(term, { term, found: false }), 'interpret');
    }
});

test('Codes stay literal, phrases check exact references even when suggestions match', () => {
    for (const term of ['', 'CMC-JEZT180', '123', 'XX/YY', '50%', 'SKU_10', 'AB.34']) {
        assert.equal(headerSearchMode(term, { term, found: false }), 'direct');
    }
    for (const term of ['penna a sfera', 'cerco una biro', 'SKU 42', 'magliette rosse Russell']) {
        assert.equal(headerSearchMode(term, { term, found: true }), 'probe');
    }
});

test('Search history keeps only five normalized, distinct and non-contact queries', () => {
    assert.deepEqual(
        recentQueries(
            [
                'Felpe',
                4,
                'borracce blu',
                'felpe',
                'test@example.org',
                '123 456 789',
                'polo',
                'shopper',
                'penne',
                'tazze',
            ],
            ' Borracce    Blu ',
        ),
        ['Borracce Blu', 'Felpe', 'polo', 'shopper', 'penne'],
    );
    assert.deepEqual(recentQueries({}), []);
});
test('Highlights preserve punctuation and treat the query as plain text', () => {
    assert.deepEqual(searchHighlights('Polo & tazza [blu]', '[blu] (polo)+'), ['', 'Polo', ' & tazza [', 'blu', ']']);
    assert.deepEqual(searchHighlights('Tè verde', 'TÈ'), ['', 'Tè', ' verde']);
});
