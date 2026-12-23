<script setup lang="ts">
import { useRegionalFormat } from '../../../composables/regionalFormat';
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import messagesIT from '../../../../translations/ui/adminPanel.json';

import Alert from '../../../components/Alert.vue';
import { priceDisplayOptions } from '../../../types/priceDisplay';
import FormCheckbox from '../../../components/FormCheckbox.vue';
import { useAdminPermissions } from '../../../composables/adminPermissions';
import { Head, router, useForm, usePage } from '@inertiajs/vue3';
import PageNotices from '../../../components/PageNotices.vue';
import PageHeader from '../../../components/PageHeader.vue';
import { computed, ref, watch } from 'vue';

import Badge from '../../../components/Badge.vue';
import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import FormSelect from '../../../components/FormSelect.vue';
import Tabs from '../../../components/Tabs.vue';
import ModelInput from '../../../components/catalog/ModelInput.vue';
import { moneyInput } from '../../../types/catalog';
import Coverage from './Coverage.vue';
import Zones from './Zones.vue';
import type { TaxCoverageRow, TaxZone } from './zones';
import ChargeTable from '../../../components/checkout/ChargeTable.vue';
import TaxNav from './TaxNav.vue';
const formats = useRegionalFormat();

const tr = useInterfaceLanguage(messagesIT);
type Rate = { id: number; name: string; description: string; basis_points: number; active: boolean };
type TaxClass = { id: number; name: string; description: string; rate_id: number; active: boolean };
type Rule = { id: number; country: string; class_id: number; rate_id: number };
type ChargeClasses = { shipping_class_id: number | null; payment_class_id: number | null };
type ChargeInput = { charge_country: string; shipping: string; payment: string; preview_charges: boolean };
type ChargeTotals = { net: number; tax: number; gross: number };
type ChargeLine = ChargeTotals & { class_id: number | null; rate_name: string; basis_points: number };
type ChargeQuote = ChargeTotals & { country: string; shipping: ChargeLine; payment: ChargeLine };
type QuoteInput = { country: string; class_id: number; amount: string; quantity: number };
const props = defineProps<{
    settings: ChargeClasses & {
        country: string;
        currency: string;
        price_mode: string;
        price_display: string;
        default_class_id: number | null;
        revision: number;
    };
    currencies: string[];
    currencyLocked: boolean;
    priceModeLocked: boolean;
    chargeInput?: ChargeInput;
    chargeError?: string;
    chargeQuote?: ChargeQuote;
    rates: Rate[];
    classes: TaxClass[];
    rules: Rule[];
    zones: TaxZone[];
    coverage: TaxCoverageRow[];
    countries: string[];
    quoteInput: QuoteInput;
    quoteError?: string;
    quote?: { country: string; rate_name: string; basis_points: number; net: string; tax: string; gross: string };
}>();

const path = '/admin/catalog/taxes';
const tab = ref(props.chargeInput ? 'charges' : props.quoteInput.class_id ? 'quote' : 'settings');
const tabs = [
    { id: 'settings', label: tr('Settings') },
    { id: 'rates', label: tr('Tax rates') },
    { id: 'classes', label: tr('Tax classes') },
    { id: 'rules', label: tr('Rules by country') },
    { id: 'zones', label: tr('Taxation [3]') },
    { id: 'coverage', label: tr('Tax cover') },
    { id: 'charges', label: tr('Shipments and fees') },
    { id: 'quote', label: tr('Simulator') },
];
const countryNames = new Intl.DisplayNames('it', { type: 'region' });
const destinationLabel = (country: string) => (country ? (countryNames.of(country) ?? country) : tr('Base tax rate'));
const percent = new Intl.NumberFormat('it', { maximumFractionDigits: 2 });
const rateLabel = (rate: Rate) => `${rate.name} · ${percent.format(rate.basis_points / 100)}%`;
const countryOptions = props.countries
    .map((value) => ({ value, label: countryNames.of(value) ?? value }))
    .sort((a, b) => a.label.localeCompare(b.label, 'it'));
const rateOptions = computed(() =>
    props.rates
        .filter((rate) => rate.active)
        .map((rate) => ({
            value: String(rate.id),
            label: rateLabel(rate),
        })),
);
const classOptions = computed(() =>
    props.classes
        .filter((item) => item.active)
        .map(({ id, name }) => ({
            value: String(id),
            label: name,
        })),
);

