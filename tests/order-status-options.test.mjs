import test from 'node:test';
import assert from 'node:assert/strict';
import { statusName, statusOptions } from '../resources/js/components/orders/statusOptions.ts';

const statuses = ['awaiting', 'preparing', 'custom', 'shipped', 'delivered', 'completed', 'cancelled', 'refunded'].map(
    (role, id) => ({ role, id, name_it: role, name_en: role, production: role === 'custom' }),
);
const order = {
    status: 'placed',
    display_status: statuses[0],
    payment_kind: 'cash_on_delivery',
    payment_status: 'pending',
    fulfillment_status: 'pending',
    gross_cents: '1500',
    mockup_state: 'none',
};
const rules = { mockup_shipping: true, mockup_production: true, bank_shipping: true };
function reasons(changes = {}, role = () => true, override = false) {
    const options = statusOptions({ ...order, ...changes }, statuses, rules, role, override);
    return Object.fromEntries(options.map(({ status, reason }) => [status.role, reason]));
}
test('An open COD order shows all eight states and explains disabled actions', () => {
    assert.deepEqual(reasons(), {
        awaiting: 'Stato attuale',
        preparing: '',
        custom: '',
        shipped: 'Prima avvia la lavorazione',
        delivered: 'Prima registra la spedizione',
        completed: 'Prima registra la consegna',
        cancelled: '',
        refunded: 'Nessun incasso',
    });
    assert.ok(reasons({}, () => false).preparing);
    assert.equal(reasons({ fulfillment_status: 'preparing' }).shipped, '');
});
test('Pickup keeps the fulfillment sequence with collection labels', () => {
    assert.equal(statusName(statuses[3], true), 'Pronto per il ritiro');
    assert.equal(statusName(statuses[4], true), 'Ritirato');
    assert.equal(statusName(statuses[3], false), 'shipped');
    assert.equal(reasons({ pickup_order: true }).delivered, 'Prima indica che è pronto per il ritiro');
    assert.equal(reasons({ pickup_order: true, fulfillment_status: 'shipped' }).delivered, '');
});
test('Production and shipment respect mockup checks and payment holds', () => {
    const waiting = { fulfillment_status: 'preparing', mockup_state: 'revision' };
    assert.equal(reasons(waiting).custom, 'Mockup da confermare');
    assert.equal(reasons(waiting).shipped, 'Mockup da confermare');
    assert.equal(reasons(waiting, () => true, true).shipped, '');
    assert.ok(reasons({ ...waiting, payment_kind: 'online_checkout' }, () => true, true).shipped);
    assert.ok(reasons({ fulfillment_status: 'preparing', payment_kind: 'bank_transfer' }).shipped);
    assert.ok(reasons({ fulfillment_status: 'preparing', payment_status: 'paid', refund_hold: true }).shipped);
    assert.equal(reasons({ payment_kind: 'online_checkout', payment_status: 'paid', can_refund: true }).refunded, '');
});
test('Closing requires delivery and settlement and prevents additional transitions', () => {
    const delivered = { fulfillment_status: 'delivered', display_status: statuses[4] };
    assert.equal(reasons(delivered).completed, 'Prima registra l’incasso');
    assert.equal(reasons({ ...delivered, payment_status: 'paid' }).completed, '');
    assert.equal(reasons({ ...delivered, gross_cents: '0' }).completed, '');
    assert.ok(Object.values(reasons({ ...delivered, display_status: statuses[5] })).every(Boolean));
});
