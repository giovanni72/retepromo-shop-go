<script setup lang="ts">
import CustomerProof, { type Proof, type CustomerEvent } from '../../../components/orders/CustomerProof.vue';
import OrderDocuments, { type OrderDocument } from '../../../components/orders/OrderDocuments.vue';
import { Head, Link, useForm, usePage } from '@inertiajs/vue3';
import { computed, onMounted } from 'vue';

import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import Badge from '../../../components/Badge.vue';
import Icon from '../../../components/Icon.vue';
import BankCoordinates from '../../../components/orders/BankCoordinates.vue';
import OrderItems from '../../../components/orders/OrderItems.vue';
import OrderParties from '../../../components/orders/OrderParties.vue';
import { payments, proofs, type CustomerStatus } from '../../../components/orders/customerStatus';
import OrderProgress from '../../../components/orders/OrderProgress.vue';
import OrderTotals from '../../../components/orders/OrderTotals.vue';
import StatusLabel from '../../../components/orders/StatusLabel.vue';
import {
    englishOnlinePaymentStatus,
    englishOrderStatus,
    orderStatus,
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
const label = ([it, en]: readonly [string, string]) => text(it, en);
const regionalDate = useRegionalDate();
const page = usePage();

const props = defineProps<{
    order: Order & CustomerStatus;
    documents: OrderDocument[];
    guest?: boolean;
    proof?: Proof | null;
    history: CustomerEvent[];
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

const method = computed(() => props.order.snapshot.payment);
const unpaid = computed(
    () =>
        props.order.status === 'placed' && props.order.payment_status === 'pending' && props.order.gross_cents !== '0',
);
const payable = computed(
    () =>
        unpaid.value &&
        !!props.onlinePayment &&
        !props.onlinePayment.cancel_requested_at &&
        ['creating', 'open'].includes(props.onlinePayment.state),
);
const pickup = computed(() => props.order.snapshot.shipping.kind === 'pickup');
const summary = computed(() => {
    const o = props.order;
    if (o.payment_status === 'refunded') return text('Il pagamento è stato rimborsato.', 'Your payment was refunded.');
    if (o.status === 'cancelled') return text('Questo ordine è stato annullato.', 'This order was cancelled.');
    if (o.display_status?.role === 'completed')
        return text('Ordine completato. Grazie per il tuo acquisto!', 'Order complete. Thank you for your purchase!');
    if (pickup.value && o.fulfillment_status === 'shipped')
        return text('Contatta il negozio per il ritiro.', 'Contact the store for collection.');
    if (o.customer_proof === 'expired')
        return text('Contatta il negozio per ricevere una nuova bozza.', 'Contact the store for a new proof.');
    return '';
});
const orderLabel = computed(() => {
    const o = props.order;
    if (pickup.value && o.display_status?.role === 'shipped') return text('Ritiro in sede', 'Collection');
    if (pickup.value && o.display_status?.role === 'delivered') return text('Ritirato', 'Collected');
    return text(
        o.display_status?.name_it || orderStatus[o.status],
        o.display_status?.name_en || englishOrderStatus[o.status],
    );
});
const timeline = computed(() =>
    [...props.history, ...(props.proof?.events ?? [])].sort((a, b) => Date.parse(b.at) - Date.parse(a.at)),
);
const pieces = computed(() => props.order.snapshot.lines.reduce((sum, line) => sum + line.quantity, 0));

onMounted(() => {
    if (props.onlinePayment?.provider_id !== 'payment-paypal' || !unpaid.value) return;
    const params = new URLSearchParams(window.location.search);
    if (!params.has('token') || !params.has('PayerID')) return;
    payment.refresh = true;
    payment.post(paymentPath.value, { preserveScroll: true, replace: true });
});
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
    <article class="order-receipt grid gap-6">
        <p class="hidden font-semibold print:block">{{ page.props.storeContact?.legalName || page.props.name }}</p>
        <header class="flex flex-wrap items-end justify-between gap-4">
            <div class="grid min-w-0 gap-1.5">
                <Link
                    :href="path(guest ? '/products' : '/account/orders')"
                    class="mb-1 flex w-fit items-center gap-1.5 text-sm font-medium text-zinc-600 hover:text-zinc-900 print:hidden"
                >
                    <Icon name="arrow-left" size="sm" />
                    {{
                        guest ? text('Continua nel catalogo', 'Continue shopping') : text('I miei ordini', 'My orders')
                    }}
                </Link>
                <div class="flex flex-wrap items-center gap-x-3 gap-y-2">
                    <h1 class="text-3xl font-semibold tracking-tight wrap-anywhere text-zinc-900">
                        {{ order.reference }}
                    </h1>
                </div>
                <p v-if="summary">{{ summary }}</p>
                <p class="text-sm text-zinc-600">
                    {{ text('Ordine del', 'Ordered on') }}
                    <time :datetime="order.created_at">{{ regionalDate(order.created_at) }}</time>
                </p>
            </div>
            <a
                class="font-medium text-mare-800 underline print:hidden"
                :href="receiptPath + '/pdf?version=' + order.commercial_revision"
                download
                >{{ text('Scarica ordine PDF', 'Download order PDF') }}</a
            >
            <Button class="print:hidden" variant="secondary" icon="document" @click="printReceipt">{{
                text('Stampa riepilogo', 'Print order summary')
            }}</Button>
        </header>
        <div class="grid gap-3" :class="order.customer_proof ? 'sm:grid-cols-3' : 'sm:grid-cols-2'">
            <div class="grid justify-items-start gap-2 rounded-xl border border-zinc-200 bg-white p-4">
                <span class="text-sm text-zinc-600">{{ text('Stato ordine', 'Order status') }}</span
                ><StatusLabel :name="orderLabel" :color="order.display_status?.color" />
            </div>
            <div class="grid gap-2 rounded-xl border border-zinc-200 bg-white p-4">
                <span class="text-sm text-zinc-600">{{ text('Pagamento', 'Payment') }}</span
                ><strong>{{ label(payments[order.customer_payment]) }}</strong>
            </div>
            <div v-if="order.customer_proof" class="grid gap-2 rounded-xl border border-zinc-200 bg-white p-4">
                <span class="text-sm text-zinc-600">{{ text('Bozza grafica', 'Artwork proof') }}</span
                ><strong>{{ label(proofs[order.customer_proof]) }}</strong>
            </div>
        </div>
        <div
            v-if="order.status === 'placed' && order.payment_status !== 'refunded'"
            class="flex flex-wrap gap-3 empty:hidden print:hidden"
        >
            <a
                v-if="proof && order.customer_proof === 'awaiting_confirmation'"
                href="#proof"
                class="rounded-lg bg-amber-100 px-4 py-3 font-semibold text-amber-950"
                >{{ text('Visualizza e approva la bozza', 'Review and approve proof') }}</a
            >
            <a
                v-if="payable || (unpaid && method.bank) || (unpaid && onlinePayment?.state === 'expired')"
                href="#payment"
                class="rounded-lg bg-brand-700 px-4 py-3 font-semibold text-white"
                >{{
                    method.bank
                        ? text('Visualizza coordinate bancarie', 'View bank details')
                        : text('Completa il pagamento', 'Complete payment')
                }}</a
            >
            <a
                v-if="order.fulfillment_status === 'shipped' && pickup"
                href="#delivery"
                class="font-semibold text-brand-800 underline"
                >{{ text('Indicazioni per il ritiro', 'Collection details') }}</a
            >
            <a
                v-else-if="order.fulfillment_status === 'shipped' && order.tracking_url"
                :href="order.tracking_url"
                rel="noreferrer"
                class="font-semibold text-brand-800 underline"
                >{{ text('Traccia spedizione', 'Track shipment') }}</a
            >
        </div>
        <OrderDocuments
            :files="documents"
            :english="text('it', 'en') === 'en'"
            :revision="order.commercial_revision"
            :endpoint="receiptPath + '/documents'"
        />
        <OrderProgress
            :produced="history.some((e) => e.production)"
            v-if="order.status !== 'cancelled'"
            :order="order"
            class="print:hidden"
        />
        <div class="receipt-columns grid items-start gap-6 lg:grid-cols-[minmax(0,1fr)_20rem]">
            <div class="grid min-w-0 gap-6">
                <Card
                    :title="text('Articoli', 'Items')"
                    :description="pieces + ' ' + (pieces === 1 ? text('pezzo', 'piece') : text('pezzi', 'pieces'))"
                    icon="cart"
                    class="print:shadow-none"
                >
                    <OrderItems :snapshot="order.snapshot" :amounts="false" />
                </Card>
                <CustomerProof
                    v-if="proof && (proof.files?.length || proof.notes || proof.answered_at)"
                    :key="[order.id, order.commercial_revision, proof.version].join('-')"
                    :state="order.customer_proof"
                    :proof="proof"
                    :endpoint="receiptPath + '/proof'"
                    :revision="order.commercial_revision"
                />
                <OrderParties id="delivery" :snapshot="order.snapshot" class="scroll-mt-36 print:break-inside-avoid">
                    <template v-if="order.tracking_carrier || order.tracking_code || order.tracking_url" #delivery>
                        <div class="grid gap-2 border-t border-zinc-100 pt-3 text-sm">
                            <h3 class="font-semibold text-zinc-900">{{ text('Tracciamento', 'Tracking') }}</h3>
                            <p class="wrap-anywhere">
                                {{ [order.tracking_carrier, order.tracking_code].filter(Boolean).join(' · ') }}
                            </p>
                            <a
                                v-if="order.tracking_url"
                                :href="order.tracking_url"
                                rel="noreferrer"
                                class="w-fit font-medium text-brand-800 hover:underline"
                                >{{ text('Segui la spedizione', 'Track shipment') }}</a
                            >
                        </div>
                    </template>
                </OrderParties>
            </div>
            <!-- top-32 keeps the sticky aside clear of the store header and category bar. -->
            <aside
                class="grid min-w-0 gap-6 lg:sticky lg:top-32"
                :class="{ 'max-lg:order-first': unpaid && (onlinePayment || method.bank) }"
            >
                <Card
                    :title="text('Totale ordine', 'Order total')"
                    icon="document"
                    class="scroll-mt-36 print:break-inside-avoid print:shadow-none"
                >
                    <OrderTotals :snapshot="order.snapshot" />
                </Card>
                <Card
                    id="payment"
                    :title="text('Pagamento', 'Payment')"
                    icon="card"
                    class="scroll-mt-36 print:break-inside-avoid print:shadow-none"
                >
                    <div class="flex flex-wrap items-center justify-between gap-2 text-sm">
                        <p class="font-semibold text-zinc-900">
                            {{ text(method.name, method.name_en || method.name) }}
                        </p>
                        <Badge
                            v-if="unpaid || order.payment_status !== 'pending'"
                            :variant="
                                order.payment_status === 'paid'
                                    ? 'cielo'
                                    : order.payment_status === 'refunded'
                                      ? 'secondary'
                                      : 'sabbia'
                            "
                        >
                            {{ label(payments[order.customer_payment]) }}
                        </Badge>
                    </div>
                    <p v-if="order.payment_status === 'paid' && order.paid_at" class="text-sm text-zinc-600">
                        {{ text('Pagato il', 'Paid on') }}
                        <time :datetime="order.paid_at">{{ regionalDate(order.paid_at) }}</time>
                    </p>
                    <BankCoordinates
                        v-if="method.bank"
                        :bank="method.bank"
                        :order-id="order.id"
                        :order-reference="order.reference"
                    />
                    <p v-if="method.instructions" class="text-sm whitespace-pre-line">
                        {{ text(method.instructions, method.instructions_en || method.instructions) }}
                    </p>
                    <div v-if="onlinePayment" class="grid gap-3 border-t border-zinc-100 pt-3 print:hidden">
                        <p v-if="onlineRefund?.state !== 'succeeded'" class="text-sm" role="status">
                            {{
                                text(
                                    onlinePaymentStatus[onlinePayment.state],
                                    englishOnlinePaymentStatus[onlinePayment.state],
                                )
                            }}
                        </p>
                        <p v-if="onlineRefund" class="text-sm" role="status">
                            {{
                                text(
                                    onlineRefundStatus[onlineRefund.state],
                                    englishOnlineRefundStatus[onlineRefund.state],
                                )
                            }}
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
                                onlinePayment.cancel_requested_at &&
                                order.payment_status === 'pending' &&
                                order.status === 'placed'
                            "
                            class="text-sm"
                            role="status"
                        >
                            {{ text('Annullamento in verifica.', 'Cancellation is being verified.') }}
                        </p>
                        <form
                            v-if="order.status === 'placed' && order.payment_status === 'pending'"
                            class="grid gap-2"
                            method="post"
                            :action="paymentPath"
                            @submit.prevent="proceed"
                        >
                            <input type="hidden" name="_token" :value="csrfToken" />
                            <Button
                                v-if="payable"
                                type="submit"
                                name="refresh"
                                value="false"
                                :disabled="payment.processing"
                                >{{
                                    onlinePayment.provider_id === 'payment-paypal'
                                        ? text('Paga con PayPal', 'Pay with PayPal')
                                        : text('Paga online', 'Pay online')
                                }}</Button
                            >
                            <Button
                                v-if="onlinePayment.state !== 'review'"
                                type="submit"
                                name="refresh"
                                value="true"
                                variant="secondary"
                                :disabled="payment.processing"
                                >{{ text('Aggiorna pagamento', 'Refresh payment') }}</Button
                            >
                        </form>
                        <p v-if="paymentError" class="text-sm text-red-700" role="alert">{{ paymentError }}</p>
                    </div>
                </Card>
            </aside>
        </div>
        <details class="rounded-xl border border-zinc-200 bg-white p-5 print:hidden">
            <summary class="cursor-pointer font-semibold">{{ text('Cronologia ordine', 'Order history') }}</summary>
            <ol class="mt-4 divide-y divide-zinc-100 text-sm">
                <li v-for="(event, i) in timeline" :key="i" class="grid gap-1 py-3 sm:grid-cols-[12rem_1fr]">
                    <time :datetime="event.at" class="text-zinc-600">{{ regionalDate(event.at) }}</time>
                    <span class="font-medium wrap-anywhere">{{ text(event.it, event.en || event.it) }}</span>
                </li>
            </ol>
        </details>
    </article>
</template>
