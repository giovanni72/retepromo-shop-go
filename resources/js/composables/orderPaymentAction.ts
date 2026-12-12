import { useForm } from '@inertiajs/vue3';
import { watch, type Ref } from 'vue';
import type { Order } from '../types/orders';

type PaymentOrder = Pick<Order, 'id' | 'status_revision' | 'commercial_revision'>;

export function useOrderPaymentAction(order: () => PaymentOrder, action: Readonly<Ref<string>>, reason = '') {
    const form = useForm({ reason, confirm: false, status_revision: order().status_revision });

    watch([action, () => order().id, () => order().status_revision, () => order().commercial_revision], () => {
        form.defaults({ reason: '', confirm: false, status_revision: order().status_revision }).reset().clearErrors();
    });

    return form;
}
