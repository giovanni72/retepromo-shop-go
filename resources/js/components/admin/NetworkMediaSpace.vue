<script setup lang="ts">
import { useRegionalFormat } from '../../composables/regionalFormat';
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';

import { computed, onMounted, onUnmounted, ref, watch } from 'vue';
import type { Store } from '../../composables/shopProvisioning';
import { shopCount } from '../../composables/networkNodes';
import { jsonRequest } from '../../types/requests';
import { mediaSize as sizeText, spaceSummary, type Space } from '../dashboard/mediaSpace';
import Button from '../Button.vue';
import Icon from '../Icon.vue';
const formats = useRegionalFormat();
const mediaSize = (bytes: number) => sizeText(bytes, formats.locale.value);

const tr = useInterfaceLanguage(messagesIT);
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
    over: tr('Quota superata', 'Quota exceeded'),
    full: tr('Spazio esaurito', 'No space left'),
    warning: 'In esaurimento',
    normal: tr('Regolare', 'Normal'),
    unlimited: tr('Senza limite', 'No limit'),
    missing: tr('Non disponibile', 'Unavailable'),
    pending: tr('In attesa', 'Pending'),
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
const used = computed(() => rows.value.reduce((sum, row) => sum + (row.space?.used ?? 0), 0));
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
                    <Icon name="folder" class="text-mare-700" />{{ tr('Average area of local shops') }}
                </h2>
                <p class="mt-1 text-xs text-zinc-600">
                    {{ tr('Including basket and generated formats. Excluding shared photos of the central catalog.') }}
                </p>
            </div>
            <Button icon="refresh" size="sm" variant="secondary" :disabled="loading" @click="load">{{
                tr('Updated consumption')
            }}</Button>
        </header>
        <div role="status" class="px-5 pb-5">
            <dl class="grid grid-cols-2 gap-3 tabular-nums lg:grid-cols-4">
                <div class="rounded-lg bg-mare-500/10 px-4 py-3 text-mare-800">
                    <dt class="text-xs font-medium tabular-nums">{{ tr('Area occupied') }}</dt>
                    <dd class="mt-1 text-lg font-semibold">
                        {{ loading || missing === stores.length ? '—' : mediaSize(used) }}
                    </dd>
                    <dd class="text-xs">
                        {{ shopCount(stores.length) }} ·
                        {{ loading ? tr('Reading in progress') : missing ? tr('Subtotal') : tr('Local total') }}
                    </dd>
                </div>
                <div
                    class="rounded-lg px-4 py-3"
                    :class="warning ? 'bg-amber-50 text-amber-900' : 'bg-zinc-50 text-zinc-700'"
                >
                    <dt class="text-xs font-medium tabular-nums">{{ tr('Almost exhausted quota') }}</dt>
                    <dd class="mt-1 text-lg font-semibold">{{ warning }}</dd>
                    <dd class="text-xs">{{ tr('From 90% to 99%') }}</dd>
                </div>
                <div
                    class="rounded-lg px-4 py-3"
                    :class="blocked ? 'bg-red-50 text-red-800' : 'bg-zinc-50 text-zinc-700'"
                >
                    <dt class="text-xs font-medium tabular-nums">{{ tr('Height reached') }}</dt>
                    <dd class="mt-1 text-lg font-semibold">{{ blocked }}</dd>
                    <dd class="text-xs">{{ tr('100% or more') }}</dd>
                </div>
                <div class="rounded-lg bg-zinc-50 px-4 py-3 text-zinc-700">
                    <dt class="text-xs font-medium tabular-nums">{{ tr('Missing data') }}</dt>
                    <dd class="mt-1 text-lg font-semibold">{{ missing }}</dd>
                    <dd class="text-xs">
                        {{
                            loading
                                ? Object.keys(samples).length + ' / ' + stores.length + ' letti'
                                : tr('Undetected consumption')
                        }}
                    </dd>
                </div>
            </dl>
        </div>
        <div class="flex flex-wrap items-center gap-3 px-5 pb-4">
            <div class="relative w-full sm:max-w-sm">
                <Icon
                    name="search"
                    class="pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 text-zinc-500"
                />
                <input
                    type="search"
                    v-model="query"
                    class="form-field w-full pl-10!"
                    :placeholder="tr('Search by name or domain')"
                    :aria-label="tr('Search by name or domain')"
                />
            </div>
            <select v-model="filter" class="form-field sm:max-w-xs" :aria-label="tr('Filter for consumption')">
                <option value="all">{{ tr('All shops') }}</option>
                <option value="alerts">{{ tr('From 90% up (') }}{{ warning + blocked }})</option>
                <option value="missing">{{ tr('Not available (') }}{{ missing }})</option>
                <option value="unlimited">{{ tr('Without limit') }}</option>
            </select>
            <span class="text-xs text-zinc-600 sm:ml-auto"
                >{{ filtered.length }} {{ tr('of [2]') }} {{ stores.length }} {{ tr('stores') }}</span
            >
        </div>
        <div class="max-h-[32rem] overflow-auto">
            <div
                class="sticky top-0 hidden grid-cols-[1.6fr_1fr_1fr_1fr_1.65fr] gap-3 border-y border-zinc-200 bg-zinc-50 px-5 py-2 text-xs font-medium text-zinc-600 lg:grid"
                aria-hidden="true"
            >
                <span>{{ tr('Store') }}</span><span>{{ tr('Used') }}</span><span>{{ tr('In stock') }}</span
                ><span>{{ tr('Total') }}</span><span>{{ tr('Status') }}</span>
            </div>
            <ul class="divide-y divide-zinc-100">
                <li
                    v-for="row in current"
                    :key="row.store.reference"
                    class="grid items-center gap-3 px-5 py-4 hover:bg-zinc-50/60 lg:grid-cols-[1.6fr_1fr_1fr_1fr_1.65fr]"
                >
                    <button
                        class="min-w-0 text-left break-all text-mare-800 hover:underline"
                        @click="$emit('manage', row.store.reference)"
                    >
                        <strong class="block">{{ row.store.name }}</strong
                        ><span class="text-xs text-zinc-600">{{ row.store.domain }}</span>
                    </button>
                    <dl
                        class="grid grid-cols-3 gap-2 rounded-lg bg-zinc-50 p-3 text-xs tabular-nums sm:text-sm lg:contents"
                    >
                        <div>
                            <dt class="text-xs text-zinc-500 lg:sr-only">{{ tr('Used') }}</dt>
                            <dd class="mt-1 font-medium wrap-anywhere lg:mt-0">
                                {{ row.space ? mediaSize(row.space.used) : '—' }}
                            </dd>
                        </div>
                        <div>
                            <dt class="text-xs text-zinc-500 lg:sr-only">{{ tr('In stock') }}</dt>
                            <dd class="mt-1 font-medium wrap-anywhere lg:mt-0">
                                {{
                                    row.summary
                                        ? row.summary.available === null
                                            ? tr('Without limit')
                                            : mediaSize(row.summary.available)
                                        : '—'
                                }}
                            </dd>
                        </div>
                        <div>
                            <dt class="text-xs text-zinc-500 lg:sr-only">{{ tr('Total') }}</dt>
                            <dd class="mt-1 font-medium wrap-anywhere lg:mt-0">
                                {{
                                    row.space
                                        ? row.space.limit
                                            ? mediaSize(row.space.limit)
                                            : tr('Without limit')
                                        : '—'
                                }}
                            </dd>
                        </div>
                    </dl>
                    <div
                        class="text-xs font-medium tabular-nums"
                        :class="
                            row.blocked ? 'text-red-700' : row.state === 'warning' ? 'text-amber-800' : 'text-zinc-700'
                        "
                    >
                        <div class="flex flex-wrap items-center justify-between gap-2">
                            <span
                                class="rounded-full px-2 py-1 font-semibold"
                                :class="
                                    row.blocked
                                        ? 'bg-red-50'
                                        : row.state === 'warning'
                                          ? 'bg-amber-50'
                                          : row.state === 'normal'
                                            ? 'bg-mare-500/10 text-mare-800'
                                            : 'bg-zinc-100'
                                "
                                >{{ labels[row.state] }}</span
                            >
                            <span v-if="row.space && row.state === 'over'"
                                >+{{ mediaSize(row.space.used - row.space.limit) }}</span
                            >
                            <span v-else-if="row.summary?.percent != null">{{ row.summary.percent }}%</span>
                        </div>
                        <div
                            v-if="row.summary?.percent != null"
                            class="mt-2 h-1.5 overflow-hidden rounded-full bg-zinc-100"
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
                {{ loading ? tr('Reading in progress…') : tr('No shop with this filter.') }}
            </p>
        </div>
        <nav
            v-if="pages > 1"
            class="flex flex-wrap items-center justify-end gap-3 border-t border-zinc-100 p-3"
            :aria-label="tr('Pages of consumption')"
        >
            <Button size="sm" :disabled="page === 1" variant="secondary" @click="page--">{{ tr('Previous') }}</Button>
            {{ page }} / {{ pages }}
            <Button size="sm" :disabled="page === pages" variant="secondary" @click="page++">{{ tr('Next') }}</Button>
        </nav>
    </section>
</template>
