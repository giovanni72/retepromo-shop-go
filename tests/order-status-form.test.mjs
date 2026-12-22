import assert from 'node:assert/strict';
import test from 'node:test';
import { router } from '@inertiajs/vue3';
import { useOrderStatusForm } from '../resources/js/composables/orderStatusForm.ts';
import { adminPaymentLabel } from '../resources/js/types/orders.ts';

for (const quick of [true, false]) {
    test('Reset after successful production and shipping in ' + (quick ? 'list' : 'detail'), async (t) => {
        let sent;
        for (const method of ['put', 'post'])
            t.mock.method(router, method, (_url, _data, options) => {
                sent = options;
            });
        const form = useOrderStatusForm(quick);
        const initial = form.data();
        for (const method of ['put', 'post']) {
            Object.assign(form, {
                status_id: '4',
                comment: 'Nota riservata',
                notify: true,
                include_comment: true,
                tracking: 'TEST',
                tracking_url: 'https://example.test',
                tracking_carrier: 'Demo',
                confirm: true,
                override: true,
            });
            form.submit(method, '/admin/orders/3');
            await sent.onSuccess({});
            sent.onFinish({});
            form.reset();
            assert.equal(form.comment, '');
            assert.equal(form.confirm, false);
            assert.equal(form.quick, quick);
            assert.deepEqual(form.data(), initial);
        }
    });
}
test('Cancelled unpaid orders are not due and actual payments remain visible', () => {
    const o = { status: 'cancelled', payment_status: 'pending', gross_cents: '2285' };
    for (const kind of [undefined, 'cash_on_delivery', 'bank_transfer', 'online_checkout']) {
        assert.equal(adminPaymentLabel(o, kind), 'Nessun importo dovuto');
        assert.equal(adminPaymentLabel({ ...o, payment_status: 'paid' }, kind), 'Pagato');
        assert.equal(adminPaymentLabel({ ...o, payment_status: 'refunded' }, kind), 'Rimborsato');
    }
    o.status = 'placed';
    assert.equal(adminPaymentLabel(o), 'Da pagare');
    assert.equal(adminPaymentLabel(o, 'cash_on_delivery'), 'Contrassegno da incassare');
    assert.equal(adminPaymentLabel({ ...o, gross_cents: '0' }, 'cash_on_delivery'), 'Nessun importo dovuto');
});
