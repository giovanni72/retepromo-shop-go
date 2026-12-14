<script setup lang="ts">
import { Head, Link, router, useForm, usePage } from '@inertiajs/vue3';
import { computed, onMounted, ref, watch } from 'vue';

import ConfigurationDetails from '../../../components/cart/ConfigurationDetails.vue';
import { groupCartLines, type CartLine } from '../../../types/cart';
import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import FormSelect from '../../../components/FormSelect.vue';
import CheckoutDetailsForm, {
    type CheckoutAddress,
    type CheckoutDetails,
    type DetailsFields,
} from '../../../components/customer/CheckoutDetailsForm.vue';
import { minorMoney } from '../../../types/catalog';
import BankCoordinates from '../../../components/orders/BankCoordinates.vue';
import type { BankDetails } from '../../../types/orders';
import { useStoreLanguage } from '../../../composables/storeLanguage';

const { path, text, locale } = useStoreLanguage();
const page = usePage();
const enhanced = ref(false);
onMounted(() => (enhanced.value = true));

type Totals = { net: string; tax: string; gross: string };
type Option = {
    id: number;
    name: string;
    name_en?: string;
    instructions: string;
    instructions_en?: string;
    delivery_days: number | null;
    fee: Totals;
    bank?: BankDetails;
};
type Selection = { address: number; country: string; shipping: number; payment: number };
const props = defineProps<{
    supplierPending?: boolean;
    quote: {
        currency: string;
        cart: { lines: CartLine[]; totals: Totals; country: string; changed_price_ids?: number[] };
        shipping: Option[];
        payment: Option[];
        totals: Totals | null;
        issue: string;
        methods_changed: boolean;
    };
    countries: string[];
    selection: Selection;
    mergePending: boolean;
    signedIn: boolean;
    verified: boolean;
    addresses: CheckoutAddress[];
    cartRevision: number;
    reviewToken?: string;
    detailsFields?: DetailsFields;
    details?: CheckoutDetails | null;
    detailsSaved?: boolean;
    detailsErrors?: Record<string, string>;
    detailsAddress?: number;
    unsubmittedDetails?: boolean;
    csrfToken: string;
    reviewError?: string;
}>();
const groups = computed(() => groupCartLines(props.quote.cart.lines));
const methods = useForm({ ...props.selection, cart_revision: props.cartRevision });
const quotedShipping = computed(() => props.quote.shipping.find((method) => method.id === props.selection.shipping));
const quotedPayment = computed(() => props.quote.payment.find((method) => method.id === props.selection.payment));
const instructions = (method: Option) => text(method.instructions, method.instructions_en || method.instructions);
const detailsDirty = ref(false);
const methodsFailed = ref(false);
const methodsErrors = computed(() => Object.entries(methods.errors));
const cartChanged = computed(
    () => methodsErrors.value.some(([field]) => field === 'cart') || Boolean(nativeError('cart')),
);
const methodsError = computed(() => methodsErrors.value[0]?.[1] || nativeError('methods') || nativeError('cart'));
const reviewError = computed(() => props.reviewError || nativeError('review') || nativeError('confirm'));
const confirmation = useForm({ review_token: props.reviewToken ?? '', confirm: false });
const methodsDisabled = computed(
    () =>
        detailsDirty.value ||
        props.unsubmittedDetails ||
        methods.processing ||
        props.mergePending ||
        Boolean(props.detailsErrors),
);
function nativeError(field: string) {
    const error = page.props.errors?.[field];
    return !enhanced.value && typeof error === 'string' ? error : '';
}
const controlsDisabled = computed(() => methodsDisabled.value || confirmation.processing);
const hasReview = computed(
    () =>
        Boolean(props.reviewToken) &&
        props.detailsSaved &&
        !methodsDisabled.value &&
        !methods.hasErrors &&
        !methodsFailed.value &&
        methods.address === props.selection.address &&
        methods.shipping === props.selection.shipping &&
        methods.payment === props.selection.payment,
);
function confirm() {
    if (!hasReview.value || confirmation.processing) return;
    confirmation.review_token = props.reviewToken ?? '';
    confirmation.post(path(props.signedIn ? '/checkout/orders' : '/checkout/guest-orders'), {
        preserveScroll: true,
    });
}
const destinations = computed(() => {
    const names = new Intl.DisplayNames(locale.value, { type: 'region' });
    return props.countries.map((value) => ({ value, label: names.of(value) ?? value }));
});
const money = (value: string | number) =>
    minorMoney(value, props.quote.currency, locale.value === 'en' ? 'en-GB' : 'it-IT');
