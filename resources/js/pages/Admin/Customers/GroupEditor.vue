<script setup lang="ts">
import { Head, Link } from '@inertiajs/vue3';
import { computed, ref } from 'vue';

import Alert from '../../../components/Alert.vue';
import Badge from '../../../components/Badge.vue';
import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import EmptyState from '../../../components/EmptyState.vue';
import FormCheckbox from '../../../components/FormCheckbox.vue';
import FormInput from '../../../components/FormInput.vue';
import FormSwitch from '../../../components/FormSwitch.vue';
import Icon from '../../../components/Icon.vue';
import PageHeader from '../../../components/PageHeader.vue';
import SegmentedControl from '../../../components/SegmentedControl.vue';

type Tier = { minimum_quantity: number; percentage: string };

const props = defineProps<{
    group: { id: number; name_it: string };
    form: {
        name_it: string;
        name_en: string;
        is_default: boolean;
        quantity_discounts_enabled: boolean;
        quantity_markup: boolean;
        tiers: Tier[] | null;
        revision: number | null;
    };
    isDefault: boolean;
    isBase: boolean;
    action: string;
    csrfToken: string;
    canWrite: boolean;
    deleteBlocked: string;
    notice?: string | null;
    issues?: Record<string, string[]>;
}>();
defineOptions({ layout: { title: 'Gruppi clienti' } });

const maxTiers = 30;
const listPath = '/admin/catalog/customer-groups';
const title = props.group.id ? props.group.name_it : 'Nuovo gruppo cliente';
const error = (key: string) => props.issues?.[key]?.[0];
const stale = error('revision');
const locked = !props.canWrite || !!stale;

const enabled = ref(props.form.quantity_discounts_enabled);
const makeDefault = ref(props.form.is_default);
const markup = ref(props.form.quantity_markup ? 'true' : 'false');
const isMarkup = computed(() => markup.value === 'true');
const tiers = ref<Tier[]>((props.form.tiers ?? []).map((tier) => ({ ...tier })));

const variations = [
    {
        value: 'false',
        label: 'Sconto',
        icon: 'trend-down',
        description: 'Riduce il prezzo di listino',
    },
    {
        value: 'true',
        label: 'Ricarico',
        icon: 'trend-up',
        description: 'Aumenta il prezzo, anche in promo',
    },
] as const;

const percent = new Intl.NumberFormat('it-IT', {
    minimumFractionDigits: 0,
    maximumFractionDigits: 2,
});
const ladder = computed(() => {
    const steps = tiers.value
        .map((tier) => ({
            from: Number(tier.minimum_quantity),
            value: Number(String(tier.percentage).replace(',', '.')),
        }))
        .filter((step) => step.from > 0 && step.value > 0)
        .sort((a, b) => a.from - b.from);
    const sign = isMarkup.value ? '+' : '−';
    const rows = steps.map((step, index) => {
        const next = steps[index + 1]?.from;
        return {
            range: next
                ? next - 1 > step.from
                    ? `${step.from}–${next - 1} pz`
                    : `${step.from} pz`
                : `${step.from}+ pz`,
            label: `${sign}${percent.format(step.value)}%`,
            strength: step.value,
        };
    });
    const first = steps[0]?.from;
    if (first && first > 1) {
        rows.unshift({
            range: first > 2 ? `1–${first - 1} pz` : '1 pz',
            label: 'Prezzo di listino',
            strength: 0,
        });
    }
    const top = Math.max(...rows.map((row) => row.strength), 1);
    return rows.map((row) => ({ ...row, width: 12 + (row.strength / top) * 88 }));
});

function updateTier(index: number, key: keyof Tier, event: Event) {
    const value = (event.target as HTMLInputElement).value;
    const tier = tiers.value[index];
    if (!tier) return;
    if (key === 'minimum_quantity') tier.minimum_quantity = Number(value);
    else tier.percentage = value;
}
</script>

