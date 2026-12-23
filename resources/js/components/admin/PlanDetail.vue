<script setup lang="ts">
import { useRegionalFormat } from '../../composables/regionalFormat';
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';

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
const formats = useRegionalFormat();

const tr = useInterfaceLanguage(messagesIT);
const props = defineProps<{
    plan: Plan;
    labels: Record<string, string>;
    available: Record<string, boolean>;
    isDefault: boolean;
    history: Revision[];
}>();
const emit = defineEmits<{ edit: []; publish: []; duplicate: [source: Draft]; history: []; archive: [] }>();
const section = defineModel<'' | 'history' | 'archive'>('section', { required: true });

const sections = computed(() => planSections(shownDraft(props.plan), props.labels, formats.locale.value));
const source = computed(() => (props.plan.draft ?? props.plan.current)!);

function toggle(id: 'history' | 'archive') {
    if (section.value === id) section.value = '';
    else if (id === 'history') emit('history');
    else emit('archive');
}
</script>

<template>
    <article class="pb-6" :aria-label="tr('Dettaglio di', 'Details of') + ' ' + shownDraft(plan).terms.name">
        <ShopHeader
            :name="shownDraft(plan).terms.name"
            :domain="plan.code"
            :issues="planIssues(plan, labels, available)"
        >
            <Button size="sm" variant="secondary" @click="emit('duplicate', source)"
                >{{ tr('Duplicate') }}{{ plan.draft && plan.current ? tr(' draft') : '' }}</Button
            >
            <template v-if="!plan.archived">
                <Button size="sm" variant="secondary" @click="emit('edit')">{{
                    plan.draft ? tr('Change the draft') : tr('New revision')
                }}</Button>
                <Button v-if="plan.draft" size="sm" @click="emit('publish')">{{
                    tr('Verification and public')
                }}</Button>
            </template>
        </ShopHeader>

        <PropertyGroup :title="tr('Publication')">
            <PropertyRow :label="tr('Version')" :open="section === 'history'">
                {{ plan.published ? tr('Versione', 'Version') + ' ' + plan.published : tr('Never published') }}
                <template v-if="plan.published" #actions>
                    <Button
                        size="sm"
                        variant="secondary"
                        :aria-expanded="section === 'history'"
                        @click="toggle('history')"
                        >{{ tr('History') }}</Button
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
                                {{ tr('Version') }} {{ rev.revision }} · {{ rev.terms.name }} ·
                                {{
                                    new Date(rev.publishedAt).toLocaleString(formats.locale.value, {
                                        timeZone: formats.zone.value,
                                    })
                                }}
                                {{ tr('· Operator') }} {{ rev.publishedBy }} {{ tr('· Shops') }} {{ rev.stores }}
                            </summary>
                            <dl class="border-t border-zinc-200">
                                <PropertyRow
                                    v-for="(value, label) in planSummary(rev, labels, formats.locale.value)"
                                    :key="label"
                                    :label="String(label)"
                                    >{{ value || '—' }}</PropertyRow
                                >
                            </dl>
                            <Button size="sm" variant="secondary" class="m-3" @click="emit('duplicate', rev)">{{
                                tr('Duplicate version')
                            }}</Button>
                        </details>
                    </div>
                </template>
            </PropertyRow>
            <PropertyRow v-if="isDefault" :label="tr('Pre-election')">{{ tr('Default plan') }}</PropertyRow>
            <PropertyRow v-if="plan.current && plan.draft && !plan.archived" :label="tr('Draft')">
                <span class="text-amber-800"
                    >{{ plan.draft.terms.name }} · {{ price(plan.draft.terms.rates.monthly, formats.locale.value) }}
                    {{ tr('per month') }}</span
                >
            </PropertyRow>
            <PropertyRow v-if="!plan.archived" :label="tr('Archiving')" :open="section === 'archive'">
                {{ tr('Preserved historical and existing contracts') }}
                <template #actions>
                    <Button
                        size="sm"
                        variant="danger-text"
                        :aria-expanded="section === 'archive'"
                        @click="toggle('archive')"
                        >{{ tr('Archive [2]') }}</Button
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
