<script setup lang="ts">
import RichContent from '../../../components/RichContent.vue';
import type { SaleTerms } from '../../../types/content';
import PrivacyLink from '../../../components/PrivacyLink.vue';
import { useRegionalFormat } from '../../../composables/regionalFormat';
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import messagesIT from '../../../../translations/ui/shop.json';

import { Head, Link, router, useForm, usePage } from '@inertiajs/vue3';
import { computed, nextTick, onMounted, ref, useTemplateRef, watch } from 'vue';

import ConfigurationDetails from '../../../components/cart/ConfigurationDetails.vue';
import { groupCartLines, type CartLine } from '../../../types/cart';
import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import Icon from '../../../components/Icon.vue';
import FormSelect from '../../../components/FormSelect.vue';
import CheckoutDetailsForm, {
    type CheckoutAddress,
    type CheckoutDetails,
    type DetailsFields,
} from '../../../components/customer/CheckoutDetailsForm.vue';
import Alert from '../../../components/Alert.vue';
import CheckoutSteps from '../../../components/cart/CheckoutSteps.vue';
import MethodChoices, { type MethodOption } from '../../../components/cart/MethodChoices.vue';
import FormCheckbox from '../../../components/FormCheckbox.vue';
import ProductThumbnail from '../../../components/ProductThumbnail.vue';
import type { Totals } from '../../../types/orders';
import PriceAmount from '../../../components/PriceAmount.vue';
import { useStoreMoney } from '../../../composables/storeMoney';
import { useStoreLanguage } from '../../../composables/storeLanguage';
const formats = useRegionalFormat();

const tr = useInterfaceLanguage(messagesIT);
const { path, text, locale } = useStoreLanguage();
const page = usePage();
const enhanced = ref(false);
onMounted(() => (enhanced.value = true));

type Selection = { address: number; country: string; shipping: number; payment: number };
const props = defineProps<{
    quote: {
        currency: string;
        cart: { lines: CartLine[]; totals: Totals; country: string; changed_price_ids?: number[] };
        shipping: MethodOption[];
        payment: MethodOption[];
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
    terms?: SaleTerms;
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
const detailsDirty = ref(false);
const methodsFailed = ref(false);
const methodsErrors = computed(() => Object.entries(methods.errors));
const cartChanged = computed(
    () => methodsErrors.value.some(([field]) => field === 'cart') || Boolean(nativeError('cart')),
);
const methodsError = computed(() => methodsErrors.value[0]?.[1] || nativeError('methods') || nativeError('cart'));
const reviewError = computed(
    () => props.reviewError || nativeError('review') || nativeError('confirm') || nativeError('accept_terms'),
);
const confirmation = useForm({
    review_token: props.reviewToken ?? '',
    confirm: false,
    accept_terms: false,
});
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
const controlsDisabled = computed(() =>
    props.detailsSaved ? methodsDisabled.value || confirmation.processing : props.mergePending,
);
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
const { priceParts } = useStoreMoney();
const money = (value: string | number) => formats.money(value, props.quote.currency);
function syncMethods() {
    methods.defaults({ ...props.selection, cart_revision: props.cartRevision }).reset();
    confirmation.reset('confirm', 'accept_terms');
}
watch(
    [
        () => props.terms?.digest,
        () => props.cartRevision,
        () => props.selection.country,
        () => props.selection.shipping,
        () => props.selection.payment,
    ],
    syncMethods,
);
function updateTotal() {
    if (controlsDisabled.value) return;
    confirmation.reset('confirm', 'accept_terms');
    if (!props.detailsSaved) {
        const { address, country, shipping, payment } = methods;
        router.get(
            path('/checkout'),
            { address, country, shipping, payment },
            {
                preserveScroll: true,
                // Estimating must not discard the details being typed.
                preserveState: true,
                replace: true,
            },
        );
        return;
    }
    methodsFailed.value = false;
    const focused = document.activeElement?.id;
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
        // Disabling the choices while saving drops the keyboard focus.
        onFinish: async () => {
            await nextTick();
            if (focused) document.getElementById(focused)?.focus({ preventScroll: true });
        },
    });
}
function changeMethod(kind: 'shipping' | 'payment', value: number) {
    methods[kind] = value;
    updateTotal();
}
const methodsSection = useTemplateRef<HTMLElement>('methodsSection');
async function showMethods() {
    await nextTick();
    methodsSection.value?.scrollIntoView({
        behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'instant' : 'smooth',
    });
}
const missing = computed(() => {
    if (!props.detailsSaved || hasReview.value || methods.processing || props.quote.issue) return '';
    if (methodsDisabled.value) return '';
    if (!methods.shipping) return tr('Choose a shipping method to continue.');
    if (!methods.payment) return tr('Choose a payment method to continue.');
    return '';
});
const cartHref = computed(() =>
    path('/cart?country=' + props.quote.cart.country + (props.mergePending ? '#unione-carrelli' : '')),
);
function changeCountry(value: string | undefined) {
    methods.address = methods.shipping = methods.payment = 0;
    methods.country = value ?? '';
    updateTotal();
}
</script>

