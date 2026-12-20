<script setup lang="ts">
import { backupOutcome } from '../../composables/shopNetwork';
import type { Move, NodeInfo } from './NetworkNodes.vue';
import NodeArchives from './NodeArchives.vue';
import Card from '../Card.vue';

defineProps<{ nodes: NodeInfo[]; fleet: boolean; moves: Move[] }>();

const decimal = new Intl.NumberFormat('it-IT', { maximumFractionDigits: 2 });
const kinds: Record<string, string> = {
    repository: 'Deposito non raggiungibile',
    full: 'Completo',
    database: 'Database',
    registry: 'Registro SaaS',
};
const outcomes = {
    ok: { label: 'Verificato', class: 'text-green-800' },
    running: { label: 'In corso o interrotto', class: 'text-amber-800' },
    error: { label: 'Errore', class: 'text-red-700' },
};
const when = (value: string) => new Date(value).toLocaleString('it-IT', { dateStyle: 'short', timeStyle: 'short' });
</script>

<template>
    <Card
        v-for="node in nodes"
        :key="node.id"
        :title="'Backup programmati · ' + node.name"
        icon="layers"
        class="text-sm"
    >
        <template #actions>
            <span class="text-xs font-semibold" :class="node.online ? 'text-emerald-700' : 'text-red-700'">{{
                node.online ? 'Raggiungibile' : 'Irraggiungibile'
            }}</span>
        </template>
        <p v-if="!node.backups?.length" class="text-zinc-600">Nessun rapporto disponibile.</p>
        <ul v-else class="-my-2 divide-y divide-zinc-100">
            <li
                v-for="b in node.backups"
                :key="b.domain + b.kind"
                class="grid gap-1 py-2.5 sm:grid-cols-[minmax(0,1.4fr)_minmax(0,1fr)_auto] sm:items-center sm:gap-4"
            >
                <span class="min-w-0">
                    <strong class="font-semibold break-all text-zinc-900">{{
                        b.domain === '@registry' ? 'Registro SaaS' : b.domain
                    }}</strong>
                    <span v-if="b.domain !== '@registry'" class="text-zinc-600"> · {{ kinds[b.kind] ?? b.kind }}</span>
                </span>
                <span class="text-xs text-zinc-600">
                    Avviato {{ when(b.started) }}
                    <template v-if="b.verified">
                        · ripristino di prova {{ when(b.verified) }} · {{ decimal.format(b.bytes / 1048576) }} MiB
                    </template>
                </span>
                <span class="text-xs font-semibold" :class="outcomes[backupOutcome(b)].class">{{
                    outcomes[backupOutcome(b)].label
                }}</span>
                <code v-if="b.snapshot" class="text-xs break-all text-zinc-500 sm:col-span-3">{{ b.snapshot }}</code>
            </li>
        </ul>
        <NodeArchives v-if="node.online" :node="node.id" :fleet="fleet" :moves="moves" />
    </Card>
</template>
