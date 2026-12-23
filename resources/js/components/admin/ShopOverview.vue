<script setup lang="ts">
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';

import { computed, ref } from 'vue';
import { nodeIssues, type Issue, type ShopEntry, type ShopTab } from '../../composables/shopNetwork';
import { creationLabels } from '../../composables/shopProvisioning';
import { shopCount } from '../../composables/networkNodes';
import type { NodeInfo } from './NetworkNodes.vue';
import Button from '../Button.vue';
import PropertyGroup from '../PropertyGroup.vue';
import PropertyRow from '../PropertyRow.vue';

const tr = useInterfaceLanguage(messagesIT);
type Finding = { id: string; domain: string; step: string; issues: string[] };
const props = defineProps<{
    entries: ShopEntry[];
    nodes: NodeInfo[];
    creations: { domain: string; state: 'failed' | 'queued' | 'running' | 'interrupted' }[];
    centralReady: boolean;
    release: string;
    target: number;
    findings?: Finding[];
}>();
const emit = defineEmits<{
    open: [domain: string];
    filter: [value: string];
    tab: [tab: ShopTab];
    node: [id: string];
    history: [];
}>();

type Item = Issue & { key: string; title: string; domain?: string; tab?: ShopTab };
const items = computed<Item[]>(() => {
    const list: Item[] = [];
    if (!props.centralReady)
        list.push({
            key: 'central',
            tone: 'error',
            title: tr('Central database'),
            text: tr('Migrazioni del centrale da verificare', 'Central migrations to check'),
        });
    for (const node of props.nodes)
        for (const issue of nodeIssues(node))
            list.push({
                ...issue,
                key: 'node-' + node.id + issue.text,
                title: tr('Infrastructure'),
                tab: 'infrastruttura',
            });
    for (const creation of props.creations)
        if (creation.state === 'failed' || creation.state === 'interrupted')
            list.push({
                key: 'creation-' + creation.domain,
                tone: 'error',
                title: creation.domain,
                text: creationLabels[creation.state],
                tab: 'negozi',
            });
    for (const entry of props.entries)
        for (const issue of entry.issues)
            if (issue.tone !== 'info')
                list.push({ ...issue, key: entry.domain + issue.text, title: entry.name, domain: entry.domain });
    const order = { error: 0, warning: 1, info: 2 };
    return list.sort((a, b) => order[a.tone] - order[b.tone]);
});
const expanded = ref(false);
const shown = computed(() => (expanded.value ? items.value : items.value.slice(0, 8)));
const todo = computed(() => props.entries.filter((entry) => entry.issues.some((issue) => issue.tone === 'info')));

const count = (test: (entry: ShopEntry) => boolean) => props.entries.filter(test).length;
const tiles = computed(() => {
    const errors = count((entry) => entry.tone === 'error');
    const attention = count((entry) => entry.issues.some((issue) => issue.tone !== 'info'));
    const due = count((entry) => ['Scaduto', 'In scadenza'].includes(entry.commercial));
    return [
        { filter: '', label: tr('Stores'), value: props.entries.length, color: 'text-zinc-950' },
        {
            filter: 'attention',
            label: tr('Request attention'),
            value: attention,
            color: attention ? 'text-amber-800' : 'text-zinc-950',
        },
        { filter: 'errors', label: tr('With errors'), value: errors, color: errors ? 'text-red-700' : 'text-zinc-950' },
        { filter: 'due', label: tr('Contracts expiry'), value: due, color: due ? 'text-amber-800' : 'text-zinc-950' },
    ];
});
const tones = { error: 'text-red-700', warning: 'text-amber-800', info: 'text-cielo-900' };
const names = { error: 'errore', warning: 'avviso', info: 'info' };
</script>

