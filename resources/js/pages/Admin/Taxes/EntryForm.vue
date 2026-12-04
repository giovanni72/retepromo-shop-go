<script setup lang="ts">
import { Head, Link, setLayoutProps } from '@inertiajs/vue3';
import { computed, ref } from 'vue';

import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import FormField from '../../../components/FormField.vue';
import FormInput from '../../../components/FormInput.vue';
import FormSelect from '../../../components/FormSelect.vue';
import type { Choice } from '../../../types/catalog';
import { countryOptions } from '../../../types/checkout-methods';
import type { TaxZone } from './zones';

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
    rates: { back: 'Torna alle aliquote', create: 'Nuova aliquota', remove: 'Elimina aliquota' },
    classes: { back: 'Torna alle classi fiscali', create: 'Nuova classe fiscale', remove: 'Elimina classe fiscale' },
    zones: { back: 'Torna alle zone fiscali', create: 'Nuova zona fiscale', remove: 'Elimina zona fiscale' },
};
const text = labels[props.directory];
const title = props.savedName || text.create;
setLayoutProps({ title });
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
    { value: '', label: props.directory === 'zones' ? 'Aliquota base della classe' : 'Scegli un’aliquota' },
    ...(props.rates ?? []).map((rate) => ({
        value: String(rate.id),
        label:
            rate.name + ' · ' + percent.format(rate.basis_points / 100) + '%' + (rate.active ? '' : ' · Disattivata'),
    })),
];
const error = (key: string) => props.issues?.[key]?.[0];
const stale = computed(() => error('fiscal_revision') || error('revision'));
</script>

