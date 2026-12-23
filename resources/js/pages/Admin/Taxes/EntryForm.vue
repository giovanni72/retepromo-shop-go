<script setup lang="ts">
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import messagesIT from '../../../../translations/ui/adminPanel.json';

import FormCheckbox from '../../../components/FormCheckbox.vue';
import { Head } from '@inertiajs/vue3';
import PageNotices from '../../../components/PageNotices.vue';
import PageHeader from '../../../components/PageHeader.vue';

import Alert from '../../../components/Alert.vue';
import { computed, ref } from 'vue';

import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import FormTextarea from '../../../components/FormTextarea.vue';
import FormMultiSelect from '../../../components/FormMultiSelect.vue';
import FormInput from '../../../components/FormInput.vue';
import FormSelect from '../../../components/FormSelect.vue';
import type { Choice } from '../../../types/catalog';
import { countryOptions } from '../../../types/checkout-methods';
import type { TaxZone } from './zones';

const tr = useInterfaceLanguage(messagesIT);
const props = defineProps<{
    directory: 'rates' | 'classes' | 'zones';
    entryID: number;
    entry: {
        name: string;
        active: boolean;
        fiscal_revision: number | null;
        percentage?: string;
        description?: string;
        rate_id?: number;
        revision?: number;
        countries?: string[] | null;
        rules?: TaxZone['rules'] | null;
    };
    savedName: string;
    editorPath: string;
    backPath: string;
    rates?: { id: number; name: string; active: boolean; basis_points: number }[];
    classes?: Choice[];
    countries?: string[];
    occupied?: Record<string, string>;
    issues: Record<string, string[]> | null;
    csrfToken: string;
    canWrite: boolean;
    notice: string | null;
}>();
const labels = {
    rates: {
        back: tr('Aliquote', 'Tax rates'),
        create: tr('Nuova aliquota', 'New tax rate'),
        remove: tr('Elimina aliquota', 'Delete tax rate'),
    },
    classes: {
        back: tr('Classi fiscali', 'Tax classes'),
        create: tr('Nuova classe fiscale', 'New tax class'),
        remove: tr('Elimina classe fiscale', 'Delete tax class'),
    },
    zones: {
        back: tr('Zone fiscali', 'Tax zones'),
        create: tr('Nuova zona fiscale', 'New tax zone'),
        remove: tr('Elimina zona fiscale', 'Delete tax zone'),
    },
};
const text = labels[props.directory];
const title = props.savedName || text.create;
const selectedRate = ref(String(props.entry.rate_id || ''));
const selectedCountries = ref([...(props.entry.countries ?? [])]);
const selectedRules = ref<Record<number, string>>(
    Object.fromEntries(
        (props.classes ?? []).map(({ id }) => [
            id,
            String(props.entry.rules?.find((rule) => rule.class_id === id)?.rate_id ?? ''),
        ]),
    ),
);
const countryChoices = countryOptions(props.countries ?? []);
const countryNames = new Map(countryChoices.map(({ value, label }) => [value, label]));
const selectedLabels = computed(() => selectedCountries.value.map((code) => countryNames.get(code) ?? code));
const percent = new Intl.NumberFormat('it', { maximumFractionDigits: 2 });
const rateChoices = [
    { value: '', label: props.directory === 'zones' ? tr('Basic class rate') : tr('Choose a rate') },
    ...(props.rates ?? []).map((rate) => ({
        value: String(rate.id),
        label:
            rate.name +
            ' · ' +
            percent.format(rate.basis_points / 100) +
            '%' +
            (rate.active ? '' : ' · ' + tr('Disattivata', 'Deactivated')),
    })),
];
const error = (key: string) => props.issues?.[key]?.[0];
const stale = computed(() => error('fiscal_revision') || error('revision'));
</script>

