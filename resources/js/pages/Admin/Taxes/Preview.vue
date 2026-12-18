<script setup lang="ts">
import Alert from '../../../components/Alert.vue';
import { Head, Link } from '@inertiajs/vue3';
import PageHeader from '../../../components/PageHeader.vue';
import { ref } from 'vue';

import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import FormInput from '../../../components/FormInput.vue';
import FormSelect from '../../../components/FormSelect.vue';
import { minorMoney } from '../../../types/catalog';
import { countryLabel, countryOptions } from '../../../types/checkout-methods';
import ChargeTable from '../../../components/checkout/ChargeTable.vue';
import TaxNav from './TaxNav.vue';

type Totals = { net: string | number; tax: string | number; gross: string | number };
type Rate = { rate_name: string; basis_points: number; zone_name?: string };
type Destination = { country: string; currency: string; price_mode: string };
type Charge = Totals & Rate;
const props = defineProps<{
    settings: Destination & { default_class_id: number | null };
    classes: { id: number; name: string }[];
    countries: string[];
    maxQuantity: number;
    quoteInput: { class_id: number; amount: string; quantity: number; country: string; preview_product: boolean };
    quote?: Totals & Rate & Destination;
    quoteError?: string;
    chargeInput?: { charge_country: string; shipping: string; payment: string };
    chargeQuote?: Totals & Destination & { shipping: Charge; payment: Charge };
    chargeError?: string;
}>();
const settingsPath = '/admin/settings/taxes';
const path = settingsPath + '/preview';
const destinationLabel = (country: string) => (country ? countryLabel(country) : 'Aliquota base');
const storeDestination = { value: '', label: 'Impostazione del negozio · ' + destinationLabel(props.settings.country) };
const destinations = countryOptions(props.countries);
const productDestinations = [storeDestination, { value: 'BASE', label: 'Aliquota base della classe' }, ...destinations];
const chargeDestinations = [storeDestination, ...destinations];
const classes = [
    { value: '', label: 'Scegli una classe fiscale' },
    ...props.classes.map(({ id, name }) => ({ value: String(id), label: name })),
];
const productCountry = ref(props.quoteInput.country);
const chargeCountry = ref(props.chargeInput?.charge_country ?? '');
const selectedClass = ref(
    String(
        props.quoteInput.preview_product || props.quoteInput.class_id
            ? props.quoteInput.class_id || ''
            : (props.settings.default_class_id ?? ''),
    ),
);
const percent = new Intl.NumberFormat('it', { maximumFractionDigits: 2 });
const amounts = [
    { key: 'net', label: 'Imponibile' },
    { key: 'tax', label: 'IVA' },
    { key: 'gross', label: 'Totale' },
] as const;
const charges = props.chargeQuote
    ? [
          { key: 'shipping', label: 'Spedizione', line: props.chargeQuote.shipping },
          { key: 'payment', label: 'Commissione', line: props.chargeQuote.payment },
      ]
    : [];
const rateLabel = (rate: Rate) =>
    [rate.rate_name, percent.format(rate.basis_points / 100) + '%', rate.zone_name].filter(Boolean).join(' · ');
</script>

<template>
    <Head title="Simulatore IVA" />
    <PageHeader title="Simulatore IVA">
        <template #description
            >Importi in {{ settings.currency }} con IVA
            {{ settings.price_mode === 'inclusive' ? 'inclusa' : 'esclusa' }}.</template
        >
        <template #nav><TaxNav current="preview" /></template>
    </PageHeader>
    <div class="grid grid-cols-1 gap-6 lg:grid-cols-2">
        <Card title="Prodotto" icon="box">
            <form method="get" :action="path" class="grid gap-4">
                <input type="hidden" name="preview_product" value="true" />
                <FormSelect
                    id="preview-class"
                    v-model="selectedClass"
                    name="class_id"
                    label="Classe fiscale"
                    :options="classes"
                    required
                />
                <div class="grid grid-cols-2 gap-3">
                    <FormInput
                        id="preview-unit"
                        name="amount"
                        label="Importo unitario"
                        inputmode="decimal"
                        :value="quoteInput.amount"
                        required
                    />
                    <FormInput
                        id="preview-quantity"
                        name="quantity"
                        label="Quantità"
                        type="number"
                        min="1"
                        :max="maxQuantity"
                        :value="quoteInput.quantity || (quoteInput.preview_product ? '' : 1)"
                        required
                    />
                </div>
                <FormSelect
                    id="preview-country"
                    v-model="productCountry"
                    name="country"
                    label="Paese di destinazione"
                    :options="productDestinations"
                />
                <Button type="submit" class="w-fit" :disabled="classes.length === 1">Calcola IVA prodotto</Button>
            </form>
            <p v-if="classes.length === 1" class="text-sm text-zinc-600">
                <Link :href="settingsPath + '/classes'" class="underline">Configura una classe fiscale attiva</Link>
                per simulare l’IVA di un prodotto.
            </p>
            <Alert v-if="quoteError" tone="error">{{ quoteError }}</Alert>
            <section
                v-if="quote"
                aria-label="Risultato IVA prodotto"
                class="mt-1 grid gap-2 rounded-lg bg-zinc-50 p-4 text-sm"
            >
                <p class="font-semibold">{{ destinationLabel(quote.country) }} · {{ rateLabel(quote) }}</p>
                <dl class="grid gap-2">
                    <div v-for="amount in amounts" :key="amount.key" class="flex justify-between gap-2">
                        <dt>{{ amount.label }}</dt>
                        <dd class="font-semibold tabular-nums">{{ minorMoney(quote[amount.key], quote.currency) }}</dd>
                    </div>
                </dl>
            </section>
        </Card>
        <Card title="Spedizione e pagamento" icon="card">
            <p class="text-sm text-zinc-600">
                Il simulatore usa le classi IVA predefinite per spedizione e commissione.
            </p>
            <form method="get" :action="path" class="grid gap-4">
                <input type="hidden" name="preview_charges" value="true" />
                <div class="grid grid-cols-2 gap-3">
                    <FormInput
                        id="preview-shipping"
                        name="shipping"
                        label="Costo di spedizione"
                        inputmode="decimal"
                        :value="chargeInput?.shipping ?? '0,00'"
                        required
                    />
                    <FormInput
                        id="preview-payment"
                        name="payment"
                        label="Commissione di pagamento"
                        inputmode="decimal"
                        :value="chargeInput?.payment ?? '0,00'"
                        required
                    />
                </div>
                <FormSelect
                    id="preview-charge-country"
                    v-model="chargeCountry"
                    name="charge_country"
                    label="Paese di destinazione"
                    :options="chargeDestinations"
                />
                <Button type="submit" class="w-fit">Calcola IVA sui costi</Button>
            </form>
            <Alert v-if="chargeError" tone="error">{{ chargeError }}</Alert>
            <section
                v-if="chargeQuote"
                aria-label="Risultato IVA spedizione e pagamento"
                class="mt-1 grid gap-2 rounded-lg bg-zinc-50 p-4 text-sm"
            >
                <p class="font-semibold">{{ destinationLabel(chargeQuote.country) }}</p>
                <div class="overflow-x-auto">
                    <ChargeTable
                        :rows="charges"
                        :totals="chargeQuote"
                        :currency="chargeQuote.currency"
                        total-label="Totale costi"
                    >
                        <template #rate="{ line }">{{ line.rate_name ? rateLabel(line) : '' }}</template>
                    </ChargeTable>
                </div>
            </section>
        </Card>
    </div>
</template>
