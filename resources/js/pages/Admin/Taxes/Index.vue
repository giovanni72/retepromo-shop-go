<script setup lang="ts">
import { useAdminPermissions } from '../../../composables/adminPermissions';
import { Head, Link, router, setLayoutProps, useForm, usePage } from '@inertiajs/vue3';
import { computed, ref, watch } from 'vue';

import Badge from '../../../components/Badge.vue';
import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import FormSelect from '../../../components/FormSelect.vue';
import Tabs from '../../../components/Tabs.vue';
import ModelInput from '../../../components/catalog/ModelInput.vue';
import { minorMoney, moneyInput } from '../../../types/catalog';
import Coverage from './Coverage.vue';
import Zones from './Zones.vue';
import type { TaxCoverageRow, TaxZone } from './zones';
import TaxNav from './TaxNav.vue';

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
setLayoutProps({ title: 'Fiscalità' });

const path = '/admin/catalog/taxes';
const tab = ref(props.chargeInput ? 'charges' : props.quoteInput.class_id ? 'quote' : 'settings');
const tabs = [
    { id: 'settings', label: 'Impostazioni' },
    { id: 'rates', label: 'Aliquote' },
    { id: 'classes', label: 'Classi fiscali' },
    { id: 'rules', label: 'Regole per paese' },
    { id: 'zones', label: 'Zone fiscali' },
    { id: 'coverage', label: 'Copertura fiscale' },
    { id: 'charges', label: 'Spedizioni e commissioni' },
    { id: 'quote', label: 'Simulatore' },
];
const countryNames = new Intl.DisplayNames('it', { type: 'region' });
const destinationLabel = (country: string) => (country ? (countryNames.of(country) ?? country) : 'Aliquota base');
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
    const { country, currency, price_mode, default_class_id, revision } = props.settings;
    return { country, currency, price_mode, default_class_id, expected_currency: currency, fiscal_revision: revision };
}
function chargesSnapshot() {
    const { shipping_class_id, payment_class_id, revision } = props.settings;
    return { shipping_class_id, payment_class_id, fiscal_revision: revision };
}
const settings = useForm(settingsSnapshot());
const currencyNames = new Intl.DisplayNames('it', { type: 'currency' });
const currencyOptions = props.currencies.map((value) => ({ value, label: `${value} · ${currencyNames.of(value)}` }));
const storeCurrency = computed(() => props.settings.currency);
const money = (value: string | number) => minorMoney(value, props.settings.currency);
const chargeClasses = useForm(chargesSnapshot());
const charges = ref(
    props.chargeInput ?? { preview_charges: true, charge_country: '', shipping: '0,00', payment: '0,00' },
);
const chargeFields = [
    { field: 'shipping_class_id', label: 'Classe IVA della spedizione' },
    { field: 'payment_class_id', label: 'Classe IVA della commissione' },
] as const;
const chargeRows = computed(() => {
    if (!props.chargeQuote) return [];
    return [
        { label: 'Spedizione', line: props.chargeQuote.shipping },
        { label: 'Commissione di pagamento', line: props.chargeQuote.payment },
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
const blank = { label: 'Seleziona', value: '' };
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
    if (!window.confirm('Eliminare questa voce fiscale?')) return;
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
    <Head title="Fiscalità" />
    <TaxNav current="overview" />
    <div
        v-if="page.props.errors?.fiscal_revision"
        role="alert"
        class="rounded-lg border border-red-200 bg-red-50 p-4 text-sm text-red-900"
    >
        <p>{{ page.props.errors.fiscal_revision }}</p>
        <Link :href="path" class="mt-2 inline-block font-semibold underline">Ricarica configurazione</Link>
    </div>
    <Tabs v-model="tab" label="Sezioni fiscalità" :items="tabs" @update:model-value="removal.clearErrors()">
        <template #panel-settings>
            <Card title="Impostazioni prezzi e IVA">
                <form
                    class="grid max-w-xl gap-4"
                    @submit.prevent="
                        settings.put(path + '/settings', { preserveScroll: true, onSuccess: resetSettings })
                    "
                >
                    <FormSelect
                        id="store-currency"
                        v-model="settings.currency"
                        label="Valuta del negozio"
                        :options="currencyOptions"
                        :disabled="currencyLocked"
                        :hint="currencyLocked ? 'Vincolata da prodotti, ordini o importi già salvati.' : undefined"
                        :error="settings.errors.currency"
                    />
                    <FormSelect
                        id="tax-mode"
                        :disabled="priceModeLocked"
                        v-model="settings.price_mode"
                        label="Prezzi di catalogo"
                        :options="[
                            { value: 'inclusive', label: 'IVA inclusa' },
                            { value: 'exclusive', label: 'IVA esclusa' },
                        ]"
                        :error="settings.errors.price_mode"
                    />
                    <FormSelect
                        id="base-country"
                        v-model="settings.country"
                        label="Paese predefinito"
                        :options="[{ value: '', label: 'Nessun paese · usa l’aliquota base' }, ...countryOptions]"
                        :error="settings.errors.country"
                    />
                    <FormSelect
                        id="default-class"
                        label="Classe fiscale dei nuovi prodotti"
                        :model-value="String(settings.default_class_id ?? '')"
                        :options="[{ value: '', label: 'Nessuna' }, ...classOptions]"
                        :error="settings.errors.default_class_id"
                        @update:model-value="settings.default_class_id = Number($event) || null"
                    />
                    <Button v-if="canWrite()" type="submit" class="justify-self-start" :disabled="settings.processing"
                        >Salva impostazioni</Button
                    >
                </form>
            </Card>
        </template>

        <template #panel-rates>
            <div class="grid items-start gap-4 lg:grid-cols-[minmax(0,1.3fr)_minmax(0,1fr)]">
                <Card title="Aliquote">
                    <p v-if="!rates.length" class="text-sm text-zinc-600">Nessuna aliquota.</p>
                    <ul class="divide-y divide-zinc-100">
                        <li
                            v-for="item in rates"
                            :key="item.id"
                            class="flex flex-wrap items-center justify-between gap-2 py-2 text-sm"
                        >
                            <span
                                >{{ rateLabel(item) }}
                                <Badge v-if="!item.active" variant="sabbia">Disattivata</Badge></span
                            >
                            <div class="flex gap-2">
                                <Button v-if="canWrite()" size="sm" variant="sabbia" @click="editRate(item)"
                                    >Modifica</Button
                                >
                                <Button
                                    v-if="canWrite()"
                                    size="sm"
                                    variant="sabbia"
                                    :disabled="removal.processing"
                                    @click="remove('rates', item.id)"
                                    >Elimina</Button
                                >
                            </div>
                        </li>
                    </ul>
                    <p v-if="removal.errors.reference" role="alert" class="text-sm text-red-700">
                        {{ removal.errors.reference }}
                    </p>
                </Card>
                <Card :title="rateID ? 'Modifica aliquota' : 'Nuova aliquota'">
                    <form class="grid gap-3" @submit.prevent="saveRate">
                        <ModelInput
                            id="rate-name"
                            v-model="rate.name"
                            label="Nome"
                            :error="rate.errors.name"
                            maxlength="80"
                            required
                        />
                        <ModelInput
                            id="rate-percent"
                            v-model="rate.percentage"
                            label="Percentuale IVA"
                            inputmode="decimal"
                            :error="rate.errors.percentage"
                            required
                        />
                        <ModelInput
                            id="rate-description"
                            v-model="rate.description"
                            label="Descrizione"
                            :error="rate.errors.description"
                            maxlength="500"
                        />
                        <label class="flex items-center gap-2 text-sm"
                            ><input v-model="rate.active" type="checkbox" class="accent-brand-800" /> Attiva</label
                        >
                        <p v-if="rate.errors.active" role="alert" class="text-sm text-red-700">
                            {{ rate.errors.active }}
                        </p>
                        <div class="flex flex-wrap gap-2">
                            <Button v-if="canWrite()" type="submit" :disabled="rate.processing">Salva aliquota</Button>
                            <Button v-if="rateID" variant="sabbia" @click="editRate()">Annulla</Button>
                        </div>
                    </form>
                </Card>
            </div>
        </template>

        <template #panel-classes>
            <div class="grid items-start gap-4 lg:grid-cols-[minmax(0,1.3fr)_minmax(0,1fr)]">
                <Card title="Classi fiscali">
                    <p v-if="!classes.length" class="text-sm text-zinc-600">Nessuna classe fiscale.</p>
                    <ul class="divide-y divide-zinc-100">
                        <li
                            v-for="item in classes"
                            :key="item.id"
                            class="flex flex-wrap items-center justify-between gap-2 py-2 text-sm"
                        >
                            <div>
                                <p class="font-medium">
                                    {{ item.name }} <Badge v-if="!item.active" variant="sabbia">Disattivata</Badge>
                                </p>
                                <p class="text-zinc-600">{{ rates.find((rate) => rate.id === item.rate_id)?.name }}</p>
                            </div>
                            <div class="flex gap-2">
                                <Button v-if="canWrite()" size="sm" variant="sabbia" @click="editClass(item)"
                                    >Modifica</Button
                                >
                                <Button
                                    v-if="canWrite()"
                                    size="sm"
                                    variant="sabbia"
                                    :disabled="removal.processing"
                                    @click="remove('classes', item.id)"
                                    >Elimina</Button
                                >
                            </div>
                        </li>
                    </ul>
                    <p v-if="removal.errors.reference" role="alert" class="text-sm text-red-700">
                        {{ removal.errors.reference }}
                    </p>
                </Card>
                <Card :title="classID ? 'Modifica classe' : 'Nuova classe'">
                    <form class="grid gap-3" @submit.prevent="saveClass">
                        <ModelInput
                            id="class-name"
                            v-model="taxClass.name"
                            label="Nome"
                            :error="taxClass.errors.name"
                            maxlength="80"
                            required
                        />
                        <ModelInput
                            id="class-description"
                            v-model="taxClass.description"
                            label="Descrizione"
                            :error="taxClass.errors.description"
                            maxlength="1000"
                        />
                        <FormSelect
                            id="class-rate"
                            label="Aliquota di base"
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
                            ><input v-model="taxClass.active" type="checkbox" class="accent-brand-800" /> Attiva</label
                        >
                        <p v-if="taxClass.errors.active" role="alert" class="text-sm text-red-700">
                            {{ taxClass.errors.active }}
                        </p>
                        <div class="flex flex-wrap gap-2">
                            <Button v-if="canWrite()" type="submit" :disabled="taxClass.processing"
                                >Salva classe</Button
                            >
                            <Button v-if="classID" variant="sabbia" @click="editClass()">Annulla</Button>
                        </div>
                    </form>
                </Card>
            </div>
        </template>

        <template #panel-rules>
            <div class="grid items-start gap-4 lg:grid-cols-[minmax(0,1.3fr)_minmax(0,1fr)]">
                <Card title="Regole per paese">
                    <p class="text-sm text-zinc-600">
                        La regola per paese ha precedenza su quella della zona. In assenza di entrambe si applica
                        l’aliquota base della classe.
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
                                size="sm"
                                variant="sabbia"
                                :disabled="removal.processing"
                                @click="remove('rules', item.id)"
                                >Elimina</Button
                            >
                        </li>
                    </ul>
                    <p v-if="removal.errors.reference" role="alert" class="text-sm text-red-700">
                        {{ removal.errors.reference }}
                    </p>
                </Card>
                <Card title="Salva regola">
                    <form
                        class="grid gap-3"
                        @submit.prevent="
                            rule.post(path + '/rules', { preserveScroll: true, onSuccess: resetRuleRevision })
                        "
                    >
                        <FormSelect
                            id="rule-country"
                            v-model="rule.country"
                            label="Paese"
                            :options="[blank, ...countryOptions]"
                            :error="rule.errors.country"
                            required
                        />
                        <FormSelect
                            id="rule-class"
                            label="Classe fiscale"
                            :options="[blank, ...classOptions]"
                            :model-value="String(rule.class_id || '')"
                            :error="rule.errors.class_id"
                            required
                            @update:model-value="rule.class_id = Number($event)"
                        />
                        <FormSelect
                            id="rule-rate"
                            label="Aliquota"
                            :options="[blank, ...rateOptions]"
                            :model-value="String(rule.rate_id || '')"
                            :error="rule.errors.rate_id"
                            required
                            @update:model-value="rule.rate_id = Number($event)"
                        />
                        <Button v-if="canWrite()" type="submit" class="justify-self-start" :disabled="rule.processing"
                            >Salva regola</Button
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
                <Card title="Classi fiscali predefinite">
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
                            :options="[{ value: '', label: 'Nessuna' }, ...classOptions]"
                            :error="chargeClasses.errors[field]"
                            @update:model-value="chargeClasses[field] = Number($event) || null"
                        />
                        <p class="text-sm text-zinc-600">
                            Per un costo positivo serve una classe fiscale. Per applicare IVA zero, assegna una classe
                            con aliquota 0%.
                        </p>
                        <Button
                            v-if="canWrite()"
                            type="submit"
                            class="justify-self-start"
                            :disabled="chargeClasses.processing"
                            >Salva classi</Button
                        >
                    </form>
                </Card>
                <Card title="Simulatore dei costi accessori">
                    <form
                        class="grid gap-3 sm:grid-cols-2"
                        @submit.prevent="router.get(path, charges, { preserveScroll: true })"
                    >
                        <ModelInput
                            id="charge-shipping"
                            v-model="charges.shipping"
                            :label="`Spedizione (${storeCurrency})`"
                            inputmode="decimal"
                            required
                        />
                        <ModelInput
                            id="charge-payment"
                            v-model="charges.payment"
                            :label="`Commissione di pagamento (${storeCurrency})`"
                            inputmode="decimal"
                            required
                        />
                        <FormSelect
                            id="charge-country"
                            v-model="charges.charge_country"
                            label="Paese"
                            :options="[{ value: '', label: 'Paese predefinito' }, ...countryOptions]"
                        />
                        <Button type="submit" class="self-end justify-self-start">Calcola costi</Button>
                    </form>
                    <p v-if="chargeError" role="alert" class="text-sm text-red-700">{{ chargeError }}</p>
                    <div v-if="chargeQuote" aria-live="polite" class="grid gap-2 text-sm">
                        <p>{{ destinationLabel(chargeQuote.country) }}</p>
                        <div class="overflow-x-auto">
                            <table class="w-full text-left tabular-nums">
                                <thead>
                                    <tr class="border-b border-zinc-200">
                                        <th scope="col" class="py-2 pr-3">Voce</th>
                                        <th scope="col" class="p-2 text-right">Imponibile</th>
                                        <th scope="col" class="p-2 text-right">IVA</th>
                                        <th scope="col" class="py-2 pl-2 text-right">Totale</th>
                                    </tr>
                                </thead>
                                <tbody>
                                    <tr
                                        v-for="{ label, line } in chargeRows"
                                        :key="label"
                                        class="border-b border-zinc-200"
                                    >
                                        <th scope="row" class="py-2 pr-3 font-medium">
                                            {{ label }}
                                            <span v-if="line.class_id" class="block text-xs font-normal text-zinc-600"
                                                >{{ percent.format(line.basis_points / 100) }}%</span
                                            >
                                        </th>
                                        <td class="whitespace-nowrap p-2 text-right">{{ money(line.net) }}</td>
                                        <td class="whitespace-nowrap p-2 text-right">{{ money(line.tax) }}</td>
                                        <td class="whitespace-nowrap py-2 pl-2 text-right">{{ money(line.gross) }}</td>
                                    </tr>
                                </tbody>
                                <tfoot>
                                    <tr class="font-semibold">
                                        <th scope="row" class="py-2 pr-3">Totale</th>
                                        <td class="whitespace-nowrap p-2 text-right">{{ money(chargeQuote.net) }}</td>
                                        <td class="whitespace-nowrap p-2 text-right">{{ money(chargeQuote.tax) }}</td>
                                        <td class="whitespace-nowrap py-2 pl-2 text-right">
                                            {{ money(chargeQuote.gross) }}
                                        </td>
                                    </tr>
                                </tfoot>
                            </table>
                        </div>
                    </div>
                </Card>
            </div>
        </template>

        <template #panel-quote>
            <Card title="Simulatore IVA">
                <form
                    class="grid max-w-2xl gap-3 sm:grid-cols-2"
                    @submit.prevent="router.get(path, preview, { preserveScroll: true })"
                >
                    <ModelInput
                        id="quote-amount"
                        v-model="preview.amount"
                        :label="`Importo unitario (${storeCurrency})`"
                        inputmode="decimal"
                        required
                    />
                    <ModelInput
                        id="quote-quantity"
                        v-model="preview.quantity"
                        label="Quantità"
                        type="number"
                        min="1"
                        max="999999"
                        required
                    />
                    <FormSelect
                        id="quote-class"
                        label="Classe fiscale"
                        :options="[blank, ...classOptions]"
                        :model-value="String(preview.class_id || '')"
                        required
                        @update:model-value="preview.class_id = Number($event)"
                    />
                    <FormSelect
                        id="quote-country"
                        v-model="preview.country"
                        label="Paese"
                        :options="[
                            { value: '', label: 'Paese predefinito' },
                            { value: 'BASE', label: 'Aliquota base della classe' },
                            ...countryOptions,
                        ]"
                    />
                    <Button type="submit" class="justify-self-start">Calcola IVA</Button>
                </form>
                <p v-if="quoteError" role="alert" class="text-sm text-red-700">{{ quoteError }}</p>
                <div v-if="quote" class="grid gap-2 border-t border-zinc-200 pt-4 text-sm" role="status">
                    <p>
                        {{ destinationLabel(quote.country) }} · {{ quote.rate_name }} ·
                        {{ percent.format(quote.basis_points / 100) }}%
                    </p>
                    <dl class="grid grid-cols-3 gap-3">
                        <div>
                            <dt>Imponibile</dt>
                            <dd class="font-semibold">{{ money(quote.net) }}</dd>
                        </div>
                        <div>
                            <dt>IVA</dt>
                            <dd class="font-semibold">{{ money(quote.tax) }}</dd>
                        </div>
                        <div>
                            <dt>Totale</dt>
                            <dd class="font-semibold">{{ money(quote.gross) }}</dd>
                        </div>
                    </dl>
                </div>
            </Card>
        </template>
    </Tabs>
</template>
