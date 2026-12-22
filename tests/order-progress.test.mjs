import test from 'node:test';
import assert from 'node:assert/strict';
import { progress } from '../resources/js/components/orders/customerStatus.ts';

test('Progress follows fulfilment and production independently of payment', () => {
    const order = {
        snapshot: { shipping: { kind: 'pickup' }, lines: [{}] },
        display_status: {},
        fulfillment_status: 'pending',
    };
    assert.deepEqual(
        progress(order).map((s) => s.label[0]),
        ['Ricevuto', 'In lavorazione', 'Ritiro in sede', 'Ritirato'],
    );
    order.snapshot.lines[0].prints = [{}];
    order.display_status.production = true;
    assert.deepEqual(
        progress(order).map((s) => s.reached),
        [true, true, true, false, false],
    );
    order.snapshot.shipping.kind = 'courier';
    order.display_status = { role: 'completed' };
    assert.equal(progress(order).length, 4);
    assert.equal(progress(order, true).length, 5);
    assert.ok(progress(order).every((s) => s.reached));
    assert.equal(progress(order).at(-1).label[0], 'Consegnato');
    assert.deepEqual(progress({ ...order, status: 'cancelled' }), []);
    assert.deepEqual(progress({ ...order, payment_status: 'refunded' }), []);
});
