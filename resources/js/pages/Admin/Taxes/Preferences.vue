<script setup lang="ts">
import { priceDisplayOptions } from '../../../types/priceDisplay';
import { Head, Link } from '@inertiajs/vue3';
import { ref } from 'vue';

import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import FormSelect from '../../../components/FormSelect.vue';
import { countryOptions } from '../../../types/checkout-methods';
import TaxNav from './TaxNav.vue';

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
defineOptions({ layout: { title: 'Preferenze IVA' } });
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
const countries = [{ value: '', label: 'Nessun paese · usa l’aliquota base' }, ...countryOptions(props.countries)];
const classes = [
    { value: '', label: 'Nessuna classe predefinita' },
    ...props.classes.map(({ id, name }) => ({ value: String(id), label: name })),
];
const modes = [
    { value: 'inclusive', label: 'Prezzi IVA inclusa' },
    { value: 'exclusive', label: 'Prezzi IVA esclusa' },
];
const error = (field: string) => props.issues?.[field]?.[0];
const stale = error('fiscal_revision');
const readOnly = !props.canWrite || Boolean(stale);
</script>

<template>
    <Head title="Preferenze IVA" />
    <TaxNav current="settings" />
    <p v-if="notice" role="status" class="rounded-lg border border-emerald-200 bg-emerald-50 p-3 text-emerald-900">
        {{ notice }}
    </p>
    <div
        v-if="stale"
        role="alert"
        class="grid gap-2 rounded-lg border border-red-200 bg-red-50 p-3 text-sm text-red-900"
    >
        <p>{{ stale }}</p>
        <Link :href="path" class="w-fit font-semibold underline">Riapri le preferenze IVA</Link>
    </div>
    <p v-else-if="issues" role="alert" class="text-sm text-red-700">
        {{ error('reference') || 'Controlla i campi evidenziati e riprova.' }}
    </p>
    <div class="grid grid-cols-1 gap-6 lg:grid-cols-2">
        <Card title="Negozio e prezzi">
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
                    label="Paese del negozio"
                    :options="countries"
                    :error="error('country')"
                    :disabled="readOnly"
                />
                <FormSelect
                    id="fiscal-currency"
                    v-model="currency"
                    name="currency"
                    label="Valuta"
                    :options="currencies"
                    :error="error('currency')"
                    :disabled="readOnly || currencyLocked"
                    :hint="currencyLocked ? 'Vincolata da prodotti, ordini o importi già salvati.' : undefined"
                    required
                />
                <FormSelect
                    id="fiscal-price-mode"
                    v-model="priceMode"
                    name="price_mode"
                    label="Inserimento prezzi"
                    :options="modes"
                    :error="error('price_mode')"
                    :disabled="readOnly || priceModeLocked"
                    :hint="
                        priceModeLocked
                            ? 'Cambiare modalità richiede la conversione dei prezzi di catalogo o di stampa già salvati.'
                            : undefined
                    "
                    required
                />
                <FormSelect
                    id="price-display"
                    name="price_display"
                    :disabled="readOnly"
                    v-model="priceDisplay"
                    label="Prezzi visibili nel negozio"
                    :options="priceDisplayOptions"
                    :error="error('price_display')"
                    hint="Cambia solo la visualizzazione. I prezzi salvati e il totale da pagare restano invariati."
                />
                <FormSelect
                    id="fiscal-default-class"
                    v-model="defaultClass"
                    name="default_class_id"
                    label="Classe IVA dei nuovi prodotti"
                    :options="classes"
                    :error="error('default_class_id')"
                    :disabled="readOnly"
                />
                <Button v-if="canWrite" type="submit" class="w-fit" :disabled="readOnly">Salva preferenze IVA</Button>
            </form>
        </Card>
        <Card title="Spedizioni e commissioni">
            <p class="text-sm text-zinc-600">Il checkout usa queste classi quando il metodo non ne specifica una.</p>
            <form method="post" :action="path + '/charge-classes'" class="grid gap-4">
                <input type="hidden" name="_method" value="PUT" />
                <input type="hidden" name="_token" :value="csrfToken" />
                <input type="hidden" name="fiscal_revision" :value="settings.revision" />
                <FormSelect
                    id="fiscal-shipping-class"
                    v-model="shippingClass"
                    name="shipping_class_id"
                    label="Classe IVA della spedizione"
                    :options="classes"
                    :error="error('shipping_class_id')"
                    :disabled="readOnly"
                />
                <FormSelect
                    id="fiscal-payment-class"
                    v-model="paymentClass"
                    name="payment_class_id"
                    label="Classe IVA della commissione"
                    :options="classes"
                    :error="error('payment_class_id')"
                    :disabled="readOnly"
                />
                <Button v-if="canWrite" type="submit" class="w-fit" :disabled="readOnly">Salva classi IVA</Button>
            </form>
        </Card>
    </div>
</template>
