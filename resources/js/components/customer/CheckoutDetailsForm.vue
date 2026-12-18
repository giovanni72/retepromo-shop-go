<script setup lang="ts">
import FormCheckbox from '../FormCheckbox.vue';
import { Link, useForm } from '@inertiajs/vue3';
import { computed, nextTick, ref, useTemplateRef, watch } from 'vue';

import Button from '../Button.vue';
import Card from '../Card.vue';
import Alert from '../Alert.vue';
import FormSelect from '../FormSelect.vue';
import SegmentedControl from '../SegmentedControl.vue';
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
    /** The details are stored: show a recap and keep the form behind an edit toggle. */
    saved?: boolean;
    country?: string;
}>();
const emit = defineEmits<{ dirty: [value: boolean]; saved: [] }>();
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
        shipping: { shipping_country: props.country ?? '', ...props.details?.shipping } as Record<string, string>,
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
const root = useTemplateRef<HTMLElement>('root');
const editing = ref(Object.keys(props.savedErrors ?? {}).length > 0);
watch(
    () => props.savedErrors,
    (messages) => {
        if (Object.keys(messages ?? {}).length) editing.value = true;
    },
);
function toggle(event: Event) {
    editing.value = (event.currentTarget as HTMLDetailsElement).open;
    if (editing.value || form.processing) return;
    form.reset();
    form.clearErrors();
    addressId.value = props.detailsAddress ? String(props.detailsAddress) : '';
}
const recap = computed(() => {
    const { contact = {}, shipping = {}, billing } = props.details ?? {};
    const line = (...parts: (string | undefined)[]) => parts.filter(Boolean).join(' ');
    return [
        {
            title: text('Contatti', 'Contact details'),
            lines: [line(contact.first_name, contact.last_name), contact.email, contact.account_phone],
        },
        {
            title: text('Consegna', 'Delivery'),
            lines: [
                line(shipping.recipient_first_name, shipping.recipient_last_name),
                shipping.shipping_company,
                line(shipping.shipping_street, shipping.shipping_number, shipping.shipping_extra),
                line(
                    shipping.shipping_postal,
                    shipping.shipping_city,
                    shipping.shipping_region,
                    shipping.shipping_country,
                ),
                shipping.delivery_notes,
            ],
        },
        ...(billing && (props.details?.invoice_requested || props.details?.kind === 'business')
            ? [
                  {
                      title: text('Fatturazione', 'Billing'),
                      lines: [
                          billing.billing_company || line(billing.billing_first_name, billing.billing_last_name),
                          billing.vat_id,
                          billing.tax_id,
                      ],
                  },
              ]
            : []),
    ].map((section) => ({ ...section, lines: section.lines.filter(Boolean) }));
});
// The recipient's phone reads better next to the name than before it.
const shippingFields = computed(() => {
    const settings = props.fields[form.kind].shipping;
    const names = settings.fields.filter((field) => field.name.startsWith('recipient_'));
    return { ...settings, fields: [...names, ...settings.fields.filter((field) => !names.includes(field))] };
});
const mirrored = {
    first_name: 'recipient_first_name',
    last_name: 'recipient_last_name',
    account_phone: 'phone',
};
// Most customers ship to themselves: the recipient follows the contact until it is edited.
function setContact(contact: Record<string, string>) {
    const shipping = { ...form.shipping };
    for (const [from, to] of Object.entries(mirrored)) {
        if (!shipping[to] || shipping[to] === form.contact[from]) shipping[to] = contact[from] ?? '';
    }
    form.contact = contact;
    form.shipping = shipping;
}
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
            editing.value = false;
            emit('saved');
        },
        onError: async () => {
            await nextTick();
            root.value?.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus();
        },
    });
}
</script>

