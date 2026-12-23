<script setup lang="ts">
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';

import { planVersion } from '../../composables/shopNetwork';
import { computed } from 'vue';
import { groupByNode, nodeIssues, type ShopEntry, type ShopTab, type ShopView } from '../../composables/shopNetwork';
import type { NodeInfo } from './NetworkNodes.vue';
import Alert from '../Alert.vue';
import Button from '../Button.vue';
import Icon from '../Icon.vue';
import type { IconName } from '../icons';

const tr = useInterfaceLanguage(messagesIT);
const props = defineProps<{
    entries: ShopEntry[];
    visible: ShopEntry[];
    nodes: NodeInfo[];
    views: ShopView[];
    view: ShopTab;
    shop: string;
    node: string;
    fleet: boolean;
    loading: boolean;
    error: string;
}>();
const emit = defineEmits<{ view: [tab: ShopTab]; shop: [domain: string]; node: [id: string]; reload: [] }>();
const filter = defineModel<string>('filter', { default: '' });

const versions = computed(
    () =>
        new Map(
            props.entries
                .filter((e) => planVersion(e))
                .map((e) => [planVersion(e), e.plan + ' · rev. ' + planVersion(e).split(':')[2]]),
        ),
);
const filtering = computed(() => props.visible.length !== props.entries.length);
const groups = computed(() =>
    groupByNode(props.visible, props.nodes).filter((group) => !filtering.value || group.entries.length),
);
const statuses = computed(() => [...new Set(props.entries.map((entry) => entry.status))].sort());
const marks = {
    error: { text: 'E', title: tr('Error'), color: 'text-red-700' },
    warning: { text: '!', title: tr('Notice'), color: 'text-amber-800' },
    info: { text: 'i', title: tr('Incomplete'), color: 'text-mare-800' },
};
const icons: Record<string, IconName> = {
    panoramica: 'dashboard',
    infrastruttura: 'layers',
    spazio: 'image',
    backup: 'refresh',
    attivita: 'list',
};
const nodeMark = (id: string) => {
    const node = props.nodes.find((item) => item.id === id);
    const issues = node ? nodeIssues(node) : [];
    return (['error', 'warning', 'info'] as const).find((tone) => issues.some((issue) => issue.tone === tone));
};

function move(event: KeyboardEvent) {
    const step = { ArrowDown: 1, ArrowUp: -1 }[event.key];
    if (!step || !(event.target instanceof HTMLButtonElement)) return;
    const rows = [
        ...(event.currentTarget as HTMLElement).querySelectorAll<HTMLButtonElement>('[data-row]:not(:disabled)'),
    ];
    const next = rows[rows.indexOf(event.target) + step];
    if (!next) return;
    event.preventDefault();
    next.focus();
}
</script>

<template>
    <nav :aria-label="tr('Shops and infrastructure')" class="py-2" @keydown="move">
        <ul class="border-b border-zinc-300 pb-2">
            <li v-for="item in views" :key="item.id">
                <button
                    type="button"
                    data-row
                    class="tree-row px-3"
                    :disabled="item.disabled"
                    :aria-current="view === item.id && !node ? 'page' : undefined"
                    @click="emit('view', item.id)"
                >
                    <Icon :name="icons[item.id]" size="sm" class="shrink-0 text-zinc-500" />
                    <span class="grow">{{ item.label }}</span>
                    <span v-if="item.error" class="font-mono font-semibold text-red-700" :title="tr('Error')"
                        >E<span class="sr-only">rrore</span></span
                    >
                </button>
            </li>
        </ul>

        <div class="flex items-center gap-1.5 px-3 pt-2 pb-1">
            <select
                v-model="filter"
                class="form-field h-8 min-w-0 grow px-2 text-xs"
                :aria-label="tr('Filter by state')"
            >
                <option value="">{{ tr('All statuses') }}</option>
                <option value="attention">{{ tr('Request attention') }}</option>
                <option value="errors">{{ tr('With errors') }}</option>
                <option value="trial">{{ tr('Trial') }}</option>
                <option value="renewal">{{ tr('Change to renewal') }}</option>
                <option value="excess">{{ tr('Limits exceeded') }}</option>
                <option value="anomaly">{{ tr('Anomalous subscription') }}</option>
                <option v-for="[key, label] in versions" :key="key" :value="key">{{ label }}</option>
                <option value="due">{{ tr('Contracts expiry') }}</option>
                <option v-for="status in statuses" :key="status" :value="'status:' + status">{{ status }}</option>
            </select>
            <Button
                v-if="fleet"
                size="sm"
                variant="secondary"
                icon="refresh"
                :aria-label="tr('Update list of shops')"
                :title="tr('Update list of shops')"
                :disabled="loading"
                @click="emit('reload')"
            />
            <span role="status" class="text-xs whitespace-nowrap text-zinc-600 tabular-nums"
                >{{ visible.length }}/{{ entries.length }}<span class="sr-only"> {{ tr('stores') }}</span></span
            >
        </div>
        <Alert v-if="error" tone="error" class="mx-3 my-2">{{ error }}</Alert>

        <ul>
            <li v-for="group in groups" :key="group.id" class="pb-1">
                <button
                    type="button"
                    data-row
                    class="tree-row px-3 font-semibold"
                    :disabled="!group.known"
                    :aria-current="node === group.id ? 'page' : undefined"
                    @click="emit('node', group.id)"
                >
                    <span class="grow break-words">{{ group.name }}</span>
                    <span
                        v-if="nodeMark(group.id)"
                        class="font-mono"
                        :class="marks[nodeMark(group.id)!].color"
                        :title="marks[nodeMark(group.id)!].title"
                        ><span aria-hidden="true">{{ marks[nodeMark(group.id)!].text }}</span
                        ><span class="sr-only">{{ marks[nodeMark(group.id)!].title }}</span></span
                    >
                    <span class="font-normal text-zinc-600 tabular-nums">{{ group.entries.length }}</span>
                </button>
                <ul>
                    <li v-for="entry in group.entries" :key="entry.domain">
                        <button
                            type="button"
                            data-row
                            class="tree-row pr-3 pl-7 font-mono text-[12.5px]"
                            :aria-current="shop === entry.domain ? 'page' : undefined"
                            :aria-label="tr('Apri', 'Open') + ' ' + entry.name + ' · ' + entry.domain"
                            :title="[entry.name, ...entry.issues.map((issue) => issue.text)].join(' · ')"
                            @click="emit('shop', entry.domain)"
                        >
                            <span class="min-w-0 grow truncate">{{ entry.domain }}</span>
                            <span
                                v-if="entry.tone !== 'ok'"
                                aria-hidden="true"
                                class="font-semibold"
                                :class="marks[entry.tone].color"
                                >{{ marks[entry.tone].text }}</span
                            >
                        </button>
                    </li>
                </ul>
            </li>
        </ul>
        <p v-if="!visible.length" class="px-3 py-2 text-zinc-600">
            {{
                entries.length
                    ? tr('No shop with these filters.')
                    : loading
                      ? tr('Loading…')
                      : tr('No store. Create one with New store.')
            }}
        </p>
    </nav>
</template>
