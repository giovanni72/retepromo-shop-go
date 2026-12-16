import assert from 'node:assert/strict';
import test from 'node:test';
import { reactive } from 'vue';
import { variantRow, variantChanges } from '../resources/js/components/catalog/variantRows.ts';

const first = {
    id: 8,
    revision: 3,
    sku: 'A-S',
    value_ids: [4, 8],
    stock: 7,
    price: '12,30',
    image_key: 'media:5',
    active: true,
};
test('Product edits send only modified rows, including changes to nested options', () => {
    const rows = reactive([variantRow(first), variantRow({ ...first, id: 9, sku: 'A-M', value_ids: [4, 9] })]);
    assert.deepEqual(variantChanges(rows, true), []);
    rows[0].value_ids[1] = 12;
    const { image_key, ...rest } = first;
    assert.deepEqual(variantChanges(rows, true), [{ ...rest, value_ids: [4, 12], remove: false }]);
    rows[0].value_ids[1] = 8;
    rows[0].image_key = '';
    assert.equal(variantChanges(rows, true)[0].image_key, '');
    rows[0].image_key = image_key;
    assert.deepEqual(variantChanges(rows, true), []);
});
test('Stock validation covers off-page edits and skips quantities when stock management is disabled', () => {
    const rows = Array.from({ length: 25 }, (_, i) => variantRow({ ...first, id: i + 1 }));
    const row = rows[24];
    for (const stock of [null, 1.2, -1, 1000000, 1e30]) {
        row.stock = stock;
        assert.equal(variantChanges(rows, true)[0].stock, null);
        assert.deepEqual(variantChanges(rows, false), []);
    }
    row.price = '15,00';
    assert.equal('stock' in variantChanges(rows, false)[0], false);
    row.stock = 0;
    assert.equal(variantChanges(rows, true)[0].stock, 0);
    row.remove = true;
    assert.deepEqual(variantChanges(rows, true), [{ id: 25, revision: 3, remove: true }]);
});
