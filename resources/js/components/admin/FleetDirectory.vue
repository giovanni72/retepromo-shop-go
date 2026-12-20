<script setup lang="ts">
import RemoteShop from './RemoteShop.vue';
import type { Contract } from '../../composables/shopProvisioning';
import { computed, ref, watch, onMounted, onUnmounted } from 'vue';
import type { NodeInfo } from './NetworkNodes.vue';
import { jsonRequest } from '../../types/requests';
import Card from '../Card.vue';
import Button from '../Button.vue';
import Alert from '../Alert.vue';
type Row = {
    domain: string;
    node: string;
    name: string;
    email: string;
    generation: number;
    reference: string;
    release: string;
    status: string;
    storefront: string;
    modules: string[] | null;
    contract: Contract;
    revision: number;
    commercial: string;
    space: { used: number; limit: number } | null;
    load?: {
        at: string;
        end: string;
        requests: number;
        rejected: number;
        p95: number;
        orders: number;
        imports: number;
        database: number;
        connections: number;
        jobs: number;
        failed: number;
    } | null;
    backup: string | null;
    seen: string;
    stale: boolean;
    moving: boolean;
};
const props = defineProps<{ nodes: NodeInfo[]; available: string[]; labels: Record<string, string> }>();
const rows = ref<Row[]>([]),
    error = ref(''),
    search = ref(''),
    node = ref(''),
    state = ref(''),
    busy = ref(false);
let request: AbortController | undefined;
async function load() {
    request?.abort();
    const controller = new AbortController();
    request = controller;
    busy.value = true;
    try {
        const result = await jsonRequest<Row[]>('/admin/shops/directory', 'get', undefined, controller.signal);
        if (!controller.signal.aborted) {
            rows.value = result;
            error.value = '';
        }
    } catch {
        if (!controller.signal.aborted) error.value = 'Inventario non aggiornato. Verifica la connessione.';
    } finally {
        if (!controller.signal.aborted) busy.value = false;
    }
}
watch(() => props.nodes, load);
onMounted(load);
onUnmounted(() => request?.abort());
const status = (r: Row) =>
    r.moving
        ? 'Trasferimento'
        : r.stale
          ? 'Da verificare'
          : r.storefront === 'suspended'
            ? 'Sospeso'
            : r.storefront === 'maintenance'
              ? 'Manutenzione'
              : (
                    {
                        active: 'Attivo',
                        setup: 'Da configurare',
                        assisted: 'Assistenza',
                        unavailable: 'Indisponibile',
                    } as Record<string, string>
                )[r.status] || 'Da verificare';
const modules = (r: Row) => (r.modules ?? []).map((id) => props.labels[id] || id).join(', ');
const filtered = computed(() =>
    rows.value.filter(
        (r) =>
            (!node.value || r.node === node.value) &&
            (!state.value || state.value === status(r)) &&
            [r.domain, r.name, r.email, r.contract.plan, r.commercial, r.contract.ends, modules(r)]
                .join(' ')
                .toLowerCase()
                .includes(search.value.trim().toLowerCase()),
    ),
);
const mib = (n: number) => (n / 1048576).toLocaleString('it-IT', { maximumFractionDigits: 2 }) + ' MiB';
const date = (v: string | null) => (v && !v.startsWith('0001') ? new Date(v).toLocaleString('it-IT') : '—');
</script>
<template>
    <Card title="Tutti i negozi della rete" icon="list" class="text-sm">
        <div class="flex flex-wrap items-center gap-2">
            <input
                v-model="search"
                class="form-field max-w-sm"
                aria-label="Cerca nella rete"
                placeholder="Dominio, cliente, piano, scadenza o modulo"
            />
            <select v-model="node" class="form-field max-w-48" aria-label="Filtra per VPS">
                <option value="">Tutti i VPS</option>
                <option v-for="n in nodes" :key="n.id" :value="n.id">{{ n.name }}</option>
            </select>
            <select v-model="state" class="form-field max-w-48" aria-label="Stato negozio">
                <option value="">Tutti gli stati</option>
                <option v-for="s in new Set(rows.map(status))" :key="s">{{ s }}</option>
            </select>
            <Button size="sm" variant="secondary" :disabled="busy" @click="load">Aggiorna elenco</Button>
            <span role="status">{{ filtered.length }} di {{ rows.length }}</span>
        </div>
        <Alert v-if="error" tone="error">{{ error }}</Alert>
        <article v-for="r in filtered" :key="r.domain" class="mt-3 border-t border-zinc-200 pt-3">
            <div class="flex flex-wrap gap-3">
                <strong>{{ r.name || r.domain }}</strong><span>{{ r.domain }}</span
                ><span>{{ r.node }} · {{ r.release }} · gen. {{ r.generation || '—' }}</span
                ><strong :class="r.stale ? 'text-amber-800' : ''">{{ status(r) }}</strong>
            </div>
            <div class="mt-2 grid gap-2 sm:grid-cols-2 lg:grid-cols-3">
                <p>
                    {{ r.email }} · {{ r.contract.plan || 'Piano da assegnare' }} {{ r.commercial }}
                    {{ r.contract.ends }}
                </p>
                <p>
                    {{ modules(r) || 'Funzioni base' }} · Media {{ r.space ? mib(r.space.used) : '—' }}
                    {{ r.space?.limit ? 'su ' + mib(r.space.limit) : '' }}
                </p>
                <p>Ultimo backup locale {{ date(r.backup) }}<br />Lettura {{ date(r.seen) }}</p>
            </div>
            <div v-if="r.load" class="mt-2 text-sm text-zinc-600">
                <p v-if="!r.load.end.startsWith('0001')">
                    Traffico in 30 s · {{ r.load.requests }} richieste · {{ r.load.rejected }} rifiutate · P95
                    {{ r.load.requests ? (r.load.p95 / 1000).toFixed(1) + ' ms' : '—' }} · {{ date(r.load.end) }}
                </p>
                <p>
                    Database {{ mib(r.load.database) }} · {{ r.load.connections }} connessioni ·
                    {{ r.load.jobs }} lavori in coda · {{ r.load.imports }} importazioni · Ultime 24 ore ·
                    {{ r.load.orders }} ordini e {{ r.load.failed }} lavori falliti · {{ date(r.load.at) }}
                </p>
            </div>
            <RemoteShop
                v-if="!error && !r.stale && !r.moving && r.node !== 'local' && r.reference"
                :key="r.node + r.reference + r.generation"
                :shop="r"
                :labels="labels"
                :available="available"
                @changed="load"
            />
        </article>
    </Card>
</template>
