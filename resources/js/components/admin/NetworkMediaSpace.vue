<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue';
import type { Store } from '../../composables/shopProvisioning';
import { shopCount } from '../../composables/networkNodes';
import { jsonRequest } from '../../types/requests';
import { mediaSize, spaceSummary, type Space } from '../dashboard/mediaSpace';
import Button from '../Button.vue';
import Icon from '../Icon.vue';

const props = defineProps<{ stores: Store[] }>();
defineEmits<{ manage: [reference: string] }>();
const samples = ref<Record<string, Space | null>>({});
const loading = ref(true);
const query = ref('');
const filter = ref('all');
const page = ref(1);
const pageSize = 10;
const references = computed(() => props.stores.map((s) => s.reference));
let controller: AbortController | undefined;
async function load() {
    controller?.abort();
    controller = new AbortController();
    const { signal } = controller;
    const refs = references.value;
    loading.value = true;
    samples.value = {};
    for (let i = 0; i < refs.length; i += 20) {
        const batch = refs.slice(i, i + 20);
        let data: Record<string, Space | null> = {};
        try {
            data = await jsonRequest<Record<string, Space | null>>(
                '/admin/shops/media-space?references=' + batch.join(','),
                'get',
                undefined,
                signal,
            );
        } catch {
            if (signal.aborted) return;
        }
        if (signal.aborted) return;
        for (const ref of batch) samples.value[ref] = data?.[ref] ?? null;
    }
    loading.value = false;
}
onMounted(load);
onUnmounted(() => controller?.abort());
watch(references, load);

