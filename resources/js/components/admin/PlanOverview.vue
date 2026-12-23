<script setup lang="ts">
import { useRegionalFormat } from '../../composables/regionalFormat';
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';

import { computed } from 'vue';
import {
    planFilters,
    planIssues,
    price,
    shownDraft,
    type Draft,
    type Plan,
    type PlanFilter,
} from '../../composables/subscriptionPlans';
import Button from '../Button.vue';
import PropertyGroup from '../PropertyGroup.vue';
import PropertyRow from '../PropertyRow.vue';
const formats = useRegionalFormat();

const tr = useInterfaceLanguage(messagesIT);
const props = defineProps<{
    plans: Plan[];
    visible: Plan[];
    templates: Record<string, Draft>;
    labels: Record<string, string>;
    available: Record<string, boolean>;
}>();
const emit = defineEmits<{ open: [plan: Plan]; template: [key: string]; filter: [value: PlanFilter] }>();

const tiles = computed(() =>
    (
        [
            ['active', tr('In gestione', 'Managed')],
            ['published', tr('Pubblicati', 'Published')],
            ['draft', tr('Con bozza', 'With draft')],
            ['archived', tr('Archiviati', 'Archived')],
        ] as const
    ).map(([filter, label]) => ({ filter, label, value: props.plans.filter(planFilters[filter]).length })),
);
const tones = { error: 'text-red-700', warning: 'text-amber-800', info: 'text-mare-800', ok: '' };

function state(plan: Plan) {
    if (!plan.current) return tr('Never published');
    return (
        tr('Versione', 'Version') +
        ' ' +
        plan.published +
        ' · ' +
        (plan.current.visible ? tr('Pubblico', 'Public') : tr('Privato', 'Private'))
    );
}
</script>

<template>
    <div class="pb-6">
        <h2 class="sr-only">{{ tr('Overview') }}</h2>
        <div class="grid grid-cols-2 gap-px border-b border-zinc-300 bg-zinc-200 xl:grid-cols-4">
            <button
                v-for="tile in tiles"
                :key="tile.filter"
                type="button"
                class="flex items-baseline gap-2 bg-white px-4 py-3 text-left hover:bg-zinc-50 focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-mare-600"
                @click="emit('filter', tile.filter)"
            >
                <span class="font-mono text-lg font-semibold text-zinc-950 tabular-nums">{{ tile.value }}</span>
                <span class="text-zinc-700">{{ tile.label }}</span>
            </button>
        </div>

        <PropertyGroup :title="tr('Plans')">
            <PropertyRow v-for="plan in visible" :key="plan.id" :label="shownDraft(plan).terms.name">
                {{ price(shownDraft(plan).terms.rates.monthly, formats.locale.value) }} {{ tr('per month ·') }}
                {{ price(shownDraft(plan).terms.rates.annual, formats.locale.value) }} {{ tr('a year') }}
                <p class="font-sans text-zinc-600">{{ state(plan) }}</p>
                <p
                    v-for="issue in planIssues(plan, labels, available)"
                    :key="issue.text"
                    class="font-sans"
                    :class="tones[issue.tone]"
                >
                    {{ issue.text }}
                </p>
                <template #actions>
                    <Button
                        size="sm"
                        variant="secondary"
                        :aria-label="tr('Apri piano', 'Open plan') + ' ' + plan.code"
                        @click="emit('open', plan)"
                        >{{ tr('Open') }}</Button
                    >
                </template>
            </PropertyRow>
        </PropertyGroup>
        <p v-if="!visible.length" class="px-4 text-zinc-600">
            {{ plans.length ? tr('No plan matches the filters.') : tr('The list is empty.') }}
        </p>

        <PropertyGroup :title="tr('Departure models')">
            <PropertyRow v-for="(draft, key) in templates" :key="key" :label="draft.terms.name">
                {{ price(draft.terms.rates.monthly, formats.locale.value) }} {{ tr('per month') }}
                <template #actions>
                    <Button
                        size="sm"
                        variant="secondary"
                        :aria-label="tr('Usa modello', 'Use template') + ' ' + draft.terms.name"
                        @click="emit('template', key)"
                        >{{ tr('Use model') }}</Button
                    >
                </template>
            </PropertyRow>
        </PropertyGroup>
    </div>
</template>
