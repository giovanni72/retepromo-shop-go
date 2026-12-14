<script setup lang="ts">
import { Head, Link, useForm, usePage } from '@inertiajs/vue3';
import { computed } from 'vue';

import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import OrderDetails from '../../../components/orders/OrderDetails.vue';
import {
    englishOnlinePaymentStatus,
    englishOnlineRefundStatus,
    onlinePaymentStatus,
    onlineRefundStatus,
    type OnlinePayment,
    type OnlineRefund,
    type Order,
} from '../../../types/orders';
import { useStoreLanguage } from '../../../composables/storeLanguage';
import { useRegionalDate } from '../../../composables/regionalDate';
import { useOrderPaymentStatus } from '../../../composables/orderPaymentStatus';

const { path, text } = useStoreLanguage();
const regionalDate = useRegionalDate();
const page = usePage();

const props = defineProps<{
    order: Order;
    guest?: boolean;
    onlinePayment?: OnlinePayment | null;
    onlineRefund?: OnlineRefund | null;
    csrfToken: string;
}>();
const payment = useForm({ refresh: false, payment: '' });
const receiptPath = computed(() =>
    path((props.guest ? '/checkout/receipt/' : '/account/orders/') + props.order.reference),
);
const paymentPath = computed(() => receiptPath.value + '/payment');
const paymentError = computed(() => payment.errors.payment || page.props.errors?.payment);
const statusURL = computed(() => receiptPath.value + '/payment-status');
const canCheck = computed(() => {
    if (!props.onlinePayment || payment.processing) return false;
    const pending = props.order.payment_status === 'pending' && props.order.status === 'placed';
    return (
        (pending && ['open', 'processing'].includes(props.onlinePayment.state)) ||
        (pending && !!props.onlinePayment.cancel_requested_at && props.onlinePayment.state === 'creating') ||
        ['queued', 'pending'].includes(props.onlineRefund?.state ?? '')
    );
});
const statusCheck = useOrderPaymentStatus(statusURL, canCheck, () => ({
    revision: props.order.status_revision,
    attempt: props.onlinePayment?.state ?? '',
    refund: props.onlineRefund?.state ?? '',
    cancellation: !!props.onlinePayment?.cancel_requested_at,
}));

function proceed(event: SubmitEvent) {
    payment.refresh = (event.submitter as HTMLButtonElement | null)?.value === 'true';
    payment.post(paymentPath.value, { preserveScroll: true });
}
function printReceipt() {
    window.print();
}
</script>
<template>
    <Head :title="order.reference" />
    <article class="order-receipt grid gap-4">
        <div class="hidden print:block">
            <p class="font-semibold">{{ page.props.storeContact?.legalName || page.props.name }}</p>
        </div>
        <header class="grid gap-1">
            <h1 class="text-3xl font-semibold tracking-tight text-zinc-900">
                {{ order.reference }}
            </h1>
            <time :datetime="order.created_at" class="text-sm">{{ regionalDate(order.created_at) }}</time>
        </header>
        <p class="hidden text-sm print:block">{{ order.snapshot.name }} · {{ order.snapshot.email }}</p>
        <div class="flex flex-wrap items-center gap-3 print:hidden">
            <Link
                :href="path(guest ? '/products' : '/account/orders')"
                class="w-fit text-sm font-medium text-brand-800 hover:underline"
                >{{
                    guest
                        ? text('← Continua nel catalogo', '← Continue shopping')
                        : text('← I miei ordini', '← My orders')
                }}</Link
            >
            <Button type="button" variant="sabbia" @click="printReceipt">{{
                text('Stampa riepilogo', 'Print order summary')
            }}</Button>
        </div>
        <Card
            v-if="onlinePayment && !order.supplier_pending"
            :title="text('Pagamento online', 'Online payment')"
            class="online-payment-panel print:hidden"
        >
            <p v-if="onlineRefund?.state !== 'succeeded'" class="text-sm" role="status">
                {{ text(onlinePaymentStatus[onlinePayment.state], englishOnlinePaymentStatus[onlinePayment.state]) }}
            </p>
            <p v-if="onlineRefund" class="text-sm" role="status">
                {{ text(onlineRefundStatus[onlineRefund.state], englishOnlineRefundStatus[onlineRefund.state]) }}
            </p>
            <p v-if="statusCheck !== 'idle'" class="text-sm text-zinc-700" role="status">
                {{
                    statusCheck === 'checking'
                        ? text(
                              'Lo stato del pagamento si aggiorna automaticamente.',
                              'The payment status updates automatically.',
                          )
                        : statusCheck === 'time-limit'
                          ? text(
                                'Il controllo automatico è terminato. Ricarica la pagina per aggiornare lo stato.',
                                'Automatic checks have ended. Reload the page to see the latest status.',
                            )
                          : text(
                                'Il controllo automatico è indisponibile. Ricarica la pagina per aggiornare lo stato.',
                                'Automatic checks are unavailable. Reload the page to see the latest status.',
                            )
                }}
            </p>
            <p
                v-if="
                    onlinePayment.cancel_requested_at && order.payment_status === 'pending' && order.status === 'placed'
                "
                class="text-sm"
                role="status"
            >
                {{ text('Annullamento in verifica.', 'Cancellation is being verified.') }}
            </p>
            <form
                v-if="order.status === 'placed' && order.payment_status === 'pending'"
                class="flex flex-wrap gap-3"
                method="post"
                :action="paymentPath"
                @submit.prevent="proceed"
            >
                <input type="hidden" name="_token" :value="csrfToken" />
                <Button
                    v-if="
                        !onlinePayment.cancel_requested_at &&
                        (onlinePayment.state === 'creating' || onlinePayment.state === 'open')
                    "
                    type="submit"
                    name="refresh"
                    value="false"
                    :disabled="payment.processing"
                    >{{ text('Paga online', 'Pay online') }}</Button
                >
                <Button
                    v-if="onlinePayment.state !== 'review'"
                    type="submit"
                    name="refresh"
                    value="true"
                    variant="cielo"
                    :disabled="payment.processing"
                    >{{ text('Aggiorna pagamento', 'Refresh payment') }}</Button
                >
            </form>
            <p v-if="paymentError" class="text-sm text-red-700" role="alert">{{ paymentError }}</p>
        </Card>
        <p v-if="order.supplier_pending && order.status === 'placed'" class="rounded-lg bg-amber-50 p-4">
            {{
                text(
                    'Disponibilità in verifica. Attendi la conferma del negozio prima di pagare.',
                    'Awaiting availability. Please wait for store confirmation before paying.',
                )
            }}
        </p>
        <OrderDetails :order="order" show-payment-date />
    </article>
</template>