function settingsSnapshot() {
    const { country, currency, price_mode, price_display, default_class_id, revision } = props.settings;
    return {
        country,
        currency,
        price_mode,
        price_display,
        default_class_id,
        expected_currency: currency,
        fiscal_revision: revision,
    };
}
function chargesSnapshot() {
    const { shipping_class_id, payment_class_id, revision } = props.settings;
    return { shipping_class_id, payment_class_id, fiscal_revision: revision };
}
const settings = useForm(settingsSnapshot());
const currencyNames = new Intl.DisplayNames('it', { type: 'currency' });
const currencyOptions = props.currencies.map((value) => ({ value, label: `${value} · ${currencyNames.of(value)}` }));
const storeCurrency = computed(() => props.settings.currency);
const money = (value: string | number) => formats.money(value, props.settings.currency);
const chargeClasses = useForm(chargesSnapshot());
const charges = ref(
    props.chargeInput ?? { preview_charges: true, charge_country: '', shipping: '0,00', payment: '0,00' },
);
const chargeFields = [
    { field: 'shipping_class_id', label: tr('Shipping VAT class') },
    { field: 'payment_class_id', label: tr('VAT class of the commission') },
] as const;
const chargeRows = computed(() => {
    if (!props.chargeQuote) return [];
    return [
        { label: tr('Shipping [2]'), line: props.chargeQuote.shipping },
        { label: tr('Payment Commission'), line: props.chargeQuote.payment },
    ];
});
const rate = useForm({
    name: '',
    description: '',
    percentage: '',
    active: true,
    fiscal_revision: props.settings.revision,
});
const taxClass = useForm({
    name: '',
    description: '',
    rate_id: 0,
    active: true,
    fiscal_revision: props.settings.revision,
});
const rule = useForm({ country: '', class_id: 0, rate_id: 0, fiscal_revision: props.settings.revision });
const removal = useForm<{ reference?: string; fiscal_revision: number }>({ fiscal_revision: props.settings.revision });
const preview = ref({ ...props.quoteInput, quantity: props.quoteInput.quantity || 1 });
const rateID = ref<number>();
const classID = ref<number>();
const blank = { label: tr('Select'), value: '' };
const zoneEditor = ref<InstanceType<typeof Zones>>();

function openZone(zone: TaxZone) {
    tab.value = 'zones';
    zoneEditor.value?.open(zone);
}

function editRate(item?: Rate) {
    rate.clearErrors();
    removal.clearErrors();
    rateID.value = item?.id;
    rate.defaults({
        name: item?.name ?? '',
        description: item?.description ?? '',
        percentage: item ? moneyInput(item.basis_points) : '',
        active: item?.active ?? true,
        fiscal_revision: props.settings.revision,
    }).reset();
}

function editClass(item?: TaxClass) {
    taxClass.clearErrors();
    removal.clearErrors();
    classID.value = item?.id;
    taxClass
        .defaults({
            name: item?.name ?? '',
            description: item?.description ?? '',
            rate_id: item?.rate_id ?? 0,
            active: item?.active ?? true,
            fiscal_revision: props.settings.revision,
        })
        .reset();
}

function resetSettings() {
    settings.defaults(settingsSnapshot()).reset();
}
function resetCharges() {
    chargeClasses.defaults(chargesSnapshot()).reset();
}
function resetRuleRevision() {
    rule.defaults('fiscal_revision', props.settings.revision).reset('fiscal_revision');
}
watch(
    () => props.settings.revision,
    () => {
        if (!settings.isDirty && !settings.processing) resetSettings();
        if (!chargeClasses.isDirty && !chargeClasses.processing) resetCharges();
        if (!rate.isDirty && !rate.processing) editRate(props.rates.find((item) => item.id === rateID.value));
        if (!taxClass.isDirty && !taxClass.processing)
            editClass(props.classes.find((item) => item.id === classID.value));
        if (!rule.isDirty && !rule.processing) resetRuleRevision();
    },
);

function saveRate() {
    const options = { preserveScroll: true, onSuccess: () => editRate() };
    if (rateID.value) rate.put(`${path}/rates/${rateID.value}`, options);
    else rate.post(`${path}/rates`, options);
}
function saveClass() {
    const options = { preserveScroll: true, onSuccess: () => editClass() };
    if (classID.value) taxClass.put(`${path}/classes/${classID.value}`, options);
    else taxClass.post(`${path}/classes`, options);
}
function remove(kind: 'rates' | 'classes' | 'rules', id: number) {
    if (!window.confirm(tr('Eliminate this tax item?'))) return;
    removal.fiscal_revision = props.settings.revision;
    removal.delete(`${path}/${kind}/${id}`, {
        preserveScroll: true,
        onSuccess: () => {
            if (kind === 'rates' && rateID.value === id) editRate();
            if (kind === 'classes' && classID.value === id) editClass();
        },
    });
}
const allowed = useAdminPermissions();
const canWrite = () => allowed('taxes.write');
const page = usePage();
</script>

