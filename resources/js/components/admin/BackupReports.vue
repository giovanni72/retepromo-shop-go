<script setup lang="ts">
import { useRegionalFormat } from '../../composables/regionalFormat';
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';

import { computed } from 'vue';
import { backupOutcome, overdueFullBackups } from '../../composables/shopNetwork';
import type { Move, NodeInfo } from './NetworkNodes.vue';
import NodeArchives from './NodeArchives.vue';
import Card from '../Card.vue';
const formats = useRegionalFormat();

const tr = useInterfaceLanguage(messagesIT);
const props = defineProps<{ nodes: NodeInfo[]; fleet: boolean; moves: Move[]; local: string[] }>();
const overdue = computed(() =>
    Object.fromEntries(
        props.nodes.map((node) => [
            node.id,
            overdueFullBackups(node.id === 'local' ? props.local : node.domains, node.backups),
        ]),
    ),
);

const decimal = new Intl.NumberFormat(formats.locale.value, { maximumFractionDigits: 2 });
const kinds: Record<string, string> = {
    repository: tr('Deposito non raggiungibile', 'Repository unreachable'),
    full: tr('Completo', 'Full'),
    database: 'Database',
    registry: tr('Registro SaaS', 'SaaS registry'),
};
const states: Record<string, string> = {
    off: tr('Non configurato', 'Not configured'),
    invalid: tr('Configurazione non valida', 'Invalid configuration'),
    waiting: tr('In attesa di verifica', 'Awaiting verification'),
    online: tr('Reachable'),
    error: tr('Unreachable'),
};
const outcomes = {
    ok: { label: tr('Verified'), class: 'bg-emerald-50 text-emerald-800' },
    running: { label: tr('In progress or interrupted'), class: 'bg-amber-50 text-amber-800' },
    error: { label: tr('Error'), class: 'bg-red-50 text-red-700' },
};
const when = (value: string) =>
    new Date(value).toLocaleString(formats.locale.value, {
        dateStyle: 'short',
        timeStyle: 'short',
        timeZone: formats.zone.value,
    });
</script>

