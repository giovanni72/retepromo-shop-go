<script setup lang="ts">
import { Head, Link } from '@inertiajs/vue3';
import { computed, onMounted, onUnmounted, ref } from 'vue';

import Button from '../../../components/Button.vue';
import Alert from '../../../components/Alert.vue';
import Card from '../../../components/Card.vue';
import Icon from '../../../components/Icon.vue';
import { useStoreLanguage } from '../../../composables/storeLanguage';
import { minorMoney } from '../../../types/catalog';

type CheckoutSession = { canConfirm: boolean };
type CheckoutActions = {
    getSession(): CheckoutSession;
    confirm(options: { redirect: 'if_required' }): Promise<{ type: 'success' | 'error' }>;
};
type PaymentElement = {
    mount(target: HTMLElement): void;
    destroy(): void;
    on(event: 'loaderror', callback: () => void): void;
};
type StripeCheckout = {
    loadActions(): Promise<{ type: 'success'; actions: CheckoutActions } | { type: 'error' }>;
    on(event: 'change', callback: (session: CheckoutSession) => void): void;
    createPaymentElement(): PaymentElement;
};
type StripeFactory = (
    key: string,
    options: { locale: string },
) => {
    initCheckoutElementsSdk(options: { clientSecret: string }): StripeCheckout;
};
const props = defineProps<{
    reference: string;
    currency: string;
    amount: string;
    elementsKey: string;
    guest: boolean;
    csrfToken: string;
    revision: number;
}>();
const { path, text, locale } = useStoreLanguage();
const title = computed(() => text('Paga con carta', 'Pay by card'));
const receipt = computed(() => path((props.guest ? '/checkout/receipt/' : '/account/orders/') + props.reference));
const amount = computed(() => minorMoney(props.amount, props.currency, locale.value === 'en' ? 'en-GB' : 'it-IT'));
const target = ref<HTMLElement>();
const enhanced = ref(false);
const state = ref<'loading' | 'ready' | 'paying' | 'failed'>(props.elementsKey ? 'loading' : 'failed');
const canConfirm = ref(false);
const paymentError = ref(false);
const controller = new AbortController();
let element: PaymentElement | undefined;
let actions: CheckoutActions | undefined;

async function loadStripe(): Promise<StripeFactory> {
    const stripeWindow = window as Window & { Stripe?: StripeFactory };
    if (!stripeWindow.Stripe) {
        await new Promise<void>((resolve, reject) => {
            const script = document.createElement('script');
            script.src = 'https://js.stripe.com/endive/stripe.js';
            script.async = true;
            script.referrerPolicy = 'no-referrer';
            script.onload = () => resolve();
            script.onerror = () => reject(new Error('Stripe.js failed to load'));
            document.head.appendChild(script);
        });
    }
    if (!stripeWindow.Stripe) throw new Error('Stripe.js is unavailable');
    return stripeWindow.Stripe;
}

async function clientSecret() {
    for (let attempt = 0; attempt < 4; attempt++) {
        const response = await fetch(receipt.value + '/payment/session', {
            method: 'POST',
            headers: {
                Accept: 'application/json',
                'Content-Type': 'application/json',
                'X-CSRF-TOKEN': props.csrfToken,
            },
            body: JSON.stringify({ revision: props.revision }),
            credentials: 'same-origin',
            cache: 'no-store',
            signal: AbortSignal.any([controller.signal, AbortSignal.timeout(35_000)]),
        });
        if (!response.ok || response.redirected) throw new Error('Checkout session unavailable');
        const session: { pending?: boolean; client_secret?: string } = await response.json();
        if (!session.pending) return session.client_secret;
        if (attempt < 3) await new Promise((resolve) => setTimeout(resolve, 1200));
    }
    throw new Error('Checkout session pending');
}

