<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import type { ShopEntry } from '../../composables/shopNetwork';
import Alert from '../Alert.vue';
import Button from '../Button.vue';
import Icon from '../Icon.vue';

const props = defineProps<{
    entries: ShopEntry[];
    nodes: { id: string; name: string }[];
    fleet: boolean;
    loading: boolean;
    error: string;
    labels: Record<string, string>;
}>();
const emit = defineEmits<{ open: [domain: string]; reload: [] }>();
const filter = defineModel<string>('filter', { default: '' });
const search = ref('');
const node = ref('');
const page = ref(1);
const size = 20;

const statuses = computed(() => [...new Set(props.entries.map((entry) => entry.status))].sort());
const nodeName = (id: string) => props.nodes.find((n) => n.id === id)?.name ?? id;
const visible = computed(() => {
    const needle = search.value.trim().toLowerCase();
    return props.entries.filter((entry) => {
        if (node.value && entry.node !== node.value) return false;
        if (filter.value === 'attention' && !entry.issues.some((issue) => issue.tone !== 'info')) return false;
        if (filter.value === 'errors' && entry.tone !== 'error') return false;
        if (filter.value === 'due' && !['Scaduto', 'In scadenza'].includes(entry.commercial)) return false;
        if (filter.value.startsWith('status:') && entry.status !== filter.value.slice(7)) return false;
        if (!needle) return true;
        return [
            entry.domain,
            entry.name,
            entry.email,
            entry.plan,
            entry.commercial,
            entry.ends,
            ...entry.modules.map((id) => props.labels[id] ?? id),
        ]
            .join(' ')
            .toLowerCase()
            .includes(needle);
    });
});
const pages = computed(() => Math.max(1, Math.ceil(visible.value.length / size)));
const current = computed(() => visible.value.slice((page.value - 1) * size, page.value * size));
watch([search, node, filter], () => {
    page.value = 1;
});
watch(pages, (count) => {
    page.value = Math.min(count, page.value);
});

const dot = { ok: 'bg-emerald-500', info: 'bg-cielo-700', warning: 'bg-amber-500', error: 'bg-corallo-600' };
const chip = {
    info: 'bg-cielo-200/60 text-cielo-900',
    warning: 'bg-amber-100 text-amber-900',
    error: 'bg-red-100 text-red-800',
};
</script>

