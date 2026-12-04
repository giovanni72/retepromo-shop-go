<script setup lang="ts">
import { Link, useForm } from '@inertiajs/vue3';
import { computed, ref, watch } from 'vue';

import Button from '../Button.vue';
import Card from '../Card.vue';
import FormSelect from '../FormSelect.vue';
import CheckoutBillingFields from './CheckoutBillingFields.vue';
import CustomerFields from './CustomerFields.vue';
import type { CustomerFieldSettings, CustomerType } from '../../types/customer-fields';
import { useStoreLanguage } from '../../composables/storeLanguage';

const { path, text } = useStoreLanguage();

type Scope = 'contact' | 'shipping' | 'billing';
export type DetailsFields = Record<CustomerType, Record<Scope, CustomerFieldSettings>>;
export type CheckoutAddress = {
    id: number;
    label: string;
    country: string;
    street: string;
    city: string;
    is_default: boolean;
};
export type CheckoutDetails = {
    contact: Record<string, string>;
    shipping: Record<string, string>;
    billing: Record<string, string> | null;
    kind: CustomerType;
    invoice_requested: boolean;
    billing_same?: boolean;
};
const props = defineProps<{
    fields: DetailsFields;
    details?: CheckoutDetails | null;
    savedErrors?: Record<string, string>;
    signedIn: boolean;
    addresses: CheckoutAddress[];
    cartRevision: number;
    busy?: boolean;
    csrfToken: string;
    enhanced: boolean;
    detailsAddress?: number;
}>();
const emit = defineEmits<{ dirty: [value: boolean] }>();
const addressId = ref(props.detailsAddress ? String(props.detailsAddress) : '');
const applyingAddress = ref(false);
const addressError = ref('');
const addressOptions = computed(() => [
    { value: '', label: text('Scegli un indirizzo', 'Select an address') },
    ...props.addresses.map((address) => ({
        value: String(address.id),
        label: [address.label, address.street, address.city, address.is_default ? text('Predefinito', 'Default') : '']
            .filter(Boolean)
            .join(' · '),
    })),
]);
watch(
    () => props.detailsAddress,
    (id) => (addressId.value = id ? String(id) : ''),
);
function initial() {
    return {
        contact: { ...props.details?.contact },
        shipping: { ...props.details?.shipping },
        billing: { ...props.details?.billing },
        kind: props.details?.kind ?? 'private',
        invoice_requested: props.details?.invoice_requested ?? false,
        billing_same: props.details ? (props.details.billing_same ?? false) : true,
        cart_revision: props.cartRevision,
    };
}
const form = useForm(initial());
const cartError = computed(
    () => Object.entries(form.errors).find(([key]) => key === 'cart')?.[1] || props.savedErrors?.cart,
);
watch(
    () => form.isDirty,
    (dirty) => emit('dirty', dirty),
);
watch(
    () => props.cartRevision,
    (revision) => {
        form.defaults('cart_revision', revision);
        form.cart_revision = revision;
    },
);
function errors(scope: Scope) {
    const savedErrors = Object.fromEntries(
        Object.entries(props.savedErrors ?? {}).filter(([key]) => {
            if (!key.startsWith(scope + '.')) return false;
            const name = key.slice(scope.length + 1);
            return (form[scope][name] ?? '') === (props.details?.[scope]?.[name] ?? '');
        }),
    );
    return Object.fromEntries(
        Object.entries({ ...savedErrors, ...form.errors })
            .filter(([key]) => key.startsWith(scope + '.'))
            .map(([key, message]) => [key.slice(scope.length + 1), message]),
    );
}
async function applyAddress() {
    if (!addressId.value || applyingAddress.value || props.busy) return;
    applyingAddress.value = true;
    addressError.value = '';
    try {
        const response = await fetch(path(`/checkout/addresses/${addressId.value}`), {
            headers: { Accept: 'application/json' },
        });
        if (!response.ok) throw new Error('address lookup failed');
        const address: Record<string, string> = await response.json();
        form.shipping = { ...address, delivery_notes: form.shipping.delivery_notes ?? '' };
        if ('phone' in address) form.contact.account_phone = address.phone;
        const shippingErrors = Object.keys(form.errors).filter((key): key is `shipping.${string}` =>
            key.startsWith('shipping.'),
        );
        form.clearErrors(...shippingErrors, 'contact.account_phone');
    } catch {
        addressError.value = text(
            'Impossibile caricare l’indirizzo. Riprova.',
            'Unable to load the address. Try again.',
        );
    } finally {
        applyingAddress.value = false;
    }
}
function save() {
    if (form.processing || applyingAddress.value || props.busy) return;
    form.clearErrors('billing_same');
    form.post(path(props.signedIn ? '/checkout/details' : '/checkout/guest-details'), {
        preserveScroll: true,
        onSuccess: () => {
            form.defaults(initial());
            form.reset();
            addressId.value = props.detailsAddress ? String(props.detailsAddress) : '';
        },
    });
}
</script>