<template>
    <Head :title="title" />
    <PageHeader :title="title" :back-href="backPath" :back-label="text.back" />
    <PageNotices
        :notice="notice"
        :stale="stale"
        :reload-href="editorPath"
        :error="
            issues && Object.keys(issues).some((field) => field !== 'confirm' && field !== 'reference')
                ? tr('Controlla i campi evidenziati e riprova.', 'Check the highlighted fields and try again.')
                : null
        "
    />
    <div class="grid grid-cols-1 gap-6">
        <Card :title="title" icon="tag">
            <form method="post" :action="editorPath" class="grid gap-4">
                <input v-if="entryID" type="hidden" name="_method" value="PUT" />
                <input type="hidden" name="_token" :value="csrfToken" />
                <input type="hidden" name="fiscal_revision" :value="entry.fiscal_revision ?? ''" />
                <input v-if="directory === 'zones'" type="hidden" name="revision" :value="entry.revision ?? 0" />
                <fieldset :disabled="!canWrite || !!stale" class="grid gap-4">
                    <FormInput
                        id="fiscal-name"
                        name="name"
                        :label="tr('Name')"
                        :value="entry.name"
                        maxlength="80"
                        :error="error('name')"
                        required
                    />
                    <FormInput
                        v-if="directory === 'rates'"
                        id="fiscal-percentage"
                        name="percentage"
                        :label="tr('Tax rate (%)')"
                        :value="entry.percentage"
                        inputmode="decimal"
                        maxlength="6"
                        :error="error('percentage')"
                        required
                    />
                    <FormTextarea
                        id="fiscal-description"
                        :label="tr('Description')"
                        :error="error('description')"
                        name="description"
                        :value="entry.description"
                        class="h-auto min-h-24 py-2"
                        rows="3"
                        :maxlength="directory === 'rates' ? 500 : 1000"
                    />
                    <FormSelect
                        v-if="directory === 'classes'"
                        id="fiscal-rate"
                        name="rate_id"
                        :label="tr('Base tax rate')"
                        v-model="selectedRate"
                        :options="rateChoices"
                        :error="error('rate_id')"
                        required
                    />
                    <template v-if="directory === 'zones'">
                        <FormMultiSelect
                            id="fiscal-countries"
                            :label="tr('Countries of the area')"
                            :error="error('countries')"
                            v-model="selectedCountries"
                            :options="
                                countryChoices.map((country) => ({
                                    ...country,
                                    label:
                                        country.label +
                                        (occupied?.[country.value] ? ' · ' + occupied[country.value] : ''),
                                    disabled: !!occupied?.[country.value] && !selectedCountries.includes(country.value),
                                }))
                            "
                            name="countries[]"
                            size="7"
                            required
                        />
                        <p v-if="selectedLabels.length" class="text-sm break-words text-zinc-700" aria-live="polite">
                            {{ selectedLabels.join(', ') }}
                        </p>
                        <fieldset
                            v-if="classes?.length"
                            class="grid gap-3 rounded-lg border border-zinc-200 p-3 sm:grid-cols-2"
                        >
                            <legend class="px-1 text-sm font-semibold">{{ tr('Class rates in the area') }}</legend>
                            <FormSelect
                                v-for="item in classes"
                                :key="item.id"
                                :id="'fiscal-zone-rate-' + item.id"
                                :name="'rule_rates[' + item.id + ']'"
                                :label="item.name"
                                v-model="selectedRules[item.id]"
                                :options="rateChoices"
                            />
                            <Alert v-if="error('rules')" class="sm:col-span-2" tone="error">
                                {{ error('rules') }}
                            </Alert>
                        </fieldset>
                    </template>
                    <div class="grid gap-1">
                        <label class="flex items-center gap-2 text-sm">
                            <FormCheckbox
                                name="active"
                                value="true"
                                :checked="entry.active"
                                :aria-describedby="error('active') ? 'fiscal-active-error' : undefined"
                            />
                            {{ tr('Enable') }}
                        </label>
                        <p v-if="error('active')" id="fiscal-active-error" class="text-sm text-red-700">
                            {{ error('active') }}
                        </p>
                    </div>
                </fieldset>
                <Button v-if="canWrite" type="submit" class="justify-self-start" :disabled="!!stale">{{
                    tr('Save')
                }}</Button>
            </form>
        </Card>
        <Card v-if="entryID && canWrite" :title="tr('Removal')" icon="trash" tone="danger">
            <form method="post" :action="editorPath" class="grid gap-3">
                <input type="hidden" name="_method" value="DELETE" />
                <input type="hidden" name="_token" :value="csrfToken" />
                <input type="hidden" name="fiscal_revision" :value="entry.fiscal_revision ?? ''" />
                <input v-if="directory === 'zones'" type="hidden" name="revision" :value="entry.revision ?? 0" />
                <label class="flex items-center gap-2 text-sm"
                    ><FormCheckbox name="confirm" value="true" required /> {{ tr('I confirm the elimination') }}</label
                >
                <Alert v-if="error('confirm') || error('reference')" tone="error">
                    {{ error('confirm') || error('reference') }}
                </Alert>
                <Button variant="secondary" type="submit" class="justify-self-start" :disabled="!!stale">{{
                    text.remove
                }}</Button>
            </form>
        </Card>
    </div>
</template>
