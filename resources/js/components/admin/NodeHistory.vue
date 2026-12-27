<script setup lang="ts">
import { useRegionalFormat } from '../../composables/regionalFormat';
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';

import { ref, shallowRef, triggerRef, watch } from 'vue';
import { jsonRequest } from '../../types/requests';
import FilterActions from './FilterActions.vue';
import Alert from '../Alert.vue';
const formats = useRegionalFormat();

const tr = useInterfaceLanguage(messagesIT);
const props = defineProps<{ node: string }>();
type Metric = 'cpu' | 'ram' | 'disk';
type Sample = { at: string } & Record<Metric, number | null>;
const metrics: Metric[] = ['cpu', 'ram', 'disk'];
const colors = { cpu: 'bg-sky-600', ram: 'bg-violet-600', disk: 'bg-emerald-600' };
const opened = ref(false),
    hours = shallowRef(24),
    periodDraft = ref(24),
    loading = ref(false),
    samples = ref<Sample[]>([]),
    error = ref('');
const date = (s: string) =>
    new Date(s).toLocaleString(formats.locale.value, {
        dateStyle: 'short',
        timeStyle: 'short',
        timeZone: formats.zone.value,
    });
const percent = (value: number | null) =>
    value === null ? '—' : value.toLocaleString(formats.locale.value, { maximumFractionDigits: 1 }) + '%';
function applyPeriod(period: number) {
    if (loading.value) return;
    if (period === hours.value) triggerRef(hours);
    else hours.value = period;
}
watch([opened, hours, () => props.node], ([show, period, node], _, cleanup) => {
    samples.value = [];
    error.value = '';
    loading.value = show;
    periodDraft.value = hours.value;
    if (!show) return;
    const controller = new AbortController();
    let busy = false;
    async function load() {
        if (busy) return;
        busy = true;
        try {
            const rows = await jsonRequest<Sample[]>(
                '/admin/shops/samples?node=' + encodeURIComponent(node) + '&hours=' + period,
                'get',
                undefined,
                controller.signal,
            );
            if (!controller.signal.aborted) {
                samples.value = rows;
                error.value = '';
            }
        } catch {
            if (!controller.signal.aborted) error.value = tr('Historic not updated.');
        } finally {
            busy = false;
            if (!controller.signal.aborted) loading.value = false;
        }
    }
    void load();
    const timer = window.setInterval(() => {
        if (!document.hidden) void load();
    }, 60000);
    cleanup(() => {
        controller.abort();
        window.clearInterval(timer);
    });
});
</script>
<template>
    <details class="mt-2" @toggle="opened = ($event.target as HTMLDetailsElement).open">
        <summary class="cursor-pointer">{{ tr('Historical resources') }}</summary>
        <div v-if="opened" class="mt-2 grid gap-3 rounded-lg border p-3 text-xs">
            <form role="search" class="flex flex-wrap items-center gap-3" @submit.prevent="applyPeriod(periodDraft)">
                <label
                    >{{ tr('Period') }}
                    <select v-model.number="periodDraft" class="rounded border p-1">
                        <option :value="24">{{ tr('24 hours') }}</option>
                        <option :value="168">{{ tr('7 days') }}</option>
                    </select></label
                >
                <FilterActions :processing="loading">
                    <button
                        type="button"
                        class="text-sm font-semibold text-mare-800 hover:underline"
                        :disabled="loading"
                        @click="applyPeriod(24)"
                    >
                        {{ tr('Reset') }}
                    </button>
                </FilterActions>
            </form>
            <Alert v-if="error" tone="error">{{ error }}</Alert>
            <p v-if="!samples.length && !error" role="status">{{ tr('Loading…') }}</p>
            <template v-if="samples.length">
                <p>
                    {{ tr('Average use · 0–100% · intervals') }} {{ hours === 24 ? 15 : 60 }}
                    {{ tr('minutes · last interval in progress') }}
                </p>
                <div v-for="key in metrics" :key="key">
                    <div class="flex justify-between font-medium">
                        <span>{{ key === 'disk' ? tr('Disk') : key.toUpperCase() }}</span
                        ><span>{{ percent(samples[samples.length - 1]![key]) }}</span>
                    </div>
                    <div class="flex h-16 items-end gap-px border-b bg-zinc-50" aria-hidden="true">
                        <div
                            v-for="point in samples"
                            :key="point.at"
                            class="flex h-full flex-1 items-end"
                            :title="date(point.at) + ' · ' + percent(point[key])"
                        >
                            <div
                                v-if="point[key] !== null"
                                class="w-full min-h-px rounded-t-sm"
                                :class="colors[key]"
                                :style="{ height: point[key] + '%' }"
                            ></div>
                        </div>
                    </div>
                </div>
                <div class="flex justify-between">
                    <span>{{ date(samples[0]!.at) }}</span><span>{{ date(samples[samples.length - 1]!.at) }}</span>
                </div>
                <p>{{ tr('Empty spaces indicate absent measures.') }}</p>
                <details>
                    <summary class="cursor-pointer">{{ tr('Values by range') }}</summary>
                    <div class="max-h-60 overflow-auto">
                        <table class="w-full text-right tabular-nums">
                            <thead>
                                <tr>
                                    <th>{{ tr('Start') }}</th>
                                    <th>CPU</th>
                                    <th>RAM</th>
                                    <th>{{ tr('Disk') }}</th>
                                </tr>
                            </thead>
                            <tbody>
                                <tr v-for="point in samples" :key="point.at">
                                    <th>{{ date(point.at) }}</th>
                                    <td v-for="key in metrics" :key="key">{{ percent(point[key]) }}</td>
                                </tr>
                            </tbody>
                        </table>
                    </div>
                </details>
            </template>
        </div>
    </details>
</template>