<template>
    <Head :title="tr('Checkout')" />
    <CheckoutSteps :current="detailsSaved ? 'methods' : 'details'" :cart-href="cartHref" />
    <h1 class="text-3xl font-semibold tracking-tight text-zinc-900">
        {{ tr('Checkout') }}
    </h1>
    <Alert v-if="mergePending" tone="warning">
        {{ tr('Finish merging the carts before continuing.') }}
        <Link :href="cartHref" class="w-fit font-semibold underline">{{ tr('Resolve the cart merge') }}</Link>
    </Alert>
    <div class="grid items-start gap-6 lg:grid-cols-[minmax(0,1fr)_22rem]">
        <div class="grid min-w-0 gap-6">
            <PrivacyLink />
            <CheckoutDetailsForm
                v-if="detailsFields"
                :fields="detailsFields"
                :details="details"
                :saved-errors="detailsErrors"
                :saved="detailsSaved"
                :country="selection.country"
                :signed-in="signedIn"
                :addresses="addresses"
                :cart-revision="cartRevision"
                :csrf-token="csrfToken"
                :enhanced="enhanced"
                :details-address="detailsAddress"
                :busy="methods.processing || confirmation.processing"
                @dirty="detailsDirty = $event"
                @saved="showMethods"
            />
            <section v-if="detailsSaved" ref="methodsSection" class="scroll-mt-32">
                <form
                    class="grid gap-6"
                    :aria-busy="methods.processing"
                    :action="path('/checkout/methods')"
                    method="post"
                    @submit.prevent="updateTotal"
                >
                    <input type="hidden" name="_token" :value="csrfToken" />
                    <input type="hidden" name="cart_revision" :value="cartRevision" />
                    <Alert v-if="detailsDirty">
                        {{ tr('Save the changes to your details to choose shipping and payment.') }}
                    </Alert>
                    <Alert v-if="quote.methods_changed" tone="warning">
                        {{ tr('Some selected methods have changed. Check the options and total.') }}
                    </Alert>
                    <Alert v-if="methodsError || methodsFailed" tone="error">
                        {{ methodsError || tr('Unable to update the total. Try again.') }}
                        <Link v-if="cartChanged" :href="path('/checkout')" class="w-fit font-semibold underline">
                            {{ tr('Reload checkout') }}
                        </Link>
                    </Alert>
                    <Alert v-if="quote.issue" tone="warning">{{ quote.issue }}</Alert>
                    <Card v-if="quote.shipping.length" :title="tr('Shipping')" icon="home">
                        <MethodChoices
                            name="shipping"
                            :label="tr('Shipping')"
                            :options="quote.shipping"
                            :currency="quote.currency"
                            :disabled="controlsDisabled"
                            :model-value="methods.shipping"
                            @update:model-value="changeMethod('shipping', $event)"
                        />
                    </Card>
                    <Card v-if="quote.payment.length" :title="tr('Payment')" icon="card">
                        <p v-if="quote.totals?.gross === '0'">{{ tr('Nessun importo dovuto', 'Nothing to pay') }}</p>
                        <MethodChoices
                            v-else
                            name="payment"
                            :label="tr('Payment')"
                            :options="quote.payment"
                            :currency="quote.currency"
                            :disabled="controlsDisabled"
                            :model-value="methods.payment"
                            @update:model-value="changeMethod('payment', $event)"
                        />
                    </Card>
                    <Button
                        v-if="quote.shipping.length && (!enhanced || methodsFailed || methods.hasErrors)"
                        type="submit"
                        class="justify-self-start"
                        :disabled="controlsDisabled"
                        >{{ tr('Update total') }}</Button
                    >
                </form>
            </section>
        </div>
        <!-- top-32 keeps the sticky aside clear of the store header and category bar. -->
        <aside class="grid min-w-0 gap-6 lg:sticky lg:top-32">
            <Card :title="tr('Summary')" icon="cart">
                <template #actions>
                    <Link :href="cartHref" class="text-sm font-medium text-brand-800 hover:underline">{{
                        tr('Edit')
                    }}</Link>
                </template>
                <Alert v-if="quote.cart.changed_price_ids?.length">
                    {{ tr('The price or VAT of some items has changed. Check the total before placing your order.') }}
                </Alert>
                <ul class="grid max-h-80 gap-4 overflow-y-auto">
                    <li v-for="group in groups" :key="group.first.id" class="flex items-start gap-3 text-sm">
                        <ProductThumbnail
                            :src="group.image || group.first.image || ''"
                            :name="text(group.first.name, group.first.name_en || group.first.name)"
                        />
                        <div class="grid min-w-0 grow gap-1">
                            <p class="font-semibold wrap-anywhere text-zinc-900">
                                {{ text(group.first.name, group.first.name_en || group.first.name) }}
                            </p>
                            <div class="flex flex-wrap justify-between gap-x-2 tabular-nums">
                                <span class="text-zinc-600"
                                    >{{ group.quantity }} {{ tr('pcs') }}
                                    <template v-if="group.unit !== null"
                                        >× <PriceAmount :parts="priceParts(group.unitNet!, group.unit)" /></template
                                ></span>
                                <strong v-if="group.gross !== null" class="font-semibold text-zinc-900"
                                    ><PriceAmount :parts="priceParts(group.net!, group.gross)"
                                /></strong>
                            </div>
                            <ConfigurationDetails :members="group.members" :expanded="Boolean(group.issue)" />
                        </div>
                    </li>
                </ul>
                <dl
                    class="grid gap-2 border-t border-zinc-200 pt-4 text-sm tabular-nums"
                    :class="{ 'opacity-60': methods.processing }"
                >
                    <div class="flex justify-between gap-3">
                        <dt>
                            {{ tr('Items') }}
                            <span class="price-tax">{{ tr('including VAT') }}</span>
                        </dt>
                        <dd>{{ money(quote.cart.totals.gross) }}</dd>
                    </div>
                    <div class="flex justify-between gap-3">
                        <dt>
                            {{ tr('Shipping') }}
                            <span class="price-tax">{{ tr('including VAT') }}</span>
                        </dt>
                        <dd v-if="quotedShipping">{{ money(quotedShipping.fee.gross) }}</dd>
                        <dd v-else class="text-zinc-600">{{ tr('To be chosen') }}</dd>
                    </div>
                    <div v-if="quotedPayment && quotedPayment.fee.gross !== '0'" class="flex justify-between gap-3">
                        <dt>
                            {{ tr('Fee') }}
                            <span class="price-tax">{{ tr('including VAT') }}</span>
                        </dt>
                        <dd>{{ money(quotedPayment.fee.gross) }}</dd>
                    </div>
                    <template v-if="quote.totals">
                        <div
                            class="flex items-baseline justify-between gap-3 border-t border-zinc-200 pt-3 font-semibold text-zinc-900"
                        >
                            <dt class="text-base">{{ tr('Total') }}</dt>
                            <dd class="text-xl">{{ money(quote.totals.gross) }}</dd>
                        </div>
                        <div class="flex justify-between gap-3 text-xs text-zinc-600">
                            <dt>{{ tr('Subtotal before tax') }}</dt>
                            <dd>{{ money(quote.totals.net) }}</dd>
                        </div>
                        <div class="flex justify-between gap-3 text-xs text-zinc-600">
                            <dt>{{ tr('VAT') }}</dt>
                            <dd>{{ money(quote.totals.tax) }}</dd>
                        </div>
                    </template>
                </dl>
                <p v-if="methods.processing" class="text-sm text-zinc-700" role="status">
                    {{ tr('Updating your total…') }}
                </p>
                <Alert v-if="reviewError" tone="error">{{ reviewError }}</Alert>
                <p v-if="missing" class="rounded-lg bg-zinc-50 px-3 py-2 text-sm">{{ missing }}</p>
                <p v-if="signedIn && !verified" class="text-sm">
                    <Link :href="path('/verify-email')" class="font-semibold text-brand-800 hover:underline">{{
                        tr('Verify your email address [2]')
                    }}</Link>
                </p>
                <form
                    v-if="hasReview"
                    class="grid gap-3 border-t border-zinc-200 pt-4"
                    :action="path(signedIn ? '/checkout/orders' : '/checkout/guest-orders')"
                    method="post"
                    @submit.prevent="confirm"
                >
                    <input type="hidden" name="_token" :value="csrfToken" />
                    <input type="hidden" name="review_token" :value="reviewToken" />
                    <label class="flex cursor-pointer items-start gap-2.5 text-sm">
                        <FormCheckbox
                            v-model="confirmation.confirm"
                            name="confirm"
                            value="true"
                            class="mt-0.5 shrink-0"
                            required
                        />
                        {{ tr('I confirm the items, address and total') }}
                    </label>
                    <template v-if="terms">
                        <details class="min-w-0 text-sm">
                            <summary class="cursor-pointer font-medium text-mare-800 underline underline-offset-2">
                                {{ terms.title }}
                            </summary>
                            <div
                                :lang="terms.locale"
                                class="mt-3 max-h-72 overflow-auto rounded-lg bg-zinc-50 p-3"
                                tabindex="0"
                            >
                                <RichContent :rich="terms.rich" :body="terms.body" />
                            </div>
                        </details>
                        <label class="flex cursor-pointer items-start gap-2.5 text-sm">
                            <FormCheckbox
                                v-model="confirmation.accept_terms"
                                name="accept_terms"
                                value="true"
                                required
                                class="mt-0.5 shrink-0"
                            />
                            {{ tr('I accept the terms of sale') }}
                        </label>
                    </template>
                    <Alert v-if="confirmation.hasErrors" tone="error">
                        {{ Object.values(confirmation.errors)[0] }}
                    </Alert>
                    <Button
                        type="submit"
                        class="min-h-12 w-full text-base"
                        :disabled="
                            confirmation.processing ||
                            (enhanced && (!confirmation.confirm || (!!terms && !confirmation.accept_terms)))
                        "
                        >{{
                            confirmation.processing
                                ? tr('Placing order…')
                                : quotedPayment?.provider_id === 'payment-paypal'
                                  ? tr('Confirm and pay with PayPal')
                                  : tr('Place order')
                        }}</Button
                    >
                </form>
            </Card>
            <details
                v-if="!detailsSaved && quote.shipping.length + countries.length"
                class="group surface-frame px-5 py-4 text-sm"
                :open="Boolean(selection.shipping) || Boolean(quote.issue)"
            >
                <summary
                    class="flex cursor-pointer list-none items-center justify-between gap-3 font-medium text-zinc-900 [&::-webkit-details-marker]:hidden"
                >
                    {{ tr('How much is shipping?') }}
                    <Icon name="chevron-down" size="sm" class="transition-transform group-open:rotate-180" />
                </summary>
                <form class="mt-4 grid gap-4" :action="path('/checkout')" method="get" @submit.prevent="updateTotal">
                    <template v-if="signedIn">
                        <input type="hidden" name="country" :value="methods.country" />
                        <input v-if="methods.address" type="hidden" name="address" :value="methods.address" />
                    </template>
                    <FormSelect
                        v-else-if="countries.length"
                        id="checkout-country"
                        name="country"
                        :label="tr('Shipping country')"
                        :options="destinations"
                        :model-value="methods.country"
                        :disabled="controlsDisabled"
                        @update:model-value="changeCountry"
                    />
                    <MethodChoices
                        v-if="quote.shipping.length"
                        name="shipping"
                        :label="tr('Shipping')"
                        :options="quote.shipping"
                        :currency="quote.currency"
                        :disabled="controlsDisabled"
                        :model-value="methods.shipping"
                        required
                        @update:model-value="changeMethod('shipping', $event)"
                    />
                    <div v-if="quote.payment.length" class="grid gap-2">
                        <h3 class="font-medium text-zinc-900">{{ tr('Payment') }}</h3>
                        <p v-if="quote.totals?.gross === '0'">{{ tr('Nessun importo dovuto', 'Nothing to pay') }}</p>
                        <MethodChoices
                            v-else
                            name="payment"
                            :label="tr('Payment')"
                            :options="quote.payment"
                            :currency="quote.currency"
                            :disabled="controlsDisabled"
                            :model-value="methods.payment"
                            @update:model-value="changeMethod('payment', $event)"
                        />
                    </div>
                    <Alert v-if="quote.issue" tone="warning">{{ quote.issue }}</Alert>
                    <Button
                        v-if="!enhanced && quote.shipping.length"
                        type="submit"
                        variant="secondary"
                        class="justify-self-start"
                        >{{ tr('Update total') }}</Button
                    >
                </form>
            </details>
        </aside>
    </div>
</template>
