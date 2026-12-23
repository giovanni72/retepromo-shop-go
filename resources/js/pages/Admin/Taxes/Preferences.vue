<script setup lang="ts">
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import messagesIT from '../../../../translations/ui/adminPanel.json';

import { priceDisplayOptions } from '../../../types/priceDisplay';
import { Head } from '@inertiajs/vue3';
import PageNotices from '../../../components/PageNotices.vue';
import PageHeader from '../../../components/PageHeader.vue';

import { ref } from 'vue';

import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import FormSelect from '../../../components/FormSelect.vue';
import { countryOptions } from '../../../types/checkout-methods';
import TaxNav from './TaxNav.vue';

const tr = useInterfaceLanguage(messagesIT);
type SettingsDraft = {
    country: string;
    currency: string;
    price_mode: string;
    price_display: string;
    default_class_id: number | null;
};
type ChargeDraft = { shipping_class_id: number | null; payment_class_id: number | null };
const props = defineProps<{
    settings: SettingsDraft & ChargeDraft & { revision: number };
    settingsDraft?: SettingsDraft;
    chargeDraft?: ChargeDraft;
    classes: { id: number; name: string }[];
    countries: string[];
    currencies: string[];
    currencyLocked: boolean;
    priceModeLocked: boolean;
    canWrite: boolean;
    csrfToken: string;
    notice: string | null;
    issues?: Record<string, string[]>;
}>();
const path = '/admin/settings/taxes';
const draft = props.settingsDraft ?? props.settings;
const charges = props.chargeDraft ?? props.settings;
const country = ref(draft.country);
const currency = ref(props.currencyLocked ? props.settings.currency : draft.currency || props.settings.currency);
const priceDisplay = ref(draft.price_display || props.settings.price_display);
const priceMode = ref(props.priceModeLocked ? props.settings.price_mode : draft.price_mode);
const defaultClass = ref(String(draft.default_class_id ?? ''));
const shippingClass = ref(String(charges.shipping_class_id ?? ''));
const paymentClass = ref(String(charges.payment_class_id ?? ''));
const currencyNames = new Intl.DisplayNames('it', { type: 'currency' });
const currencies = props.currencies.map((value) => ({
    value,
    label: value + ' · ' + (currencyNames.of(value) ?? value),
}));
const countries = [{ value: '', label: tr('No country · use the basic rate') }, ...countryOptions(props.countries)];
const classes = [
    { value: '', label: tr('No default class') },
    ...props.classes.map(({ id, name }) => ({ value: String(id), label: name })),
];
const modes = [
    { value: 'inclusive', label: tr('VAT rates included') },
    { value: 'exclusive', label: tr('Price (excluding VAT)') },
];
const error = (field: string) => props.issues?.[field]?.[0];
const stale = error('fiscal_revision');
const readOnly = !props.canWrite || Boolean(stale);
</script>

<template>
    <Head :title="tr('VAT Preferences')" />
    <PageHeader
        :title="tr('VAT Preferences')"
        :description="tr('Country, currency and price mode, with VAT rules on shipments and payments.')"
    >
        <template #nav><TaxNav current="settings" /></template>
    </PageHeader>
    <PageNotices
        :notice="notice"
        :stale="stale"
        :reload-href="path"
        :reload-label="tr('Riapri le preferenze IVA', 'Reopen VAT preferences')"
        :error="
            issues
                ? error('reference') ||
                  tr('Controlla i campi evidenziati e riprova.', 'Check the highlighted fields and try again.')
                : null
        "
    />
    <div class="grid grid-cols-1 gap-6 lg:grid-cols-2">
        <Card :title="tr('Shop and prices')" icon="tag">
            <form method="post" :action="path" class="grid gap-4">
                <input type="hidden" name="_method" value="PUT" />
                <input type="hidden" name="_token" :value="csrfToken" />
                <input type="hidden" name="fiscal_revision" :value="settings.revision" />
                <input type="hidden" name="expected_currency" :value="settings.currency" />
                <input v-if="currencyLocked" type="hidden" name="currency" :value="settings.currency" />
                <input v-if="priceModeLocked" type="hidden" name="price_mode" :value="settings.price_mode" />
                <FormSelect
                    id="fiscal-country"
                    v-model="country"
                    name="country"
                    :label="tr('Country of the store')"
                    :options="countries"
                    :error="error('country')"
                    :disabled="readOnly"
                />
                <FormSelect
                    id="fiscal-currency"
                    v-model="currency"
                    name="currency"
                    :label="tr('Currency')"
                    :options="currencies"
                    :error="error('currency')"
                    :disabled="readOnly || currencyLocked"
                    :hint="currencyLocked ? tr('Contained by products, orders or amounts already saved.') : undefined"
                    required
                />
                <FormSelect
                    id="fiscal-price-mode"
                    v-model="priceMode"
                    name="price_mode"
                    :label="tr('Price insert')"
                    :options="modes"
                    :error="error('price_mode')"
                    :disabled="readOnly || priceModeLocked"
                    :hint="
                        priceModeLocked
                            ? tr('Changing mode requires the conversion of catalogue or print prices already saved.')
                            : undefined
                    "
                    required
                />
                <FormSelect
                    id="price-display"
                    name="price_display"
                    :disabled="readOnly"
                    v-model="priceDisplay"
                    :label="tr('Prices visible in the store')"
                    :options="priceDisplayOptions"
                    :error="error('price_display')"
                    :hint="tr('The saved prices and the total to be paid remain unchanged.')"
                />
                <FormSelect
                    id="fiscal-default-class"
                    v-model="defaultClass"
                    name="default_class_id"
                    :label="tr('VAT class of new products')"
                    :options="classes"
                    :error="error('default_class_id')"
                    :disabled="readOnly"
                />
                <Button v-if="canWrite" type="submit" class="w-fit" :disabled="readOnly">{{
                    tr('Save VAT preferences')
                }}</Button>
            </form>
        </Card>
        <Card :title="tr('Shipments and fees')" icon="card">
            <p class="text-sm text-zinc-600">
                {{ tr('Checkout uses these classes when the method does not specify one.') }}
            </p>
            <form method="post" :action="path + '/charge-classes'" class="grid gap-4">
                <input type="hidden" name="_method" value="PUT" />
                <input type="hidden" name="_token" :value="csrfToken" />
                <input type="hidden" name="fiscal_revision" :value="settings.revision" />
                <FormSelect
                    id="fiscal-shipping-class"
                    v-model="shippingClass"
                    name="shipping_class_id"
                    :label="tr('Shipping VAT class')"
                    :options="classes"
                    :error="error('shipping_class_id')"
                    :disabled="readOnly"
                />
                <FormSelect
                    id="fiscal-payment-class"
                    v-model="paymentClass"
                    name="payment_class_id"
                    :label="tr('VAT class of the commission')"
                    :options="classes"
                    :error="error('payment_class_id')"
                    :disabled="readOnly"
                />
                <Button v-if="canWrite" type="submit" class="w-fit" :disabled="readOnly">{{
                    tr('Save VAT classes')
                }}</Button>
            </form>
        </Card>
    </div>
</template>