<template>
    <Head :title="title" />

    <PageHeader :title="title" :back-href="listPath" back-label="Gruppi clienti">
        <template #badges>
            <Badge v-if="isDefault" variant="primary" dot>Predefinito</Badge>
            <Badge v-if="isBase" variant="secondary">Gruppo base</Badge>
            <Badge v-if="group.id" :variant="enabled ? 'cielo' : 'secondary'" dot>
                {{ enabled ? 'Fasce attive' : 'Fasce disattivate' }}
            </Badge>
        </template>
        <template #description>
            Nome del gruppo, assegnazione ai nuovi clienti e prezzi per quantità applicati ai suoi clienti.
        </template>
    </PageHeader>

    <Alert v-if="notice" tone="success">{{ notice }}</Alert>
    <Alert v-if="stale" tone="error">
        <span>{{ stale }}</span>
        <template #actions>
            <a :href="action" class="shrink-0 font-semibold underline underline-offset-2">Riapri la scheda</a>
        </template>
    </Alert>
    <Alert v-else-if="error('group')" tone="error">{{ error('group') }}</Alert>
    <Alert v-if="!canWrite" tone="info">Puoi consultare il gruppo ma non modificarlo.</Alert>

    <div class="grid items-start gap-6 lg:grid-cols-[minmax(0,1fr)_20rem]">
        <form id="customer-group-form" :action="action" method="post" class="grid min-w-0 gap-6">
            <input type="hidden" name="_token" :value="csrfToken" />
            <input type="hidden" name="group[revision]" :value="form.revision" />

            <Card title="Dati del gruppo" description="Come il gruppo appare nel pannello e ai clienti." icon="users">
                <fieldset :disabled="locked" class="grid gap-5">
                    <legend class="sr-only">Dati del gruppo</legend>
                    <div class="grid gap-4 sm:grid-cols-2">
                        <FormInput
                            id="group-it"
                            name="group[name_it]"
                            label="Nome italiano"
                            maxlength="120"
                            :value="form.name_it"
                            :error="error('name_it')"
                            required
                        />
                        <FormInput
                            id="group-en"
                            name="group[name_en]"
                            label="Nome inglese"
                            maxlength="120"
                            :value="form.name_en"
                            :error="error('name_en')"
                            required
                        />
                    </div>
                    <div
                        v-if="isDefault"
                        class="flex items-start gap-3 rounded-lg bg-mare-500/5 px-4 py-3 text-sm text-mare-800 ring-1 ring-mare-600/15"
                    >
                        <Icon name="star" size="md" class="mt-0.5" />
                        <p>Gruppo predefinito per i nuovi clienti e per i prezzi degli ospiti.</p>
                    </div>
                    <div v-else class="rounded-lg border border-zinc-200 px-4 py-1">
                        <FormSwitch
                            v-model="makeDefault"
                            name="group[is_default]"
                            value="true"
                            label="Usa come gruppo predefinito"
                        >
                            <span class="grid gap-0.5 py-2">
                                <span>Usa come gruppo predefinito</span>
                                <span class="font-normal text-zinc-600">
                                    Assegnato ai nuovi clienti e usato per i prezzi degli ospiti.
                                </span>
                            </span>
                        </FormSwitch>
                    </div>
                </fieldset>
            </Card>

            <Card
                title="Prezzi per quantità"
                description="Variazione percentuale in base ai pezzi ordinati per prodotto."
                icon="layers"
            >
                <template #actions>
                    <FormSwitch
                        v-model="enabled"
                        name="group[quantity_discounts_enabled]"
                        value="true"
                        label="Attiva le fasce di quantità"
                        :disabled="locked"
                    >
                        <span class="hidden sm:inline">{{ enabled ? 'Attive' : 'Disattivate' }}</span>
                        <span class="sr-only sm:hidden">Attiva le fasce di quantità</span>
                    </FormSwitch>
                </template>
                <fieldset :disabled="locked" class="grid gap-5">
                    <legend class="sr-only">Prezzi per quantità</legend>
                    <SegmentedControl
                        v-model="markup"
                        name="group[quantity_markup]"
                        label="Tipo di variazione"
                        :options="[...variations]"
                    />

                    <div class="grid gap-3 transition-opacity" :class="{ 'opacity-60': !enabled }">
                        <div class="flex flex-wrap items-baseline justify-between gap-2">
                            <h3 class="text-sm font-medium text-zinc-900">Fasce</h3>
                            <span class="text-xs text-zinc-500 tabular-nums">{{ tiers.length }} / {{ maxTiers }}</span>
                        </div>
                        <Alert v-if="error('tiers')" tone="error">{{ error('tiers') }}</Alert>

                        <EmptyState
                            v-if="!tiers.length"
                            icon="layers"
                            title="Nessuna fascia di quantità"
                            description="Aggiungi una fascia per variare il prezzo quando il cliente ordina più pezzi dello stesso prodotto."
                        >
                            <Button
                                v-if="canWrite"
                                type="submit"
                                name="add_tier"
                                value="true"
                                variant="secondary"
                                icon="plus"
                                formnovalidate
                            >
                                Aggiungi la prima fascia
                            </Button>
                        </EmptyState>

                        <div v-else class="overflow-hidden rounded-xl border border-zinc-200">
                            <div
                                class="grid grid-cols-[2rem_minmax(0,1fr)_minmax(0,1fr)_2.5rem] gap-3 border-b border-zinc-200 bg-zinc-50 px-4 py-2 text-xs font-medium tracking-wide text-zinc-500 uppercase"
                                aria-hidden="true"
                            >
                                <span>#</span>
                                <span>Da quantità</span>
                                <span>{{ isMarkup ? 'Ricarico' : 'Sconto' }}</span>
                                <span />
                            </div>
                            <ol class="divide-y divide-zinc-100">
                                <li
                                    v-for="(row, index) in tiers"
                                    :key="index"
                                    class="grid grid-cols-[2rem_minmax(0,1fr)_minmax(0,1fr)_2.5rem] items-center gap-3 px-4 py-3 transition-colors hover:bg-zinc-50/70"
                                >
                                    <span
                                        class="grid size-7 place-items-center rounded-full bg-zinc-100 text-xs font-semibold text-zinc-600 tabular-nums"
                                    >
                                        {{ index + 1 }}
                                    </span>
                                    <FormInput
                                        :id="'minimum-' + index"
                                        :name="'group[tiers][' + index + '][minimum_quantity]'"
                                        :label="'Quantità minima fascia ' + (index + 1)"
                                        hide-label
                                        suffix="pz"
                                        type="number"
                                        min="1"
                                        max="999999"
                                        :value="row.minimum_quantity || ''"
                                        required
                                        @input="updateTier(index, 'minimum_quantity', $event)"
                                    />
                                    <FormInput
                                        :id="'percentage-' + index"
                                        :name="'group[tiers][' + index + '][percentage]'"
                                        :label="(isMarkup ? 'Ricarico' : 'Sconto') + ' fascia ' + (index + 1) + ' (%)'"
                                        hide-label
                                        suffix="%"
                                        inputmode="decimal"
                                        placeholder="0,00"
                                        :value="row.percentage"
                                        required
                                        @input="updateTier(index, 'percentage', $event)"
                                    />
                                    <Button
                                        v-if="canWrite"
                                        type="submit"
                                        name="remove_tier"
                                        :value="index"
                                        variant="secondary"
                                        icon="trash"
                                        class="text-zinc-500 enabled:hover:text-red-700"
                                        :aria-label="'Rimuovi fascia ' + (index + 1)"
                                        formnovalidate
                                    />
                                </li>
                            </ol>
                            <div
                                v-if="canWrite && tiers.length < maxTiers"
                                class="border-t border-zinc-200 bg-zinc-50/60 px-4 py-2.5"
                            >
                                <Button
                                    type="submit"
                                    name="add_tier"
                                    value="true"
                                    variant="text"
                                    icon="plus"
                                    class="font-semibold"
                                    formnovalidate
                                >
                                    Aggiungi fascia
                                </Button>
                            </div>
                        </div>

                        <p class="flex items-start gap-2 text-sm text-zinc-600">
                            <Icon name="info" size="md" class="mt-0.5 text-zinc-400" />
                            <span>
                                Per ogni prodotto si sommano le quantità delle sue varianti e si applica la fascia più
                                alta raggiunta. Percentuali da 0,01% con massimo due decimali.
                                <template v-if="isMarkup">
                                    Il ricarico si applica anche ai prezzi promozionali.</template
                                >
                                <template v-else> Lo sconto massimo è del 100%.</template>
                                <template v-if="!enabled"> Le fasce restano salvate ma non vengono applicate.</template>
                            </span>
                        </p>
                    </div>
                </fieldset>
            </Card>

            <div
                v-if="canWrite"
                class="sticky bottom-4 z-10 flex flex-wrap items-center justify-between gap-3 rounded-xl border border-zinc-200 bg-white/90 px-5 py-3 shadow-lg shadow-zinc-900/5 backdrop-blur"
            >
                <p class="text-sm text-zinc-600">
                    {{ stale ? 'Riapri la scheda per salvare.' : 'Salva per applicare le modifiche al gruppo.' }}
                </p>
                <div class="flex items-center gap-2">
                    <Link :href="listPath" class="px-3 text-sm font-medium text-zinc-600 hover:text-zinc-900">
                        Annulla
                    </Link>
                    <Button type="submit" icon="check" :disabled="!!stale">Salva gruppo</Button>
                </div>
            </div>
        </form>

        <aside class="grid gap-6 lg:sticky lg:top-6">
            <Card title="Riepilogo">
                <dl class="grid gap-3 text-sm">
                    <div class="flex items-center justify-between gap-3">
                        <dt class="text-zinc-600">Assegnazione</dt>
                        <dd class="font-medium text-zinc-900">
                            {{ isDefault ? 'Predefinito' : makeDefault ? 'Diventerà predefinito' : 'Manuale' }}
                        </dd>
                    </div>
                    <div class="flex items-center justify-between gap-3">
                        <dt class="text-zinc-600">Prezzi per quantità</dt>
                        <dd>
                            <Badge :variant="enabled ? 'cielo' : 'secondary'" dot>
                                {{ enabled ? 'Attivi' : 'Disattivati' }}
                            </Badge>
                        </dd>
                    </div>
                    <div class="flex items-center justify-between gap-3">
                        <dt class="text-zinc-600">Variazione</dt>
                        <dd class="flex items-center gap-1.5 font-medium text-zinc-900">
                            <Icon :name="isMarkup ? 'trend-up' : 'trend-down'" size="md" class="text-mare-600" />
                            {{ isMarkup ? 'Ricarico' : 'Sconto' }}
                        </dd>
                    </div>
                </dl>

                <div class="mt-2 grid gap-2 border-t border-zinc-100 pt-4">
                    <h3 class="text-xs font-medium tracking-wide text-zinc-500 uppercase">Anteprima prezzi</h3>
                    <ul v-if="ladder.length" class="grid gap-2">
                        <li v-for="step in ladder" :key="step.range" class="grid gap-1">
                            <div class="flex items-baseline justify-between gap-3 text-sm">
                                <span class="text-zinc-700 tabular-nums">{{ step.range }}</span>
                                <span
                                    class="font-semibold tabular-nums"
                                    :class="step.strength ? 'text-mare-800' : 'text-zinc-500'"
                                >
                                    {{ step.label }}
                                </span>
                            </div>
                            <span class="h-1.5 overflow-hidden rounded-full bg-zinc-100">
                                <span
                                    class="block h-full rounded-full transition-[width] duration-300"
                                    :class="step.strength ? (enabled ? 'bg-mare-500' : 'bg-zinc-300') : 'bg-zinc-200'"
                                    :style="{ width: step.width + '%' }"
                                />
                            </span>
                        </li>
                    </ul>
                    <p v-else class="text-sm text-zinc-500">Compila le fasce per vedere l’anteprima.</p>
                </div>
            </Card>

            <p v-if="isBase" class="flex items-start gap-2 px-1 text-sm text-zinc-600">
                <Icon name="info" size="md" class="mt-0.5 text-zinc-400" />
                <span>{{ deleteBlocked }}</span>
            </p>
            <Card v-else-if="group.id && canWrite" title="Elimina gruppo" icon="trash" tone="danger">
                <Alert v-if="error('delete')" tone="error">{{ error('delete') }}</Alert>
                <p v-else-if="deleteBlocked" class="text-sm text-zinc-700">
                    {{ deleteBlocked }}
                </p>
                <form v-if="!deleteBlocked && !stale" :action="action + '/delete'" method="post" class="grid gap-3">
                    <input type="hidden" name="_token" :value="csrfToken" />
                    <input type="hidden" name="revision" :value="form.revision" />
                    <p class="text-sm text-zinc-600">L’eliminazione è definitiva e non può essere annullata.</p>
                    <label class="flex items-center gap-2 text-sm">
                        <FormCheckbox name="confirm" value="true" danger required />
                        Confermo l’eliminazione del gruppo
                    </label>
                    <Button type="submit" variant="danger" icon="trash" class="w-fit">Elimina gruppo</Button>
                </form>
            </Card>
        </aside>
    </div>
</template>