<template>
    <Head :title="title" />
    <Link :href="backPath" class="w-fit text-sm font-semibold text-brand-800 hover:underline">{{ text.back }}</Link>
    <p v-if="notice" role="status" class="rounded-lg border border-emerald-200 bg-emerald-50 p-3 text-emerald-900">
        {{ notice }}
    </p>
    <div
        v-if="stale"
        role="alert"
        class="grid gap-2 rounded-lg border border-red-200 bg-red-50 p-3 text-sm text-red-900"
    >
        <p>{{ stale }}</p>
        <a :href="editorPath" class="w-fit font-semibold underline">Riapri la scheda</a>
    </div>
    <p
        v-else-if="issues && Object.keys(issues).some((field) => field !== 'confirm' && field !== 'reference')"
        role="alert"
        class="text-sm text-red-700"
    >
        Controlla i campi evidenziati e riprova.
    </p>
    <div class="grid max-w-3xl gap-4">
        <Card :title="title">
            <form method="post" :action="editorPath" class="grid gap-4">
                <input v-if="entryID" type="hidden" name="_method" value="PUT" />
                <input type="hidden" name="_token" :value="csrfToken" />
                <input type="hidden" name="fiscal_revision" :value="entry.fiscal_revision ?? ''" />
                <input v-if="directory === 'zones'" type="hidden" name="revision" :value="entry.revision ?? 0" />
                <fieldset :disabled="!canWrite || !!stale" class="grid gap-4">
                    <FormInput
                        id="fiscal-name"
                        name="name"
                        label="Nome"
                        :value="entry.name"
                        maxlength="80"
                        :error="error('name')"
                        required
                    />
                    <FormInput
                        v-if="directory === 'rates'"
                        id="fiscal-percentage"
                        name="percentage"
                        label="Aliquota (%)"
                        :value="entry.percentage"
                        inputmode="decimal"
                        maxlength="6"
                        :error="error('percentage')"
                        required
                    />
                    <FormField
                        id="fiscal-description"
                        label="Descrizione"
                        :error="error('description')"
                        v-slot="{ describedBy }"
                    >
                        <textarea
                            id="fiscal-description"
                            name="description"
                            :value="entry.description"
                            :aria-describedby="describedBy"
                            :aria-invalid="error('description') ? true : undefined"
                            class="form-field h-auto min-h-24 py-2"
                            rows="3"
                            :maxlength="directory === 'rates' ? 500 : 1000"
                        />
                    </FormField>
                    <FormSelect
                        v-if="directory === 'classes'"
                        id="fiscal-rate"
                        name="rate_id"
                        label="Aliquota base"
                        v-model="selectedRate"
                        :options="rateChoices"
                        :error="error('rate_id')"
                        required
                    />
                    <template v-if="directory === 'zones'">
                        <FormField
                            id="fiscal-countries"
                            label="Paesi della zona"
                            :error="error('countries')"
                            v-slot="{ describedBy }"
                        >
                            <select
                                id="fiscal-countries"
                                name="countries[]"
                                v-model="selectedCountries"
                                class="form-field h-auto min-h-36 py-2"
                                multiple
                                size="7"
                                :aria-describedby="describedBy"
                                :aria-invalid="error('countries') ? true : undefined"
                                required
                            >
                                <option
                                    v-for="country in countryChoices"
                                    :key="country.value"
                                    :value="country.value"
                                    :disabled="
                                        !!occupied?.[country.value] && !selectedCountries.includes(country.value)
                                    "
                                >
                                    {{ country.label
                                    }}{{ occupied?.[country.value] ? ' · ' + occupied[country.value] : '' }}
                                </option>
                            </select>
                        </FormField>
                        <p v-if="selectedLabels.length" class="text-sm break-words text-zinc-700" aria-live="polite">
                            {{ selectedLabels.join(', ') }}
                        </p>
                        <fieldset
                            v-if="classes?.length"
                            class="grid gap-3 rounded-lg border border-zinc-200 p-3 sm:grid-cols-2"
                        >
                            <legend class="px-1 text-sm font-semibold">Aliquote per classe nella zona</legend>
                            <FormSelect
                                v-for="item in classes"
                                :key="item.id"
                                :id="'fiscal-zone-rate-' + item.id"
                                :name="'rule_rates[' + item.id + ']'"
                                :label="item.name"
                                v-model="selectedRules[item.id]"
                                :options="rateChoices"
                            />
                            <p v-if="error('rules')" role="alert" class="text-sm text-red-700 sm:col-span-2">
                                {{ error('rules') }}
                            </p>
                        </fieldset>
                    </template>
                    <div class="grid gap-1">
                        <label class="flex items-center gap-2 text-sm">
                            <input
                                name="active"
                                type="checkbox"
                                value="true"
                                :checked="entry.active"
                                :aria-describedby="error('active') ? 'fiscal-active-error' : undefined"
                            />
                            Attiva
                        </label>
                        <p v-if="error('active')" id="fiscal-active-error" class="text-sm text-red-700">
                            {{ error('active') }}
                        </p>
                    </div>
                </fieldset>
                <Button v-if="canWrite" type="submit" class="justify-self-start" :disabled="!!stale">Salva</Button>
            </form>
        </Card>
        <Card v-if="entryID && canWrite" title="Eliminazione">
            <form method="post" :action="editorPath" class="grid gap-3">
                <input type="hidden" name="_method" value="DELETE" />
                <input type="hidden" name="_token" :value="csrfToken" />
                <input type="hidden" name="fiscal_revision" :value="entry.fiscal_revision ?? ''" />
                <input v-if="directory === 'zones'" type="hidden" name="revision" :value="entry.revision ?? 0" />
                <label class="flex items-center gap-2 text-sm"
                    ><input name="confirm" type="checkbox" value="true" required /> Confermo l’eliminazione</label
                >
                <p v-if="error('confirm') || error('reference')" role="alert" class="text-sm text-red-700">
                    {{ error('confirm') || error('reference') }}
                </p>
                <Button variant="sabbia" type="submit" class="justify-self-start" :disabled="!!stale">{{
                    text.remove
                }}</Button>
            </form>
        </Card>
    </div>
</template>
