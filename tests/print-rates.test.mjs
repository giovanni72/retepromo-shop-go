import test from 'node:test';
import assert from 'node:assert/strict';
import { adjustRates, pasteRates, copySetup } from '../modules/product-configurator/ui/printRates.ts';
const rows = [
    { tier_id: 5, unit: '0,15', setup: '20' },
    { tier_id: 7, unit: '', setup: '' },
];
test('Excel accepts decimal commas and CRLF, preserving omitted columns and rejecting invalid blocks', () => {
    assert.deepEqual(pasteRates(rows, '0,25\t3\r\n0.10\t0\r\n'), [
        { tier_id: 5, unit: '0.25', setup: '3.00' },
        { tier_id: 7, unit: '0.10', setup: '0.00' },
    ]);
    assert.equal(pasteRates(rows, '1')[0].setup, '20');
    for (const text of ['3\n2\n1', '3\t2\n1', '1,234', '1\t2\t3', '1\n-1', '1\n0'])
        assert.throws(() => pasteRates(rows, text));
    assert.equal(rows[0].unit, '0,15');
});
test('Percentages round half cents up, preserve setup and skip missing prices', () => {
    assert.equal(adjustRates(rows, '10')[0].unit, '0.17');
    assert.equal(adjustRates(rows, '-10')[0].unit, '0.14');
    assert.equal(adjustRates(rows, '-10')[0].setup, '20');
    assert.equal(adjustRates(rows, '2,5')[1].unit, '');
    assert.throws(() => adjustRates(rows, '-100'));
    assert.throws(() => adjustRates(rows, '-99'));
    assert.throws(() => adjustRates([{ ...rows[0], unit: '999999.99' }], '1'));
    assert.deepEqual(
        copySetup(rows, '2,50').map((r) => r.setup),
        ['2.50', ''],
    );
});