<template>
    <section ref="root">
        <Card :title="text('I tuoi dati', 'Your details')" icon="users">
            <p v-if="!signedIn && !saved" class="text-sm text-zinc-600">
                {{
                    text(
                        'Non serve registrarsi. Hai già un account?',
                        'No registration needed. Already have an account?',
                    )
                }}
                <Link :href="path('/login')" class="font-medium text-brand-800 underline">{{
                    text('Accedi', 'Sign in')
                }}</Link>
            </p>
            <div v-if="saved && !editing" class="grid gap-4 text-sm sm:grid-cols-2">
                <div v-for="section in recap" :key="section.title" class="grid content-start gap-0.5">
                    <h3 class="font-semibold text-zinc-900">{{ section.title }}</h3>
                    <p v-for="line in section.lines" :key="line" class="wrap-anywhere">{{ line }}</p>
                </div>
            </div>
            <component :is="saved ? 'details' : 'div'" :open="saved ? editing : undefined" @toggle="toggle">
                <summary
                    v-if="saved"
                    class="w-fit cursor-pointer list-none rounded text-sm font-medium text-brand-800 hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand-600 [&::-webkit-details-marker]:hidden"
                    :class="{ 'mb-5': editing }"
                >
                    {{
                        editing ? text('Annulla modifiche', 'Discard changes') : text('Modifica i dati', 'Edit details')
                    }}
                </summary>
                <form class="grid gap-6" :action="path('/checkout')" method="post" @submit.prevent="save">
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
                    <div v-if="!signedIn" class="grid gap-1.5">
                        <SegmentedControl
                            name="kind"
                            :label="text('Acquisti come', 'You are buying as')"
                            :model-value="form.kind"
                            :options="[
                                { value: 'private', label: text('Privato', 'Individual') },
                                { value: 'business', label: text('Azienda', 'Business') },
                            ]"
                            @update:model-value="form.kind = $event === 'business' ? 'business' : 'private'"
                        />
                        <p v-if="form.errors.kind || savedErrors?.kind" role="alert" class="text-sm text-red-700">
                            {{ form.errors.kind || savedErrors?.kind }}
                        </p>
                    </div>
                    <div v-if="addresses.length" class="grid gap-2 rounded-lg bg-zinc-50 p-4">
                        <div class="flex flex-wrap items-end gap-3">
                            <div class="min-w-0 grow">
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
                                variant="secondary"
                                :disabled="(enhanced && !addressId) || applyingAddress || form.processing || busy"
                                @click.prevent="applyAddress"
                            >
                                {{
                                    applyingAddress
                                        ? text('Caricamento…', 'Loading…')
                                        : text('Usa indirizzo', 'Use address')
                                }}
                            </Button>
                        </div>
                        <Link
                            :href="path('/account/addresses')"
                            class="w-fit text-sm font-medium text-brand-800 hover:underline"
                        >
                            {{ text('Gestisci la rubrica', 'Manage saved addresses') }}
                        </Link>
                        <p v-if="addressError || savedErrors?.address" role="alert" class="text-sm text-red-700">
                            {{ addressError || savedErrors?.address }}
                        </p>
                    </div>
                    <fieldset class="grid gap-2 border-t border-zinc-100 pt-5">
                        <legend class="float-left pb-2 text-base font-semibold text-zinc-900">
                            {{ text('Contatti', 'Contact details') }}
                        </legend>
                        <CustomerFields
                            :model-value="form.contact"
                            @update:model-value="setContact"
                            v-bind="fields[form.kind].contact"
                            name-scope="contact"
                            :errors="errors('contact')"
                        />
                    </fieldset>
                    <fieldset class="grid gap-2 border-t border-zinc-100 pt-5">
                        <legend class="float-left pb-2 text-base font-semibold text-zinc-900">
                            {{ text('Indirizzo di consegna', 'Shipping address') }}
                        </legend>
                        <CustomerFields
                            v-model="form.shipping"
                            v-bind="shippingFields"
                            name-scope="shipping"
                            :errors="errors('shipping')"
                        />
                    </fieldset>
                    <label
                        v-if="form.kind === 'private'"
                        class="flex cursor-pointer items-center gap-2.5 rounded-lg border border-zinc-200 px-4 py-3 text-sm font-medium text-zinc-900"
                        ><FormCheckbox v-model="form.invoice_requested" name="invoice_requested" value="true" />
                        {{ text('Richiedo fattura', 'I need an invoice') }}</label
                    >
                    <fieldset
                        v-if="form.invoice_requested || form.kind === 'business'"
                        class="grid gap-2 border-t border-zinc-100 pt-5"
                    >
                        <legend class="float-left pb-2 text-base font-semibold text-zinc-900">
                            {{ text('Dati di fatturazione', 'Billing details') }}
                        </legend>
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
                    <Alert v-if="cartError" tone="error">{{ cartError }}</Alert>
                    <div class="flex flex-wrap gap-3">
                        <Button
                            type="submit"
                            name="action"
                            value="continue"
                            :disabled="form.processing || applyingAddress || busy"
                            >{{
                                saved
                                    ? text('Salva modifiche', 'Save changes')
                                    : text('Continua con consegna e pagamento', 'Continue to shipping and payment')
                            }}</Button
                        >
                        <Button
                            v-if="!enhanced"
                            type="submit"
                            name="action"
                            value="refresh"
                            formnovalidate
                            variant="secondary"
                        >
                            {{ text('Aggiorna campi', 'Update fields') }}
                        </Button>
                    </div>
                </form>
            </component>
        </Card>
    </section>
</template>
