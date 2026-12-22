<script setup lang="ts">
import { computed } from 'vue';
import {
    planIssues,
    planSections,
    planSummary,
    price,
    shownDraft,
    type Draft,
    type Plan,
    type Revision,
} from '../../composables/subscriptionPlans';
import Button from '../Button.vue';
import PropertyGroup from '../PropertyGroup.vue';
import PropertyRow from '../PropertyRow.vue';
import ShopHeader from './ShopHeader.vue';

const props = defineProps<{
    plan: Plan;
    labels: Record<string, string>;
    available: Record<string, boolean>;
    isDefault: boolean;
    history: Revision[];
}>();
const emit = defineEmits<{ edit: []; publish: []; duplicate: [source: Draft]; history: []; archive: [] }>();
const section = defineModel<'' | 'history' | 'archive'>('section', { required: true });

const sections = computed(() => planSections(shownDraft(props.plan), props.labels));
const source = computed(() => (props.plan.draft ?? props.plan.current)!);

function toggle(id: 'history' | 'archive') {
    if (section.value === id) section.value = '';
    else if (id === 'history') emit('history');
    else emit('archive');
}
</script>

<template>
    <article class="pb-6" :aria-label="'Dettaglio di ' + shownDraft(plan).terms.name">
        <ShopHeader
            :name="shownDraft(plan).terms.name"
            :domain="plan.code"
            :issues="planIssues(plan, labels, available)"
        >
            <Button size="sm" variant="secondary" @click="emit('duplicate', source)"
                >Duplica{{ plan.draft && plan.current ? ' bozza' : '' }}</Button
            >
            <template v-if="!plan.archived">
                <Button size="sm" variant="secondary" @click="emit('edit')">{{
                    plan.draft ? 'Modifica bozza' : 'Nuova revisione'
                }}</Button>
                <Button v-if="plan.draft" size="sm" @click="emit('publish')">Verifica e pubblica</Button>
            </template>
        </ShopHeader>

        <PropertyGroup title="Pubblicazione">
            <PropertyRow label="Versione" :open="section === 'history'">
                {{ plan.published ? 'Versione ' + plan.published : 'Mai pubblicato' }}
                <template v-if="plan.published" #actions>
                    <Button
                        size="sm"
                        variant="secondary"
                        :aria-expanded="section === 'history'"
                        @click="toggle('history')"
                        >Storico</Button
                    >
                </template>
                <template #panel>
                    <div class="grid gap-2">
                        <details
                            v-for="rev in history"
                            :key="rev.revision"
                            class="min-w-0 border border-zinc-200 bg-white"
                        >
                            <summary class="cursor-pointer px-3 py-2 font-semibold">
                                Versione {{ rev.revision }} · {{ rev.terms.name }} ·
                                {{ new Date(rev.publishedAt).toLocaleString('it-IT') }} · Operatore
                                {{ rev.publishedBy }} · Negozi {{ rev.stores }}
                            </summary>
                            <dl class="border-t border-zinc-200">
                                <PropertyRow
                                    v-for="(value, label) in planSummary(rev, labels)"
                                    :key="label"
                                    :label="String(label)"
                                    >{{ value || '—' }}</PropertyRow
                                >
                            </dl>
                            <Button size="sm" variant="secondary" class="m-3" @click="emit('duplicate', rev)"
                                >Duplica versione</Button
                            >
                        </details>
                    </div>
                </template>
            </PropertyRow>
            <PropertyRow v-if="isDefault" label="Preselezione">Piano predefinito</PropertyRow>
            <PropertyRow v-if="plan.current && plan.draft && !plan.archived" label="Bozza">
                <span class="text-amber-800"
                    >{{ plan.draft.terms.name }} · {{ price(plan.draft.terms.rates.monthly) }} al mese</span
                >
            </PropertyRow>
            <PropertyRow v-if="!plan.archived" label="Archiviazione" :open="section === 'archive'">
                Storico e contratti esistenti conservati
                <template #actions>
                    <Button
                        size="sm"
                        variant="danger-text"
                        :aria-expanded="section === 'archive'"
                        @click="toggle('archive')"
                        >Archivia</Button
                    >
                </template>
                <template #panel><slot name="archive" /></template>
            </PropertyRow>
        </PropertyGroup>

        <PropertyGroup v-for="group in sections" :key="group.title" :title="group.title">
            <PropertyRow v-for="(value, label) in group.rows" :key="label" :label="String(label)">{{
                value || '—'
            }}</PropertyRow>
        </PropertyGroup>
    </article>
</template>