<template>
    <div class="pb-6">
        <h2 class="sr-only">{{ tr('Overview') }}</h2>
        <div class="grid grid-cols-2 gap-px border-b border-zinc-300 bg-zinc-200 xl:grid-cols-4">
            <button
                v-for="tile in tiles"
                :key="tile.label"
                type="button"
                class="flex items-baseline gap-2 bg-white px-4 py-3 text-left hover:bg-zinc-50 focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-mare-600"
                @click="emit('filter', tile.filter)"
            >
                <span class="font-mono text-lg font-semibold tabular-nums" :class="tile.color">{{ tile.value }}</span>
                <span class="text-zinc-700">{{ tile.label }}</span>
            </button>
        </div>

        <section v-if="findings" class="max-w-4xl px-4 pt-4">
            <h3 class="font-semibold text-zinc-900">{{ tr('Network integrity check') }}</h3>
            <p v-if="!findings.length" class="mt-1.5 text-green-800">{{ tr('No anomaly detected.') }}</p>
            <template v-else>
                <p class="mt-1.5">
                    {{
                        tr('Check out the resources reported in the other cluster logs. No resource has been modified.')
                    }}
                </p>
                <ul class="mt-1.5 border-t border-zinc-200 font-mono text-[13px]">
                    <li v-for="row in findings" :key="row.id" class="border-b border-zinc-200 py-2 break-all">
                        <strong>{{ row.domain }} {{ row.id }}</strong> {{ row.step }} · {{ row.issues.join(', ') }}
                    </li>
                </ul>
            </template>
        </section>

        <section class="max-w-4xl">
            <h3 class="px-4 pt-4 pb-1.5 font-semibold text-zinc-900">{{ tr('Problems') }}</h3>
            <p v-if="!items.length" class="px-4 text-green-800">
                {{ tr('No problem open on shops and infrastructure.') }}
            </p>
            <ul v-else>
                <li
                    v-for="item in shown"
                    :key="item.key"
                    class="flex min-h-10 flex-wrap items-center gap-x-3 gap-y-1 border-b border-zinc-200 px-4 py-1.5"
                >
                    <span class="w-14 font-mono text-xs font-semibold" :class="tones[item.tone]">{{
                        names[item.tone]
                    }}</span>
                    <span class="min-w-0 grow basis-48">
                        <strong class="font-semibold break-words text-zinc-900">{{ item.title }}</strong>
                        <span class="text-zinc-700"> · {{ item.text }}</span>
                    </span>
                    <Button v-if="item.domain" size="sm" variant="secondary" @click="emit('open', item.domain)">{{
                        tr('Open')
                    }}</Button>
                    <Button v-else-if="item.tab" size="sm" variant="secondary" @click="emit('tab', item.tab)">{{
                        tr('Go')
                    }}</Button>
                </li>
            </ul>
            <Button v-if="items.length > 8" size="sm" variant="text" class="mx-4 mt-2" @click="expanded = !expanded">{{
                expanded ? tr('Show less') : tr('Mostra tutti', 'Show all') + ' (' + items.length + ')'
            }}</Button>
        </section>

        <PropertyGroup v-if="todo.length" :title="tr('Incomplete')">
            <PropertyRow v-for="entry in todo" :key="entry.domain" :label="entry.name">
                {{ entry.issues.find((issue) => issue.tone === 'info')?.text }}
                <template #actions>
                    <Button size="sm" variant="secondary" @click="emit('open', entry.domain)">{{ tr('Open') }}</Button>
                </template>
            </PropertyRow>
        </PropertyGroup>

        <PropertyGroup v-if="creations.length" :title="tr('Recent creations')">
            <PropertyRow v-for="(creation, i) in creations" :key="i" :label="creation.domain">
                <span :class="['failed', 'interrupted'].includes(creation.state) && 'text-red-700'">{{
                    creationLabels[creation.state]
                }}</span>
            </PropertyRow>
        </PropertyGroup>

        <PropertyGroup :title="tr('System')">
            <PropertyRow :label="tr('Central')">{{ release }}</PropertyRow>
            <PropertyRow label="Database">
                <span :class="centralReady ? 'text-green-800' : 'text-red-700'">{{
                    centralReady ? tr('Updated') : tr('To check')
                }}</span>
                · {{ target }} {{ tr('planned migration') }}
                <template #actions>
                    <Button size="sm" variant="secondary" @click="emit('history')">{{
                        tr('Historical updates')
                    }}</Button>
                </template>
            </PropertyRow>
            <PropertyRow v-for="node in nodes" :key="node.id" :label="node.name">
                <span :class="node.online ? 'text-green-800' : 'text-red-700'">{{
                    node.online ? tr('Reachable') : tr('Unreachable')
                }}</span>
                · {{ shopCount(node.shops) }}{{ node.maxShops ? ' su ' + node.maxShops : '' }}
                <template #actions>
                    <Button size="sm" variant="secondary" @click="emit('node', node.id)">{{ tr('Open node') }}</Button>
                </template>
            </PropertyRow>
        </PropertyGroup>
    </div>
</template>
