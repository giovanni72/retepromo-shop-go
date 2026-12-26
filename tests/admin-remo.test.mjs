import test from 'node:test';
import assert from 'node:assert/strict';
import { panelPosition, productContext, productList, productParams } from '../resources/js/types/adminRemo.ts';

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