const options = (choices: Option[]) => [
    { value: '', label: text('Seleziona', 'Select') },
    ...choices.map((method) => ({
        value: String(method.id),
        label: `${text(method.name, method.name_en || method.name)} · ${money(method.fee.gross)}`,
    })),
];
function syncMethods() {
    methods.defaults({ ...props.selection, cart_revision: props.cartRevision }).reset();
    confirmation.reset('confirm');
}
watch(
    [
        () => props.cartRevision,
        () => props.selection.country,
        () => props.selection.shipping,
        () => props.selection.payment,
    ],
    syncMethods,
);
function updateTotal() {
    if (controlsDisabled.value) return;
    confirmation.reset('confirm');
    if (!props.detailsSaved) {
        const { address, country, shipping, payment } = methods;
        router.get(path('/checkout'), { address, country, shipping, payment }, { preserveScroll: true });
        return;
    }
    methodsFailed.value = false;
    const showFailure = () => {
        methodsFailed.value = true;
        return false;
    };
    methods.post(path('/checkout/methods'), {
        preserveScroll: true,
        replace: true,
        onSuccess: syncMethods,
        onNetworkError: showFailure,
        onHttpException: showFailure,
    });
}
function changeMethod(kind: 'shipping' | 'payment', value: string | undefined) {
    methods[kind] = Number(value) || 0;
    if (props.detailsSaved) updateTotal();
}
function changeCountry(value: string | undefined) {
    methods.address = methods.shipping = methods.payment = 0;
    methods.country = value ?? '';
    updateTotal();
}
</script>