onMounted(async () => {
    enhanced.value = true;
    if (!props.elementsKey) return;
    try {
        const stripe = await loadStripe();
        if (controller.signal.aborted) return;
        const secret = await clientSecret();
        if (controller.signal.aborted) return;
        if (!secret) {
            window.location.replace(receipt.value);
            return;
        }
        const checkout = stripe(props.elementsKey, { locale: locale.value }).initCheckoutElementsSdk({
            clientSecret: secret,
        });
        const loaded = await checkout.loadActions();
        if (controller.signal.aborted || !target.value) return;
        if (loaded.type !== 'success') throw new Error('Checkout session invalid');
        actions = loaded.actions;
        checkout.on('change', (session) => (canConfirm.value = session.canConfirm));
        canConfirm.value = actions.getSession().canConfirm;
        element = checkout.createPaymentElement();
        element.on('loaderror', () => (state.value = 'failed'));
        state.value = 'ready';
        element.mount(target.value);
    } catch {
        if (!controller.signal.aborted) state.value = 'failed';
    }
});

onUnmounted(() => {
    controller.abort();
    element?.destroy();
});

async function pay() {
    if (!actions || !canConfirm.value || state.value !== 'ready') return;
    state.value = 'paying';
    paymentError.value = false;
    try {
        const result = await actions.confirm({ redirect: 'if_required' });
        if (result.type === 'error') {
            paymentError.value = true;
            state.value = 'ready';
            return;
        }
    } catch {
        // The confirmation may have reached Stripe before the connection failed.
    }
    if (!controller.signal.aborted) window.location.replace(receipt.value);
}
</script>

<template>
    <Head :title="title" />
    <section class="mx-auto grid w-full max-w-xl gap-4">
        <Link
            :href="receipt"
            class="flex w-fit items-center gap-1.5 text-sm font-medium text-zinc-600 hover:text-zinc-900"
        >
            <Icon name="arrow-left" size="sm" />
            {{ text('Riepilogo ordine', 'Order summary') }}
        </Link>
        <h1 class="text-3xl font-semibold tracking-tight text-zinc-900">{{ title }}</h1>
        <Card :title="text('Ordine', 'Order') + ' ' + reference" icon="card">
            <template #actions>
                <p class="text-xl font-semibold tabular-nums text-zinc-900">{{ amount }}</p>
            </template>
            <p v-if="!enhanced" class="text-sm">
                {{ text('Il modulo della carta richiede JavaScript.', 'The card form requires JavaScript.') }}
            </p>
            <form v-if="elementsKey" v-show="enhanced" class="grid gap-4" @submit.prevent="pay">
                <div ref="target" :aria-busy="state === 'loading' || state === 'paying'"></div>
                <p v-if="state === 'loading' || state === 'paying'" role="status" class="text-sm text-zinc-700">
                    {{
                        state === 'paying'
                            ? text('Conferma in corso…', 'Confirming payment…')
                            : text('Caricamento del modulo…', 'Loading payment form…')
                    }}
                </p>
                <Alert v-if="paymentError" tone="error">
                    {{
                        text(
                            'Pagamento non confermato. Controlla i dati della carta e riprova.',
                            'Payment could not be confirmed. Check your card details and try again.',
                        )
                    }}
                </Alert>
                <Button
                    v-if="state === 'ready' || state === 'paying'"
                    type="submit"
                    class="min-h-12 w-full text-base"
                    :disabled="!canConfirm || state !== 'ready'"
                >
                    {{ text('Paga', 'Pay') }} {{ amount }}
                </Button>
            </form>
            <Alert v-if="state === 'failed'" tone="error">
                {{
                    text(
                        'Il modulo di pagamento non è disponibile. Torna al riepilogo per riprovare.',
                        'The payment form is unavailable. Return to the order summary to try again.',
                    )
                }}
            </Alert>
        </Card>
        <p v-if="state !== 'failed'" class="text-center text-xs text-zinc-600">
            {{
                text(
                    'I dati della carta sono gestiti da Stripe e non passano dal negozio.',
                    'Your card details are handled by Stripe and never reach the store.',
                )
            }}
        </p>
    </section>
</template>
