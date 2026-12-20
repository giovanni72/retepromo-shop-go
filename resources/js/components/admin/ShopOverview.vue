<script setup lang="ts">
import { computed, ref } from 'vue';
import { nodeIssues, type Issue, type ShopEntry, type ShopTab } from '../../composables/shopNetwork';
import { creationLabels } from '../../composables/shopProvisioning';
import { shopCount } from '../../composables/networkNodes';
import type { NodeInfo } from './NetworkNodes.vue';
import Button from '../Button.vue';
import Card from '../Card.vue';
import Icon from '../Icon.vue';
import type { IconName } from '../icons';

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
const emit = defineEmits<{ open: [domain: string]; filter: [value: string]; tab: [tab: ShopTab]; history: [] }>();

type Item = Issue & { key: string; title: string; domain?: string; tab?: ShopTab };
const items = computed<Item[]>(() => {
    const list: Item[] = [];
    if (!props.centralReady)
        list.push({
            key: 'central',
            tone: 'error',
            title: 'Database centrale',
            text: 'Migrazioni del centrale da verificare',
        });
    for (const node of props.nodes)
        for (const issue of nodeIssues(node))
            list.push({
                ...issue,
                key: 'node-' + node.id + issue.text,
                title: 'Infrastruttura',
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
        { filter: '', icon: 'home', label: 'Negozi', value: props.entries.length, tone: 'mare' },
        {
            filter: 'attention',
            icon: 'info',
            label: 'Richiedono attenzione',
            value: attention,
            tone: attention ? 'sabbia' : 'zinc',
        },
        { filter: 'errors', icon: 'warning', label: 'Con errori', value: errors, tone: errors ? 'corallo' : 'zinc' },
        { filter: 'due', icon: 'card', label: 'Contratti in scadenza', value: due, tone: due ? 'sabbia' : 'zinc' },
    ] as { filter: string; icon: IconName; label: string; value: number; tone: string }[];
});
const surfaces: Record<string, string> = {
    mare: 'border-mare-600/20 from-mare-500/15 to-mare-500/5',
    sabbia: 'border-sabbia-700/25 from-sabbia-200 to-sabbia-200/25',
    corallo: 'border-corallo-600/30 from-corallo-200 to-corallo-200/30',
    zinc: 'border-zinc-200 from-white to-white',
};
const chips: Record<string, string> = {
    mare: 'bg-mare-600',
    sabbia: 'bg-sabbia-700',
    corallo: 'bg-corallo-600',
    zinc: 'bg-zinc-400',
};
const tones = { error: 'text-red-700', warning: 'text-amber-800', info: 'text-cielo-900' };
const online = computed(() => props.nodes.filter((node) => node.online).length);
</script>

<template>
    <div class="grid gap-5 text-sm">
        <div class="grid grid-cols-2 gap-3 lg:grid-cols-4">
            <button
                v-for="tile in tiles"
                :key="tile.label"
                type="button"
                class="flex items-center gap-3 rounded-xl border bg-white bg-linear-to-br p-4 text-left shadow-xs transition-shadow hover:shadow-md focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-mare-600 sm:gap-4 sm:p-5"
                :class="surfaces[tile.tone]"
                @click="emit('filter', tile.filter)"
            >
                <span
                    class="hidden size-10 shrink-0 place-items-center rounded-xl text-white shadow-sm sm:grid"
                    :class="chips[tile.tone]"
                >
                    <Icon :name="tile.icon" />
                </span>
                <span class="min-w-0">
                    <span class="block text-2xl font-semibold tracking-tight text-zinc-950 tabular-nums sm:text-3xl">{{
                        tile.value
                    }}</span>
                    <span class="text-zinc-700">{{ tile.label }}</span>
                </span>
            </button>
        </div>

        <Card v-if="findings" title="Verifica integrità della rete" icon="list">
            <p v-if="!findings.length" class="text-green-800">Nessuna anomalia rilevata.</p>
            <template v-else>
                <p>
                    Controlla le risorse segnalate anche negli altri registri del cluster. Nessuna risorsa è stata
                    modificata.
                </p>
                <div v-for="row in findings" :key="row.id" class="border-t border-zinc-100 pt-2 break-all">
                    <strong>{{ row.domain }} {{ row.id }}</strong> {{ row.step }} · {{ row.issues.join(', ') }}
                </div>
            </template>
        </Card>

        <div class="grid items-start gap-5 xl:grid-cols-[minmax(0,1.7fr)_minmax(0,1fr)]">
            <Card
                title="Richiede attenzione"
                icon="warning"
                :description="items.length ? undefined : 'Tutto in ordine.'"
            >
                <template v-if="items.length" #actions>
                    <Button size="sm" variant="text" @click="emit('filter', 'attention')">Vedi negozi</Button>
                </template>
                <p v-if="!items.length" class="flex items-center gap-2 text-green-800">
                    <Icon name="check" size="sm" /> Nessun problema aperto su negozi e infrastruttura.
                </p>
                <ul v-else class="-my-2 divide-y divide-zinc-100">
                    <li
                        v-for="item in shown"
                        :key="item.key"
                        class="flex flex-wrap items-center gap-x-3 gap-y-1 py-2.5"
                    >
                        <Icon
                            :name="item.tone === 'error' ? 'warning' : 'info'"
                            size="sm"
                            class="shrink-0"
                            :class="tones[item.tone]"
                        />
                        <span class="min-w-0 grow">
                            <strong class="font-semibold break-words text-zinc-900">{{ item.title }}</strong>
                            <span class="text-zinc-700"> · {{ item.text }}</span>
                        </span>
                        <Button v-if="item.domain" size="sm" variant="secondary" @click="emit('open', item.domain)"
                            >Apri</Button
                        >
                        <Button v-else-if="item.tab" size="sm" variant="secondary" @click="emit('tab', item.tab)"
                            >Vai</Button
                        >
                    </li>
                </ul>
                <Button v-if="items.length > 8" size="sm" variant="text" class="w-fit" @click="expanded = !expanded">{{
                    expanded ? 'Mostra meno' : 'Mostra tutti (' + items.length + ')'
                }}</Button>
            </Card>

            <div class="grid gap-5">
                <Card title="Database" icon="layers">
                    <template #actions>
                        <span
                            class="inline-flex items-center gap-1 text-xs font-semibold"
                            :class="centralReady ? 'text-green-800' : 'text-red-700'"
                        >
                            <Icon :name="centralReady ? 'check' : 'warning'" size="sm" />
                            {{ centralReady ? 'Centrale aggiornato' : 'Da verificare' }}
                        </span>
                    </template>
                    <p class="text-zinc-700">
                        Versione {{ release }} · {{ target }} migrazioni previste. Il controllo si ripete a ogni avvio
                        del servizio.
                    </p>
                    <Button variant="text" size="sm" class="w-fit" @click="emit('history')"
                        >Storico aggiornamenti</Button
                    >
                </Card>

                <Card v-if="nodes.length" title="Nodi" icon="list">
                    <template #actions>
                        <span class="text-xs text-zinc-600 tabular-nums"
                            >{{ online }}/{{ nodes.length }} raggiungibili</span
                        >
                    </template>
                    <ul class="-my-1 grid gap-1">
                        <li v-for="node in nodes" :key="node.id" class="flex items-center justify-between gap-3 py-1">
                            <span class="flex min-w-0 items-center gap-2">
                                <span
                                    class="size-2 shrink-0 rounded-full"
                                    :class="
                                        !node.online
                                            ? 'bg-corallo-600'
                                            : node.alerts.length
                                              ? 'bg-amber-500'
                                              : 'bg-emerald-500'
                                    "
                                    aria-hidden="true"
                                />
                                <span class="truncate font-medium text-zinc-900">{{ node.name }}</span>
                            </span>
                            <span class="text-xs text-zinc-600 tabular-nums"
                                >{{ shopCount(node.shops) }}{{ node.maxShops ? ' su ' + node.maxShops : '' }}</span
                            >
                        </li>
                    </ul>
                    <Button variant="text" size="sm" class="w-fit" @click="emit('tab', 'infrastruttura')"
                        >Apri infrastruttura</Button
                    >
                </Card>

                <Card v-if="todo.length" title="Da completare" icon="checklist">
                    <ul class="-my-1 grid gap-1">
                        <li
                            v-for="entry in todo"
                            :key="entry.domain"
                            class="flex items-center justify-between gap-3 py-1"
                        >
                            <button
                                type="button"
                                class="min-w-0 truncate text-left font-medium text-mare-800 hover:underline"
                                @click="emit('open', entry.domain)"
                            >
                                {{ entry.name }}
                            </button>
                            <span class="shrink-0 text-xs text-zinc-600">{{
                                entry.issues.find((issue) => issue.tone === 'info')?.text
                            }}</span>
                        </li>
                    </ul>
                </Card>
            </div>
        </div>
    </div>
</template>