<template>
    <Card
        :title="
            signedIn
                ? text('Dati per questo ordine', 'Details for this order')
                : text('Acquista senza account', 'Checkout as a guest')
        "
    >
        <form class="grid gap-4" :action="path('/checkout')" method="post" @submit.prevent="save">
            <input type="hidden" name="_token" :value="csrfToken" />
            <input type="hidden" name="cart_revision" :value="cartRevision" />
            <input
                v-if="!form.invoice_requested && form.kind !== 'business' && form.billing_same"
                type="hidden"
                name="billing_same"
                value="true"
            />
            <!-- Enter in a text field must continue checkout before any secondary submit action. -->
            <input type="submit" name="action" value="continue" hidden />
            <FormSelect
                v-if="!signedIn"
                id="guest-kind"
                name="kind"
                :label="text('Tipologia cliente', 'Customer type')"
                :model-value="form.kind"
                :options="[
                    { value: 'private', label: text('Privato', 'Individual') },
                    { value: 'business', label: text('Azienda', 'Business') },
                ]"
                @update:model-value="form.kind = $event === 'business' ? 'business' : 'private'"
                :error="form.errors.kind || savedErrors?.kind"
            />
            <div v-if="addresses.length" class="flex flex-wrap items-end gap-3">
                <div class="min-w-0 grow sm:grow-0">
                    <FormSelect
                        id="checkout-address-book"
                        name="address_id"
                        v-model="addressId"
                        :label="text('Indirizzi in rubrica', 'Saved addresses')"
                        :options="addressOptions"
                        :disabled="applyingAddress || form.processing || busy"
                    />
                </div>
                <Button
                    type="submit"
                    name="action"
                    value="address"
                    formnovalidate
                    variant="cielo"
                    :disabled="(enhanced && !addressId) || applyingAddress || form.processing || busy"
                    @click.prevent="applyAddress"
                >
                    {{ applyingAddress ? text('Caricamento…', 'Loading…') : text('Usa indirizzo', 'Use address') }}
                </Button>
            </div>
            <Link
                v-if="signedIn"
                :href="path('/account/addresses')"
                class="w-fit text-sm font-medium text-brand-800 hover:underline"
            >
                {{ text('Gestisci la rubrica', 'Manage saved addresses') }}
            </Link>
            <p v-if="addressError || savedErrors?.address" role="alert" class="text-sm text-red-700">
                {{ addressError || savedErrors?.address }}
            </p>
            <fieldset class="grid gap-2">
                <legend class="pb-2 font-semibold">{{ text('Contatti', 'Contact details') }}</legend>
                <CustomerFields
                    v-model="form.contact"
                    v-bind="fields[form.kind].contact"
                    name-scope="contact"
                    :errors="errors('contact')"
                />
            </fieldset>
            <fieldset class="grid gap-2">
                <legend class="pb-2 font-semibold">{{ text('Indirizzo di consegna', 'Shipping address') }}</legend>
                <CustomerFields
                    v-model="form.shipping"
                    v-bind="fields[form.kind].shipping"
                    name-scope="shipping"
                    :errors="errors('shipping')"
                />
            </fieldset>
            <label v-if="form.kind === 'private'" class="flex items-center gap-2 text-sm"
                ><input
                    v-model="form.invoice_requested"
                    name="invoice_requested"
                    value="true"
                    type="checkbox"
                    class="accent-brand-800"
                />
                {{ text('Richiedo fattura', 'I need an invoice') }}</label
            >
            <fieldset v-if="form.invoice_requested || form.kind === 'business'" class="grid gap-2">
                <legend class="pb-2 font-semibold">{{ text('Dati di fatturazione', 'Billing details') }}</legend>
                <CheckoutBillingFields
                    v-model="form.billing"
                    v-model:same="form.billing_same"
                    :settings="fields[form.kind].billing"
                    name-scope="billing"
                    :shipping="form.shipping"
                    :shipping-modes="fields[form.kind].shipping.modes"
                    :errors="errors('billing')"
                    :separation-error="form.errors.billing_same || savedErrors?.billing_same"
                />
            </fieldset>
            <p v-if="cartError" role="alert" class="text-sm text-red-700">{{ cartError }}</p>
            <div class="flex flex-wrap gap-3">
                <Button
                    type="submit"
                    name="action"
                    value="continue"
                    :disabled="form.processing || applyingAddress || busy"
                    >{{
                        signedIn
                            ? text('Salva dati e continua', 'Save details and continue')
                            : text('Salva dati', 'Save details')
                    }}</Button
                >
                <Button v-if="!enhanced" type="submit" name="action" value="refresh" formnovalidate variant="sabbia">
                    {{ text('Aggiorna campi', 'Update fields') }}
                </Button>
            </div>
        </form>
    </Card>
</template>
