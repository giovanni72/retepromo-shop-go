import assert from 'node:assert/strict';
import test from 'node:test';
import { nextTick, reactive, ref } from 'vue';
import { useOrderPaymentAction } from '../resources/js/composables/orderPaymentAction.ts';

test('An online payment confirmation applies only to the selected action and order revision', async () => {
    const order = reactive({ id: 8, status_revision: 0, commercial_revision: 0 });
    const action = ref('cancel');
    const form = useOrderPaymentAction(() => order, action, 'Motivo precedente');
    for (const change of [
        () => (action.value = 'refund'),
        () => order.status_revision++,
        () => order.commercial_revision++,
        () => order.id++,
    ]) {
        form.reason = 'Richiesta cliente';
        form.confirm = true;
        form.setError('reason', 'Errore precedente');
        await nextTick();
        assert.equal(form.confirm, true);
        change();
        await nextTick();
        assert.equal(form.confirm, false);
        assert.equal(form.reason, '');
        assert.equal(form.status_revision, order.status_revision);
        assert.deepEqual(form.errors, {});
    }
});