<template>
    <Head :title="tr('Taxes')" />
    <PageHeader
        :title="tr('Taxes')"
        :description="tr('Overview of rates, classes and tax areas applied at prices and costs.')"
    >
        <template #nav><TaxNav current="overview" /></template>
    </PageHeader>
    <PageNotices
        :stale="page.props.errors?.fiscal_revision"
        :reload-href="path"
        :reload-label="tr('Ricarica configurazione', 'Reload configuration')"
    />
    <Tabs v-model="tab" :label="tr('Taxation [2]')" :items="tabs" @update:model-value="removal.clearErrors()">
        <template #panel-settings>
            <Card :title="tr('Prices and VAT settings')" icon="tag">
                <form
                    class="grid max-w-xl gap-4"
                    @submit.prevent="
                        settings.put(path + '/settings', { preserveScroll: true, onSuccess: resetSettings })
                    "
                >
                    <FormSelect
                        id="store-currency"
                        v-model="settings.currency"
                        :label="tr('Shop currency')"
                        :options="currencyOptions"
                        :disabled="currencyLocked"
                        :hint="
                            currencyLocked ? tr('Contained by products, orders or amounts already saved.') : undefined
                        "
                        :error="settings.errors.currency"
                    />
                    <FormSelect
                        id="tax-mode"
                        :disabled="priceModeLocked"
                        v-model="settings.price_mode"
                        :label="tr('Price insert')"
                        :options="[
                            { value: 'inclusive', label: tr('IVA inclusa', 'Including VAT') },
                            { value: 'exclusive', label: tr('IVA esclusa', 'Excluding VAT') },
                        ]"
                        :error="settings.errors.price_mode"
                    />
                    <FormSelect
                        id="price-display"
                        v-model="settings.price_display"
                        :label="tr('Prices visible in the store')"
                        :options="priceDisplayOptions"
                        :error="settings.errors.price_display"
                        :hint="tr('The saved prices and the total to be paid remain unchanged.')"
                    />
                    <FormSelect
                        id="base-country"
                        v-model="settings.country"
                        :label="tr('Default country')"
                        :options="[
                            {
                                value: '',
                                label: tr('Nessun paese · usa l’aliquota base', 'No country · use the base rate'),
                            },
                            ...countryOptions,
                        ]"
                        :error="settings.errors.country"
                    />
                    <FormSelect
                        id="default-class"
                        :label="tr('Tax class of new products')"
                        :model-value="String(settings.default_class_id ?? '')"
                        :options="[{ value: '', label: tr('Nessuna', 'No selection') }, ...classOptions]"
                        :error="settings.errors.default_class_id"
                        @update:model-value="settings.default_class_id = Number($event) || null"
                    />
                    <Button
                        v-if="canWrite()"
                        type="submit"
                        class="justify-self-start"
                        :disabled="settings.processing"
                        >{{ tr('Save Settings') }}</Button
                    >
                </form>
            </Card>
        </template>

        <template #panel-rates>
            <div class="grid items-start gap-4 lg:grid-cols-[minmax(0,1.3fr)_minmax(0,1fr)]">
                <Card :title="tr('Tax rates')" icon="tag">
                    <p v-if="!rates.length" class="text-sm text-zinc-600">{{ tr('No rate.') }}</p>
                    <ul class="divide-y divide-zinc-100">
                        <li
                            v-for="item in rates"
                            :key="item.id"
                            class="flex flex-wrap items-center justify-between gap-2 py-2 text-sm"
                        >
                            <span
                                >{{ rateLabel(item) }}
                                <Badge v-if="!item.active" variant="sabbia">{{ tr('Disabled [2]') }}</Badge></span
                            >
                            <div class="flex gap-2">
                                <Button v-if="canWrite()" size="sm" variant="secondary" @click="editRate(item)">{{
                                    tr('Edit')
                                }}</Button>
                                <Button
                                    v-if="canWrite()"
                                    variant="danger-text"
                                    :disabled="removal.processing"
                                    @click="remove('rates', item.id)"
                                    >{{ tr('Delete') }}</Button
                                >
                            </div>
                        </li>
                    </ul>
                    <Alert v-if="removal.errors.reference" tone="error">
                        {{ removal.errors.reference }}
                    </Alert>
                </Card>
                <Card :title="rateID ? tr('Change rate') : tr('New rate')" icon="tag">
                    <form class="grid gap-3" @submit.prevent="saveRate">
                        <ModelInput
                            id="rate-name"
                            v-model="rate.name"
                            :label="tr('Name')"
                            :error="rate.errors.name"
                            maxlength="80"
                            required
                        />
                        <ModelInput
                            id="rate-percent"
                            v-model="rate.percentage"
                            :label="tr('Percentage VAT')"
                            inputmode="decimal"
                            :error="rate.errors.percentage"
                            required
                        />
                        <ModelInput
                            id="rate-description"
                            v-model="rate.description"
                            :label="tr('Description')"
                            :error="rate.errors.description"
                            maxlength="500"
                        />
                        <label class="flex items-center gap-2 text-sm"
                            ><FormCheckbox v-model="rate.active" /> {{ tr('Enable') }}</label
                        >
                        <Alert v-if="rate.errors.active" tone="error">
                            {{ rate.errors.active }}
                        </Alert>
                        <div class="flex flex-wrap gap-2">
                            <Button v-if="canWrite()" type="submit" :disabled="rate.processing">{{
                                tr('Save rate')
                            }}</Button>
                            <Button v-if="rateID" variant="secondary" @click="editRate()">{{ tr('Cancel') }}</Button>
                        </div>
                    </form>
                </Card>
            </div>
        </template>

        <template #panel-classes>
            <div class="grid items-start gap-4 lg:grid-cols-[minmax(0,1.3fr)_minmax(0,1fr)]">
                <Card :title="tr('Tax classes')" icon="tag">
                    <p v-if="!classes.length" class="text-sm text-zinc-600">{{ tr('No tax class.') }}</p>
                    <ul class="divide-y divide-zinc-100">
                        <li
                            v-for="item in classes"
                            :key="item.id"
                            class="flex flex-wrap items-center justify-between gap-2 py-2 text-sm"
                        >
                            <div>
                                <p class="font-medium">
                                    {{ item.name }}
                                    <Badge v-if="!item.active" variant="sabbia">{{ tr('Disabled [2]') }}</Badge>
                                </p>
                                <p class="text-zinc-600">{{ rates.find((rate) => rate.id === item.rate_id)?.name }}</p>
                            </div>
                            <div class="flex gap-2">
                                <Button v-if="canWrite()" size="sm" variant="secondary" @click="editClass(item)">{{
                                    tr('Edit')
                                }}</Button>
                                <Button
                                    v-if="canWrite()"
                                    variant="danger-text"
                                    :disabled="removal.processing"
                                    @click="remove('classes', item.id)"
                                    >{{ tr('Delete') }}</Button
                                >
                            </div>
                        </li>
                    </ul>
                    <Alert v-if="removal.errors.reference" tone="error">
                        {{ removal.errors.reference }}
                    </Alert>
                </Card>
                <Card :title="classID ? tr('Edit class') : tr('New class')" icon="tag">
                    <form class="grid gap-3" @submit.prevent="saveClass">
                        <ModelInput
                            id="class-name"
                            v-model="taxClass.name"
                            :label="tr('Name')"
                            :error="taxClass.errors.name"
                            maxlength="80"
                            required
                        />
                        <ModelInput
                            id="class-description"
                            v-model="taxClass.description"
                            :label="tr('Description')"
                            :error="taxClass.errors.description"
                            maxlength="1000"
                        />
                        <FormSelect
                            id="class-rate"
                            :label="tr('Basic rate')"
                            :options="[
                                blank,
                                ...rates
                                    .filter((item) => item.active || !taxClass.active)
                                    .map((item) => ({ value: String(item.id), label: rateLabel(item) })),
                            ]"
                            :model-value="String(taxClass.rate_id || '')"
                            :error="taxClass.errors.rate_id"
                            required
                            @update:model-value="taxClass.rate_id = Number($event)"
                        />
                        <label class="flex items-center gap-2 text-sm"
                            ><FormCheckbox v-model="taxClass.active" /> {{ tr('Enable') }}</label
                        >
                        <Alert v-if="taxClass.errors.active" tone="error">
                            {{ taxClass.errors.active }}
                        </Alert>
                        <div class="flex flex-wrap gap-2">
                            <Button v-if="canWrite()" type="submit" :disabled="taxClass.processing">{{
                                tr('Save class')
                            }}</Button>
                            <Button v-if="classID" variant="secondary" @click="editClass()">{{ tr('Cancel') }}</Button>
                        </div>
                    </form>
                </Card>
            </div>
        </template>

        <template #panel-rules>
            <div class="grid items-start gap-4 lg:grid-cols-[minmax(0,1.3fr)_minmax(0,1fr)]">
                <Card :title="tr('Rules by country')" icon="tag">
                    <p class="text-sm text-zinc-600">
                        {{
                            tr(
                                'The rule by country has precedence over that of the area. In the absence of both the basic rate of the class applies.',
                            )
                        }}
                    </p>
                    <ul class="divide-y divide-zinc-100">
                        <li
                            v-for="item in rules"
                            :key="item.id"
                            class="flex flex-wrap items-center justify-between gap-2 py-2 text-sm"
                        >
                            <div>
                                <p class="font-medium">
                                    {{ countryNames.of(item.country) }} ·
                                    {{ classes.find((row) => row.id === item.class_id)?.name }}
                                </p>
                                <p class="text-zinc-600">{{ rates.find((row) => row.id === item.rate_id)?.name }}</p>
                            </div>
                            <Button
                                v-if="canWrite()"
                                variant="danger-text"
                                :disabled="removal.processing"
                                @click="remove('rules', item.id)"
                                >{{ tr('Delete') }}</Button
                            >
                        </li>
                    </ul>
                    <Alert v-if="removal.errors.reference" tone="error">
                        {{ removal.errors.reference }}
                    </Alert>
                </Card>
                <Card :title="tr('Save rule')" icon="tag">
                    <form
                        class="grid gap-3"
                        @submit.prevent="
                            rule.post(path + '/rules', { preserveScroll: true, onSuccess: resetRuleRevision })
                        "
                    >
                        <FormSelect
                            id="rule-country"
                            v-model="rule.country"
                            :label="tr('Country')"
                            :options="[blank, ...countryOptions]"
                            :error="rule.errors.country"
                            required
                        />
                        <FormSelect
                            id="rule-class"
                            :label="tr('Tax class')"
                            :options="[blank, ...classOptions]"
                            :model-value="String(rule.class_id || '')"
                            :error="rule.errors.class_id"
                            required
                            @update:model-value="rule.class_id = Number($event)"
                        />
                        <FormSelect
                            id="rule-rate"
                            :label="tr('Tax rate')"
                            :options="[blank, ...rateOptions]"
                            :model-value="String(rule.rate_id || '')"
                            :error="rule.errors.rate_id"
                            required
                            @update:model-value="rule.rate_id = Number($event)"
                        />
                        <Button
                            v-if="canWrite()"
                            type="submit"
                            class="justify-self-start"
                            :disabled="rule.processing"
                            >{{ tr('Save rule') }}</Button
                        >
                    </form>
                </Card>
            </div>
        </template>

        <template #panel-zones>
            <Zones
                ref="zoneEditor"
                :path="path"
                :zones="zones"
                :fiscal-revision="props.settings.revision"
                :country-options="countryOptions"
                :class-options="classOptions"
                :rate-options="rateOptions"
            />
        </template>

        <template #panel-coverage>
            <Coverage :coverage="coverage" :zones="zones" :country-options="countryOptions" @edit="openZone" />
        </template>

        <template #panel-charges>
            <div class="grid items-start gap-4 lg:grid-cols-[minmax(0,1fr)_minmax(0,1.4fr)]">
                <Card :title="tr('Predefined tax classes')" icon="tag">
                    <form
                        class="grid gap-4"
                        @submit.prevent="
                            chargeClasses.put(path + '/charge-classes', {
                                preserveScroll: true,
                                onSuccess: resetCharges,
                            })
                        "
                    >
                        <FormSelect
                            v-for="{ field, label } in chargeFields"
                            :key="field"
                            :id="field"
                            :label="label"
                            :model-value="String(chargeClasses[field] ?? '')"
                            :options="[{ value: '', label: tr('Nessuna', 'No selection') }, ...classOptions]"
                            :error="chargeClasses.errors[field]"
                            @update:model-value="chargeClasses[field] = Number($event) || null"
                        />
                        <p class="text-sm text-zinc-600">
                            {{
                                tr(
                                    'For a positive cost, you need a tax class. To apply zero VAT, assign a class with a rate of 0%.',
                                )
                            }}
                        </p>
                        <Button
                            v-if="canWrite()"
                            type="submit"
                            class="justify-self-start"
                            :disabled="chargeClasses.processing"
                            >{{ tr('Save classes') }}</Button
                        >
                    </form>
                </Card>
                <Card :title="tr('Accessories cost simulator')" icon="sliders">
                    <form
                        class="grid gap-3 sm:grid-cols-2"
                        @submit.prevent="router.get(path, charges, { preserveScroll: true })"
                    >
                        <ModelInput
                            id="charge-shipping"
                            v-model="charges.shipping"
                            :label="tr('Spedizione (:a)', 'Shipping (:a)', { a: storeCurrency })"
                            inputmode="decimal"
                            required
                        />
                        <ModelInput
                            id="charge-payment"
                            v-model="charges.payment"
                            :label="tr('Commissione di pagamento (:a)', 'Payment fee (:a)', { a: storeCurrency })"
                            inputmode="decimal"
                            required
                        />
                        <FormSelect
                            id="charge-country"
                            v-model="charges.charge_country"
                            :label="tr('Country')"
                            :options="[
                                { value: '', label: tr('Paese predefinito', 'Default country') },
                                ...countryOptions,
                            ]"
                        />
                        <Button type="submit" class="self-end justify-self-start">{{ tr('Calculate costs') }}</Button>
                    </form>
                    <Alert v-if="chargeError" tone="error">{{ chargeError }}</Alert>
                    <div v-if="chargeQuote" aria-live="polite" class="grid gap-2 text-sm">
                        <p>{{ destinationLabel(chargeQuote.country) }}</p>
                        <div class="overflow-x-auto">
                            <ChargeTable
                                :rows="chargeRows"
                                :totals="chargeQuote"
                                :currency="settings.currency"
                                :total-label="tr('Totale', 'Total')"
                            >
                                <template #rate="{ line }">{{
                                    line.class_id ? percent.format(line.basis_points / 100) + '%' : ''
                                }}</template>
                            </ChargeTable>
                        </div>
                    </div>
                </Card>
            </div>
        </template>

        <template #panel-quote>
            <Card :title="tr('VAT simulator')" icon="sliders">
                <form
                    class="grid max-w-2xl gap-3 sm:grid-cols-2"
                    @submit.prevent="router.get(path, preview, { preserveScroll: true })"
                >
                    <ModelInput
                        id="quote-amount"
                        v-model="preview.amount"
                        :label="tr('Importo unitario (:a)', 'Unit amount (:a)', { a: storeCurrency })"
                        inputmode="decimal"
                        required
                    />
                    <ModelInput
                        id="quote-quantity"
                        v-model="preview.quantity"
                        :label="tr('Quantity')"
                        type="number"
                        min="1"
                        max="999999"
                        required
                    />
                    <FormSelect
                        id="quote-class"
                        :label="tr('Tax class')"
                        :options="[blank, ...classOptions]"
                        :model-value="String(preview.class_id || '')"
                        required
                        @update:model-value="preview.class_id = Number($event)"
                    />
                    <FormSelect
                        id="quote-country"
                        v-model="preview.country"
                        :label="tr('Country')"
                        :options="[
                            { value: '', label: tr('Paese predefinito', 'Default country') },
                            { value: 'BASE', label: tr('Aliquota base della classe', 'Base rate of the class') },
                            ...countryOptions,
                        ]"
                    />
                    <Button type="submit" class="justify-self-start">{{ tr('VAT calculation') }}</Button>
                </form>
                <Alert v-if="quoteError" tone="error">{{ quoteError }}</Alert>
                <div v-if="quote" class="grid gap-2 border-t border-zinc-200 pt-4 text-sm" role="status">
                    <p>
                        {{ destinationLabel(quote.country) }} · {{ quote.rate_name }} ·
                        {{ percent.format(quote.basis_points / 100) }}%
                    </p>
                    <dl class="grid grid-cols-3 gap-3">
                        <div>
                            <dt>{{ tr('Taxable amount') }}</dt>
                            <dd class="font-semibold">{{ money(quote.net) }}</dd>
                        </div>
                        <div>
                            <dt>{{ tr('IVA', 'VAT amount') }}</dt>
                            <dd class="font-semibold">{{ money(quote.tax) }}</dd>
                        </div>
                        <div>
                            <dt>{{ tr('Total [2]') }}</dt>
                            <dd class="font-semibold">{{ money(quote.gross) }}</dd>
                        </div>
                    </dl>
                </div>
            </Card>
        </template>
    </Tabs>
</template>