const labels = {
    over: 'Quota superata',
    full: 'Spazio esaurito',
    warning: 'In esaurimento',
    normal: 'Regolare',
    unlimited: 'Senza limite',
    missing: 'Non disponibile',
    pending: 'In attesa',
};
const rank = { over: 0, full: 1, warning: 2, missing: 3, normal: 4, unlimited: 5, pending: 6 };
const rows = computed(() =>
    props.stores.map((store) => {
        const space = samples.value[store.reference];
        const summary = space && spaceSummary(space);
        const state: keyof typeof labels = summary?.state ?? (space === null ? 'missing' : 'pending');
        return { store, space, summary, state, blocked: state === 'over' || state === 'full' } as const;
    }),
);
const warning = computed(() => rows.value.filter((row) => row.state === 'warning').length);
const blocked = computed(() => rows.value.filter((row) => row.blocked).length);
const missing = computed(() => rows.value.filter((row) => row.state === 'missing').length);
const filtered = computed(() => {
    const text = query.value.trim().toLowerCase();
    const matches = rows.value.filter(({ store, state, blocked }) => {
        if (text && !(store.name + ' ' + store.domain).toLowerCase().includes(text)) return false;
        if (filter.value === 'alerts') return blocked || state === 'warning';
        return filter.value === 'all' || filter.value === state;
    });
    if (!loading.value)
        matches.sort((a, b) => rank[a.state] - rank[b.state] || (b.summary?.percent ?? 0) - (a.summary?.percent ?? 0));
    return matches;
});
const pages = computed(() => Math.max(1, Math.ceil(filtered.value.length / pageSize)));
const current = computed(() => filtered.value.slice((page.value - 1) * pageSize, page.value * pageSize));
watch([query, filter], () => {
    page.value = 1;
});
watch(pages, (count) => {
    page.value = Math.min(page.value, count);
});
</script>
<template>
    <section class="surface-frame min-w-0 overflow-hidden text-sm" aria-labelledby="network-media-title">
        <header class="flex flex-wrap items-center justify-between gap-3 p-5">
            <div>
                <h2 id="network-media-title" class="flex items-center gap-2 text-base font-semibold text-zinc-900">
                    <Icon name="folder" class="text-mare-700" />Spazio media dei negozi locali
                </h2>
                <p class="mt-1 text-xs text-zinc-600">
                    Inclusi cestino e formati generati. Escluse le foto condivise del catalogo centrale.
                </p>
            </div>
            <Button icon="refresh" size="sm" variant="secondary" :disabled="loading" @click="load"
                >Aggiorna consumi</Button
            >
        </header>
        <div class="flex flex-wrap items-center gap-x-4 gap-y-2 px-5 pb-4 font-medium tabular-nums" role="status">
            <span>{{ shopCount(stores.length) }}</span>
            <span :class="warning ? 'text-amber-800' : 'text-zinc-600'">{{ warning }} in esaurimento (dal 90%)</span>
            <span :class="blocked ? 'text-red-700' : 'text-zinc-600'">{{ blocked }} con quota esaurita o superata</span>
            <span v-if="missing">{{ missing }} non disponibili</span>
            <span v-if="loading" class="text-zinc-600"
                >Lettura in corso… {{ Object.keys(samples).length }} / {{ stores.length }}</span
            >
        </div>
        <div class="flex flex-wrap gap-3 px-5 pb-4">
            <input
                type="search"
                v-model="query"
                class="form-field sm:max-w-xs"
                placeholder="Cerca per nome o dominio"
                aria-label="Cerca per nome o dominio"
            />
            <select v-model="filter" class="form-field sm:max-w-xs" aria-label="Filtra per consumo">
                <option value="all">Tutti i negozi</option>
                <option value="alerts">Dal 90% in su ({{ warning + blocked }})</option>
                <option value="missing">Non disponibili ({{ missing }})</option>
                <option value="unlimited">Senza limite</option>
            </select>
        </div>
        <div class="max-h-[32rem] overflow-auto">
            <div
                class="sticky top-0 hidden grid-cols-[1.5fr_1fr_1fr_1fr_1.4fr] gap-3 border-y border-zinc-200 bg-zinc-50 px-5 py-2 text-xs font-medium text-zinc-600 lg:grid"
                aria-hidden="true"
            >
                <span>Negozio</span><span>Occupato</span><span>Disponibile</span><span>Quota totale</span
                ><span>Stato</span>
            </div>
            <ul class="divide-y divide-zinc-100">
                <li
                    v-for="row in current"
                    :key="row.store.reference"
                    class="grid items-center gap-3 px-5 py-3 lg:grid-cols-[1.5fr_1fr_1fr_1fr_1.4fr]"
                >
                    <button
                        class="min-w-0 text-left break-all text-mare-800 hover:underline"
                        @click="$emit('manage', row.store.reference)"
                    >
                        <strong class="block">{{ row.store.name }}</strong
                        ><span class="text-xs text-zinc-600">{{ row.store.domain }}</span>
                    </button>
                    <dl class="grid grid-cols-2 gap-3 tabular-nums sm:grid-cols-3 lg:contents">
                        <div>
                            <dt class="text-xs text-zinc-500 lg:sr-only">Occupato</dt>
                            <dd>{{ row.space ? mediaSize(row.space.used) : '—' }}</dd>
                        </div>
                        <div>
                            <dt class="text-xs text-zinc-500 lg:sr-only">Disponibile</dt>
                            <dd>
                                {{
                                    row.summary
                                        ? row.summary.available === null
                                            ? 'Senza limite'
                                            : mediaSize(row.summary.available)
                                        : '—'
                                }}
                            </dd>
                        </div>
                        <div>
                            <dt class="text-xs text-zinc-500 lg:sr-only">Quota totale</dt>
                            <dd>
                                {{ row.space ? (row.space.limit ? mediaSize(row.space.limit) : 'Senza limite') : '—' }}
                            </dd>
                        </div>
                    </dl>
                    <div
                        class="text-xs font-medium"
                        :class="
                            row.blocked ? 'text-red-700' : row.state === 'warning' ? 'text-amber-800' : 'text-zinc-700'
                        "
                    >
                        <div class="flex flex-wrap justify-between gap-1">
                            <span>{{ labels[row.state] }}</span>
                            <span v-if="row.space && row.state === 'over'"
                                >+{{ mediaSize(row.space.used - row.space.limit) }}</span
                            >
                            <span v-else-if="row.summary?.percent != null">{{ row.summary.percent }}%</span>
                        </div>
                        <div
                            v-if="row.summary?.percent != null"
                            class="mt-1.5 h-1.5 overflow-hidden rounded-full bg-zinc-100"
                        >
                            <div
                                class="h-full rounded-full"
                                :class="
                                    row.blocked
                                        ? 'bg-red-600'
                                        : row.state === 'warning'
                                          ? 'bg-amber-500'
                                          : 'bg-mare-600'
                                "
                                :style="{ width: row.summary.percent + '%' }"
                            ></div>
                        </div>
                    </div>
                </li>
            </ul>
            <p v-if="!current.length" class="p-5 text-zinc-600">
                {{ loading ? 'Lettura in corso…' : 'Nessun negozio con questo filtro.' }}
            </p>
        </div>
        <nav
            v-if="pages > 1"
            class="flex flex-wrap items-center justify-end gap-3 border-t border-zinc-100 p-3"
            aria-label="Pagine dei consumi"
        >
            <Button size="sm" :disabled="page === 1" variant="secondary" @click="page--">Precedente</Button>
            {{ page }} / {{ pages }}
            <Button size="sm" :disabled="page === pages" variant="secondary" @click="page++">Successiva</Button>
        </nav>
    </section>
</template>