<template>
    <section class="grid gap-3 text-sm" aria-labelledby="shop-list-title">
        <h2 id="shop-list-title" class="sr-only">Elenco negozi</h2>
        <div class="admin-filters">
            <div class="flex flex-wrap items-center gap-2">
                <label class="relative min-w-0 grow basis-60">
                    <span class="sr-only">Cerca negozi</span>
                    <Icon
                        name="search"
                        size="sm"
                        class="pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 text-zinc-400"
                    />
                    <input
                        v-model="search"
                        type="search"
                        class="form-field w-full pl-9"
                        placeholder="Nome, dominio, cliente, piano o modulo"
                    />
                </label>
                <select v-if="fleet" v-model="node" class="form-field w-auto" aria-label="Filtra per VPS">
                    <option value="">Tutti i VPS</option>
                    <option v-for="n in nodes" :key="n.id" :value="n.id">{{ n.name }}</option>
                </select>
                <select v-model="filter" class="form-field w-auto" aria-label="Filtra per stato">
                    <option value="">Tutti gli stati</option>
                    <option value="attention">Richiedono attenzione</option>
                    <option value="errors">Con errori</option>
                    <option value="due">Contratti scaduti o in scadenza</option>
                    <option v-for="s in statuses" :key="s" :value="'status:' + s">{{ s }}</option>
                </select>
                <Button
                    v-if="fleet"
                    size="sm"
                    variant="secondary"
                    icon="refresh"
                    :disabled="loading"
                    @click="emit('reload')"
                    >Aggiorna</Button
                >
                <span role="status" class="text-zinc-600 tabular-nums sm:ml-auto"
                    >{{ visible.length }} di {{ entries.length }}</span
                >
            </div>
        </div>
        <Alert v-if="error" tone="error">{{ error }}</Alert>

        <p v-if="!entries.length && !loading" class="surface-frame p-6 text-center text-zinc-600">
            Crea il primo negozio per assegnargli un dominio e un database indipendente.
        </p>
        <p v-else-if="!visible.length" class="surface-frame p-6 text-center text-zinc-600">
            Nessun negozio con questi filtri.
        </p>
        <ul v-else class="surface-frame divide-y divide-zinc-100 overflow-hidden">
            <li v-for="entry in current" :key="entry.domain">
                <button
                    type="button"
                    class="grid w-full grid-cols-[auto_minmax(0,1fr)_auto] items-center gap-x-4 gap-y-2 px-4 py-3 text-left transition-colors hover:bg-zinc-50 focus-visible:bg-mare-500/5 focus-visible:outline-none md:grid-cols-[auto_minmax(0,2fr)_minmax(0,1.3fr)_minmax(0,1.6fr)_auto]"
                    :aria-label="'Apri ' + entry.name + ' · ' + entry.domain"
                    @click="emit('open', entry.domain)"
                >
                    <span
                        aria-hidden="true"
                        class="grid size-9 place-items-center rounded-lg bg-mare-600 font-semibold text-white"
                        >{{ [...(entry.name || entry.domain)][0]?.toUpperCase() }}</span
                    >
                    <span class="min-w-0">
                        <span class="block truncate font-semibold text-zinc-950">{{ entry.name }}</span>
                        <span class="block truncate text-xs text-zinc-600"
                            >{{ entry.domain }}<template v-if="fleet"> · {{ nodeName(entry.node) }}</template></span
                        >
                    </span>
                    <span class="hidden min-w-0 md:block">
                        <span class="block truncate text-zinc-800">{{ entry.plan || 'Nessun piano' }}</span>
                        <span
                            class="block truncate text-xs"
                            :class="
                                entry.commercial === 'Scaduto'
                                    ? 'text-red-700'
                                    : entry.commercial === 'In scadenza'
                                      ? 'text-amber-800'
                                      : 'text-zinc-600'
                            "
                            >{{ entry.commercial || 'Contratto da assegnare' }} {{ entry.ends }}</span
                        >
                    </span>
                    <span
                        v-if="entry.issues.length"
                        class="col-span-2 col-start-2 flex min-w-0 flex-wrap gap-1.5 md:col-span-1 md:col-start-4"
                    >
                        <span
                            v-for="issue in entry.issues.slice(0, 2)"
                            :key="issue.text"
                            class="rounded-full px-2 py-0.5 text-xs font-medium"
                            :class="chip[issue.tone]"
                            >{{ issue.text }}</span
                        >
                        <span
                            v-if="entry.issues.length > 2"
                            class="rounded-full bg-zinc-100 px-2 py-0.5 text-xs font-medium text-zinc-700"
                            >+{{ entry.issues.length - 2 }}</span
                        >
                    </span>
                    <span
                        class="col-start-3 row-start-1 inline-flex items-center gap-2 justify-self-end text-xs font-medium whitespace-nowrap text-zinc-700 md:col-start-5"
                    >
                        <span class="size-2 rounded-full" :class="dot[entry.tone]" aria-hidden="true" />
                        {{ entry.status }}
                        <Icon name="chevron-down" size="sm" class="-rotate-90 text-zinc-400" />
                    </span>
                </button>
            </li>
        </ul>
        <nav v-if="pages > 1" class="flex items-center gap-3" aria-label="Pagine dei negozi">
            <Button size="sm" variant="secondary" :disabled="page === 1" @click="page--">Precedente</Button>
            <span class="tabular-nums">{{ page }} / {{ pages }}</span>
            <Button size="sm" variant="secondary" :disabled="page === pages" @click="page++">Successiva</Button>
        </nav>
    </section>
</template>
