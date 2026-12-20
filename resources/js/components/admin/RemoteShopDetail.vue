<script setup lang="ts">
import { computed } from 'vue';
import type { FleetRow } from '../../composables/fleetDirectory';
import { fleetStatus, rowIssues } from '../../composables/shopNetwork';
import RemoteShop from './RemoteShop.vue';
import ShopHeader from './ShopHeader.vue';
import Alert from '../Alert.vue';
import Badge from '../Badge.vue';
import Card from '../Card.vue';

const props = defineProps<{
    row: FleetRow;
    nodeName: string;
    labels: Record<string, string>;
    available: string[];
}>();
const emit = defineEmits<{ back: []; changed: [] }>();

const issues = computed(() => rowIssues(props.row).filter((issue) => issue.tone !== 'info'));
const manageable = computed(() => !props.row.stale && !props.row.moving && !!props.row.reference);
const mib = (n: number) => (n / 1048576).toLocaleString('it-IT', { maximumFractionDigits: 2 }) + ' MiB';
const date = (v: string | null | undefined) =>
    v && !v.startsWith('0001') ? new Date(v).toLocaleString('it-IT', { dateStyle: 'short', timeStyle: 'short' }) : '—';
</script>

<template>
    <article
        :id="'shop-' + row.reference"
        tabindex="-1"
        class="grid scroll-mt-24 gap-5 text-sm outline-none"
        :aria-label="'Dettaglio di ' + (row.name || row.domain)"
    >
        <ShopHeader
            :name="row.name"
            :domain="row.domain"
            :node="nodeName + ' · ' + row.release + ' · gen. ' + (row.generation || '—')"
            @back="emit('back')"
        >
            <Badge
                dot
                :variant="row.stale || row.moving ? 'sabbia' : row.status === 'active' ? 'primary' : 'secondary'"
                >{{ fleetStatus(row) }}</Badge
            >
        </ShopHeader>

        <Alert v-if="issues.length" :tone="issues.some((issue) => issue.tone === 'error') ? 'error' : 'warning'">
            {{ issues.map((issue) => issue.text).join(' · ') }}
        </Alert>

        <div class="grid items-start gap-5 xl:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
            <Card title="Riepilogo" icon="home">
                <dl class="grid gap-x-6 gap-y-4 sm:grid-cols-2">
                    <div class="min-w-0">
                        <dt class="text-xs text-zinc-600">Proprietario</dt>
                        <dd class="mt-1 font-medium break-all text-zinc-900">{{ row.email || '—' }}</dd>
                    </div>
                    <div class="min-w-0">
                        <dt class="text-xs text-zinc-600">Piano</dt>
                        <dd class="mt-1 font-medium text-zinc-900">
                            {{ row.contract.plan || 'Nessun piano' }}
                            <span class="block text-xs font-normal text-zinc-600"
                                >{{ row.commercial || 'Contratto da assegnare' }} {{ row.contract.ends }}</span
                            >
                        </dd>
                    </div>
                    <div class="min-w-0">
                        <dt class="text-xs text-zinc-600">Moduli</dt>
                        <dd class="mt-1 flex flex-wrap gap-1.5">
                            <Badge v-for="id in row.modules ?? []" :key="id" variant="cielo">{{
                                labels[id] ?? id
                            }}</Badge>
                            <span v-if="!row.modules?.length" class="text-zinc-700">Solo funzioni base</span>
                        </dd>
                    </div>
                    <div class="min-w-0">
                        <dt class="text-xs text-zinc-600">Spazio media</dt>
                        <dd class="mt-1 font-medium text-zinc-900">
                            {{ row.space ? mib(row.space.used) : '—' }}
                            <span v-if="row.space?.limit" class="font-normal text-zinc-600">
                                su {{ mib(row.space.limit) }}</span
                            >
                        </dd>
                    </div>
                    <div class="min-w-0">
                        <dt class="text-xs text-zinc-600">Ultimo backup locale</dt>
                        <dd class="mt-1 font-medium text-zinc-900">{{ date(row.backup) }}</dd>
                    </div>
                    <div class="min-w-0">
                        <dt class="text-xs text-zinc-600">Ultima lettura dal nodo</dt>
                        <dd class="mt-1 font-medium text-zinc-900">{{ date(row.seen) }}</dd>
                    </div>
                </dl>
            </Card>

            <Card v-if="row.load" title="Carico e database" icon="trend-up">
                <dl class="grid grid-cols-2 gap-x-6 gap-y-4 tabular-nums sm:grid-cols-3">
                    <template v-if="!row.load.end.startsWith('0001')">
                        <div>
                            <dt class="text-xs text-zinc-600">Richieste in 30 s</dt>
                            <dd class="mt-1 font-medium">{{ row.load.requests }}</dd>
                        </div>
                        <div>
                            <dt class="text-xs text-zinc-600">Rifiutate</dt>
                            <dd class="mt-1 font-medium">{{ row.load.rejected }}</dd>
                        </div>
                        <div>
                            <dt class="text-xs text-zinc-600">P95</dt>
                            <dd class="mt-1 font-medium">
                                {{ row.load.requests ? (row.load.p95 / 1000).toFixed(1) + ' ms' : '—' }}
                            </dd>
                        </div>
                    </template>
                    <div>
                        <dt class="text-xs text-zinc-600">Database</dt>
                        <dd class="mt-1 font-medium">{{ mib(row.load.database) }}</dd>
                    </div>
                    <div>
                        <dt class="text-xs text-zinc-600">Connessioni</dt>
                        <dd class="mt-1 font-medium">{{ row.load.connections }}</dd>
                    </div>
                    <div>
                        <dt class="text-xs text-zinc-600">Lavori in coda</dt>
                        <dd class="mt-1 font-medium">{{ row.load.jobs }}</dd>
                    </div>
                    <div>
                        <dt class="text-xs text-zinc-600">Ordini 24 h</dt>
                        <dd class="mt-1 font-medium">{{ row.load.orders }}</dd>
                    </div>
                    <div>
                        <dt class="text-xs text-zinc-600">Importazioni</dt>
                        <dd class="mt-1 font-medium">{{ row.load.imports }}</dd>
                    </div>
                    <div>
                        <dt class="text-xs text-zinc-600">Lavori falliti</dt>
                        <dd class="mt-1 font-medium" :class="row.load.failed ? 'text-red-700' : ''">
                            {{ row.load.failed }}
                        </dd>
                    </div>
                </dl>
                <p class="text-xs text-zinc-600">Rilevato il {{ date(row.load.at) }}</p>
            </Card>
        </div>

        <Card
            title="Gestione remota"
            description="Le operazioni vengono eseguite sul nodo che ospita il negozio."
            icon="settings"
        >
            <RemoteShop
                v-if="manageable"
                :key="row.node + row.reference + row.generation"
                :shop="row"
                :labels="labels"
                :available="available"
                @changed="emit('changed')"
            />
            <p v-else class="text-zinc-600">
                {{
                    row.moving
                        ? 'Gestione sospesa durante il trasferimento.'
                        : 'Gestione disponibile quando il nodo torna raggiungibile.'
                }}
            </p>
        </Card>
    </article>
</template>
