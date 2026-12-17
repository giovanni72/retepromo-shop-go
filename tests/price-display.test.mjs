import test from 'node:test';
import assert from 'node:assert/strict';
import { displayPrice } from '../resources/js/types/priceDisplay.ts';

test('Store prices distinguish net, gross and both in the customer language', () => {
    const price = (mode) => displayPrice(mode, false, '100 €', '122 €');
    assert.equal(price('exclusive'), '100 € + IVA');
    assert.equal(price('inclusive'), '122 € IVA inclusa');
    assert.equal(price('both'), '100 € + IVA (122 € IVA inclusa)');
    assert.equal(displayPrice('both', true, '£10', '£12'), '£10 + VAT (£12 incl. VAT)');
});