<template>
    <Head :title="text('Consegna e pagamento', 'Checkout')" />
    <h1 class="text-3xl font-semibold tracking-tight text-zinc-900">
        {{ text('Consegna e pagamento', 'Checkout') }}
    </h1>
    <p v-if="supplierPending" class="rounded-lg bg-amber-50 p-4 text-sm">
        {{
            text(
                'Il negoziante verificherà la disponibilità prima del pagamento.',
                'The store will confirm availability before payment.',
            )
        }}
    </p>
    <Link
        :href="path('/cart?country=' + quote.cart.country + (mergePending ? '#unione-carrelli' : ''))"
        class="w-fit text-sm font-medium text-brand-800 hover:underline"
        >{{
            mergePending
                ? text('Gestisci i carrelli da unire', 'Resolve the cart merge')
                : text('← Torna al carrello', '← Back to cart')
        }}</Link
    >
    <CheckoutDetailsForm
        v-if="detailsFields"
        :fields="detailsFields"
        :details="details"
        :saved-errors="detailsErrors"
        :signed-in="signedIn"
        :addresses="addresses"
        :cart-revision="cartRevision"
        :csrf-token="csrfToken"
        :enhanced="enhanced"
        :details-address="detailsAddress"
        :busy="methods.processing || confirmation.processing"
        @dirty="detailsDirty = $event"
    />
    <p v-if="detailsDirty || unsubmittedDetails" class="text-sm text-zinc-700" role="status">
        {{
            text(
                'Salva le modifiche ai dati prima di aggiornare il totale.',
                'Save the changes to your details before updating the total.',
            )
        }}
    </p>
    <p v-if="mergePending" class="text-sm text-red-700" role="status">
        {{ text('Completa l’unione dei carrelli prima di proseguire.', 'Finish merging the carts before continuing.') }}
    </p>
    <div class="grid items-start gap-4 lg:grid-cols-[minmax(0,1.8fr)_minmax(16rem,1fr)]">
        <Card
            :title="
                detailsSaved
                    ? text('Metodi di consegna e pagamento', 'Shipping and payment methods')
                    : text('Calcola i costi per destinazione', 'Estimate shipping and payment costs')
            "
        >
            <form
                class="grid gap-4"
                :aria-busy="methods.processing"
                :action="path(detailsSaved ? '/checkout/methods' : '/checkout')"
                :method="detailsSaved ? 'post' : 'get'"
                @submit.prevent="updateTotal"
            >
                <template v-if="detailsSaved">
                    <input type="hidden" name="_token" :value="csrfToken" />
                    <input type="hidden" name="cart_revision" :value="cartRevision" />
                </template>
                <template v-else-if="signedIn">
                    <input type="hidden" name="country" :value="methods.country" />
                    <input v-if="methods.address" type="hidden" name="address" :value="methods.address" />
                </template>
                <FormSelect
                    v-if="countries.length && !detailsSaved && !signedIn"
                    id="checkout-country"
                    name="country"
                    :label="text('Paese di consegna', 'Shipping country')"
                    :options="destinations"
                    :model-value="methods.country"
                    :disabled="controlsDisabled"
                    @update:model-value="changeCountry"
                />
                <FormSelect
                    v-if="quote.shipping.length"
                    id="checkout-shipping"
                    name="shipping"
                    :label="text('Consegna', 'Shipping')"
                    :options="options(quote.shipping)"
                    :model-value="String(methods.shipping || '')"
                    :disabled="controlsDisabled"
                    @update:model-value="changeMethod('shipping', $event)"
                    :required="!detailsSaved"
                />
                <div
                    v-if="quotedShipping && (instructions(quotedShipping) || quotedShipping.delivery_days !== null)"
                    class="grid gap-1 text-sm text-zinc-700"
                >
                    <p v-if="instructions(quotedShipping)" class="whitespace-pre-line">
                        {{ instructions(quotedShipping) }}
                    </p>
                    <p v-if="quotedShipping.delivery_days !== null">
                        {{ text('Tempo di consegna', 'Delivery time') }} {{ quotedShipping.delivery_days }}
                        {{ quotedShipping.delivery_days === 1 ? text('giorno', 'day') : text('giorni', 'days') }}
                    </p>
                </div>
                <FormSelect
                    v-if="quote.payment.length"
                    id="checkout-payment"
                    name="payment"
                    :label="text('Pagamento', 'Payment')"
                    :options="options(quote.payment)"
                    :model-value="String(methods.payment || '')"
                    :disabled="controlsDisabled"
                    @update:model-value="changeMethod('payment', $event)"
                />
                <div
                    v-if="quotedPayment && (quotedPayment.bank || instructions(quotedPayment))"
                    class="grid gap-2 rounded-md bg-zinc-50 p-3"
                >
                    <BankCoordinates v-if="quotedPayment.bank" :bank="quotedPayment.bank" />
                    <p v-if="instructions(quotedPayment)" class="whitespace-pre-line text-sm">
                        {{ instructions(quotedPayment) }}
                    </p>
                </div>
                <p v-if="quote.methods_changed" class="text-sm text-zinc-700" role="status">
                    {{
                        text(
                            'Alcuni metodi scelti sono cambiati. Controlla le opzioni e il totale.',
                            'Some selected methods have changed. Check the options and total.',
                        )
                    }}
                </p>
                <p v-if="methods.processing" class="text-sm text-zinc-700" role="status">
                    {{ text('Aggiornamento del totale…', 'Updating your total…') }}
                </p>
                <p v-if="methodsError || methodsFailed" class="text-sm text-red-700" role="alert">
                    {{
                        methodsError ||
                        text('Impossibile aggiornare il totale. Riprova.', 'Unable to update the total. Try again.')
                    }}
                </p>
                <Link
                    v-if="cartChanged"
                    :href="path('/checkout')"
                    class="w-fit text-sm font-medium text-brand-800 hover:underline"
                >
                    {{ text('Ricarica il checkout', 'Reload checkout') }}
                </Link>
                <p v-if="quote.issue" class="text-sm text-red-700" role="status">{{ quote.issue }}</p>
                <Button
                    v-if="quote.shipping.length && (!enhanced || !detailsSaved || methodsFailed || methods.hasErrors)"
                    type="submit"
                    class="justify-self-start"
                    :disabled="controlsDisabled"
                    >{{ text('Aggiorna totale', 'Update total') }}</Button
                >
            </form>
        </Card>
        <Card :title="text('Riepilogo', 'Summary')">
            <p
                v-if="quote.cart.changed_price_ids?.length"
                class="rounded-md bg-cielo-200/40 px-3 py-2 text-sm text-cielo-900"
            >
                {{
                    text(
                        'Il prezzo o l’IVA di alcuni articoli sono cambiati. Controlla il totale prima di confermare.',
                        'The price or VAT of some items has changed. Check the total before placing your order.',
                    )
                }}
            </p>
            <div v-for="group in groups" :key="group.first.id" class="grid gap-1 border-b border-zinc-200 pb-3 text-sm">
                <strong
                    >{{ text(group.first.name, group.first.name_en || group.first.name) }} · {{ group.code }}</strong
                >
                <div class="flex flex-wrap justify-between gap-2 tabular-nums">
                    <span
                        >{{ group.quantity }} {{ text('pz', 'pcs') }}
                        <span v-if="group.unit !== null">· {{ money(group.unit) }} / {{ text('pz', 'pc') }}</span></span
                    >
                    <strong v-if="group.gross !== null">{{ money(group.gross) }}</strong>
                </div>
                <ConfigurationDetails :members="group.members" :expanded="Boolean(group.issue)" />
            </div>
            <dl class="grid gap-2 text-sm tabular-nums">
                <div class="flex justify-between gap-3">
                    <dt>{{ text('Articoli IVA inclusa', 'Items including VAT') }}</dt>
                    <dd>{{ money(quote.cart.totals.gross) }}</dd>
                </div>
                <div v-if="quotedShipping" class="flex justify-between gap-3">
                    <dt>{{ text('Consegna IVA inclusa', 'Shipping including VAT') }}</dt>
                    <dd>{{ money(quotedShipping.fee.gross) }}</dd>
                </div>
                <div v-if="quotedPayment" class="flex justify-between gap-3">
                    <dt>{{ text('Commissione IVA inclusa', 'Fee including VAT') }}</dt>
                    <dd>{{ money(quotedPayment.fee.gross) }}</dd>
                </div>
                <template v-if="quote.totals">
                    <div class="flex justify-between gap-3 border-t border-zinc-200 pt-2">
                        <dt>{{ text('Imponibile', 'Subtotal before tax') }}</dt>
                        <dd>{{ money(quote.totals.net) }}</dd>
                    </div>
                    <div class="flex justify-between gap-3">
                        <dt>{{ text('IVA', 'VAT') }}</dt>
                        <dd>{{ money(quote.totals.tax) }}</dd>
                    </div>
                    <div class="flex justify-between gap-3 border-t border-zinc-200 pt-2 font-semibold">
                        <dt>{{ text('Totale', 'Total') }}</dt>
                        <dd>{{ money(quote.totals.gross) }}</dd>
                    </div>
                </template>
            </dl>
            <p v-if="reviewError" role="alert" class="text-sm text-red-700">{{ reviewError }}</p>
            <p v-if="!signedIn && !detailsFields" class="text-sm">
                <Link :href="path('/login')" class="font-semibold text-brand-800 hover:underline">{{
                    text('Accedi per confermare l’ordine', 'Sign in to place your order')
                }}</Link>
            </p>
            <p v-else-if="signedIn && !verified" class="text-sm">
                <Link :href="path('/verify-email')" class="font-semibold text-brand-800 hover:underline">{{
                    text('Verifica il tuo indirizzo email', 'Verify your email address')
                }}</Link>
            </p>
            <form
                v-if="hasReview"
                class="grid gap-3 border-t border-zinc-200 pt-3"
                :action="path(signedIn ? '/checkout/orders' : '/checkout/guest-orders')"
                method="post"
                @submit.prevent="confirm"
            >
                <input type="hidden" name="_token" :value="csrfToken" />
                <input type="hidden" name="review_token" :value="reviewToken" />
                <label class="flex items-center gap-2 text-sm"
                    ><input
                        v-model="confirmation.confirm"
                        name="confirm"
                        value="true"
                        type="checkbox"
                        class="accent-brand-800"
                        required
                    />
                    {{ text('Confermo articoli, indirizzo e totale', 'I confirm the items, address and total') }}</label
                >
                <p v-if="confirmation.hasErrors" role="alert" class="text-sm text-red-700">
                    {{ Object.values(confirmation.errors)[0] }}
                </p>
                <Button
                    type="submit"
                    class="justify-self-start"
                    :disabled="confirmation.processing || (enhanced && !confirmation.confirm)"
                    >{{ text('Effettua ordine', 'Place order') }}</Button
                >
            </form>
        </Card>
    </div>
</template>
