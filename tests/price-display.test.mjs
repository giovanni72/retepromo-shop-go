import test from 'node:test';
import assert from 'node:assert/strict';
import { displayPrice } from '../resources/js/types/priceDisplay.ts';

test('Store prices keep the tax label separate from each amount in both languages', () => {
    const price = (mode) => displayPrice(mode, false, '100 €', '122 €');
    const net = { amount: '100 €', tax: '+ IVA' };
    const gross = { amount: '122 €', tax: 'IVA inclusa' };
    assert.deepEqual(price('exclusive'), [net]);
    assert.deepEqual(price('inclusive'), [gross]);
    assert.deepEqual(price('both'), [net, gross]);
    assert.deepEqual(displayPrice('both', true, '£10', '£12'), [
        { amount: '£10', tax: '+ VAT' },
        { amount: '£12', tax: 'incl. VAT' },
    ]);
});
