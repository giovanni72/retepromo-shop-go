import assert from 'node:assert/strict';
import test from 'node:test';
import { headerSearchMode } from '../resources/js/components/catalog/headerSearch.ts';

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