<template>
    <Card
        v-for="node in nodes"
        :key="node.id"
        :title="tr('Backup programmati', 'Scheduled backups') + ' · ' + node.name"
        icon="layers"
        class="min-w-0 text-sm wrap-anywhere"
    >
        <template #actions>
            <span
                class="shrink-0 rounded-full px-2.5 py-1 text-xs font-semibold"
                :class="node.online ? 'bg-emerald-50 text-emerald-800' : 'bg-red-50 text-red-700'"
                >{{ node.online ? tr('Reachable') : tr('Unreachable') }}</span
            >
        </template>
        <div v-if="node.resources?.box" class="mb-4 flex flex-wrap items-center gap-3 rounded-lg bg-zinc-50 p-3">
            <strong :class="node.resources.box.state === 'online' ? 'text-emerald-800' : 'text-red-700'"
                >Storage Box · {{ states[node.resources.box.state] }}</strong
            >
            <span
                v-if="node.resources.box.integrity"
                :class="node.resources.box.integrity.status === 'error' ? 'text-red-700' : ''"
                >Restic · check --read-data ·
                {{
                    node.resources.box.integrity.status === 'ok'
                        ? when(node.resources.box.integrity.at)
                        : (states[node.resources.box.integrity.status] ?? tr('Error'))
                }}</span
            >
            <p v-if="node.resources.box.late?.length" class="w-full break-words text-red-700" role="alert">
                {{ tr('Copie in ritardo o mancanti', 'Late or missing backups') }} ·
                {{ node.resources.box.late.join(' · ') }}
            </p>
            <span v-if="node.resources.box.totalKiB"
                >{{ decimal.format(node.resources.box.freeKiB / 1048576) }} /
                {{ decimal.format(node.resources.box.totalKiB / 1048576) }} GiB ·
                {{ tr('Spazio libero', 'Free space') }}</span
            >
            <span v-else>{{ tr('Quota non disponibile', 'Quota unavailable') }}</span>
            <span v-if="node.resources.box.checked && !node.resources.box.checked.startsWith('0001')">{{
                when(node.resources.box.checked)
            }}</span>
        </div>
        <p
            v-if="node.resources?.wal"
            class="mb-3 text-xs"
            :class="node.resources.wal.error ? 'text-red-700' : 'text-zinc-600'"
        >
            PostgreSQL WAL ·
            {{
                node.resources.wal.error
                    ? tr('Error')
                    : !node.resources.wal.enabled
                      ? tr('Non configurato', 'Not configured')
                      : node.resources.wal.archived
                        ? when(node.resources.wal.archived)
                        : tr('In attesa di verifica', 'Awaiting verification')
            }}
        </p>
        <p v-if="overdue[node.id]?.length" class="mb-3 rounded-lg bg-amber-50 p-3 text-amber-900">
            {{ tr('No complete backups verified in the last 26 hours for') }} {{ overdue[node.id].join(', ') }}.
        </p>
        <p v-if="!node.backups?.length" class="rounded-lg bg-zinc-50 p-4 text-zinc-600">
            {{ tr('No report available.') }}
        </p>
        <ul v-else class="divide-y divide-zinc-200">
            <li v-for="b in node.backups" :key="b.domain + b.kind" class="grid min-w-0 gap-3 py-4 first:pt-0 last:pb-0">
                <div class="flex flex-wrap items-center justify-between gap-2">
                    <div class="flex min-w-0 flex-wrap items-center gap-2">
                        <strong class="font-semibold text-zinc-900">{{
                            b.domain === '@registry' ? tr('SaaS registry') : b.domain
                        }}</strong>
                        <span
                            v-if="b.domain !== '@registry' || b.kind !== 'registry'"
                            class="rounded-md bg-zinc-100 px-2 py-1 text-xs font-medium text-zinc-700"
                            >{{ kinds[b.kind] ?? b.kind }}</span
                        >
                    </div>
                    <span
                        class="rounded-full px-2.5 py-1 text-xs font-semibold"
                        :class="outcomes[backupOutcome(b)].class"
                        >{{ outcomes[backupOutcome(b)].label }}</span
                    >
                </div>
                <dl class="grid grid-cols-2 gap-3 rounded-lg bg-zinc-50 p-3 tabular-nums md:grid-cols-4">
                    <div>
                        <dt class="text-xs text-zinc-600">{{ tr('Starting') }}</dt>
                        <dd class="mt-1 font-medium">{{ when(b.started) }}</dd>
                    </div>
                    <div>
                        <dt class="text-xs text-zinc-600">{{ tr('End') }}</dt>
                        <dd class="mt-1 font-medium">{{ b.finished ? when(b.finished) : '—' }}</dd>
                    </div>
                    <div>
                        <dt class="text-xs text-zinc-600">{{ tr('Verified') }}</dt>
                        <dd class="mt-1 font-medium">{{ b.verified ? when(b.verified) : '—' }}</dd>
                    </div>
                    <div>
                        <dt class="text-xs text-zinc-600">{{ tr('Size') }}</dt>
                        <dd class="mt-1 font-medium">
                            {{ b.verified || b.bytes ? decimal.format(b.bytes / 1048576) + ' MiB' : '—' }}
                        </dd>
                    </div>
                </dl>
                <details v-if="b.snapshot" class="text-xs text-zinc-600">
                    <summary class="w-fit cursor-pointer font-medium text-mare-800">{{ tr('Snapshot ID') }}</summary>
                    <code class="mt-2 block select-all break-all">{{ b.snapshot }}</code>
                </details>
            </li>
        </ul>
        <NodeArchives v-if="node.online" :node="node.id" :fleet="fleet" :moves="moves" />
    </Card>
</template>
