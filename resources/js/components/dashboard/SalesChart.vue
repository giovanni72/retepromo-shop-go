<script setup lang="ts">
import { computed, ref, watch } from 'vue';

import { minorMoney } from '../../types/catalog';

const props = defineProps<{ dates: string[]; values: string[]; currency: string; monthly: boolean }>();
const activeIndex = ref<number>();
const integer = new Intl.NumberFormat('it-IT');
const shortDate = new Intl.DateTimeFormat('it-IT', { timeZone: 'UTC', day: 'numeric', month: 'short' });
const monthDate = new Intl.DateTimeFormat('it-IT', { timeZone: 'UTC', month: 'short', year: 'numeric' });
const dateLabel = (value: string) =>
    props.monthly
        ? monthDate.format(new Date(value + '-01T00:00:00Z'))
        : shortDate.format(new Date(value + 'T00:00:00Z'));
const valueLabel = (value: bigint) =>
    props.currency ? minorMoney(value.toString(), props.currency) : integer.format(value);
const chartTitle = computed(() => (props.currency ? `Importo degli ordini · ${props.currency}` : 'Numero di ordini'));
const width = 900;
const height = 180;
const padding = 6;
const plotHeight = height - padding * 2;
const chart = computed(() => {
    let maximum = 0n;
    let total = 0n;
    const values = props.values.map((raw) => {
        const value = BigInt(raw);
        if (value > maximum) maximum = value;
        total += value;
        return value;
    });
    const top = maximum > 0n ? maximum + (maximum % 2n) : 2n;
    const denominator = Math.max(1, values.length - 1);
    const points = values.map((value, i) => ({
        x: (width * i) / denominator,
        y: height - padding - Number((value * BigInt(plotHeight)) / top),
        value,
        date: props.dates[i]!,
    }));
    return { top, total, points, line: points.map((point) => `${point.x},${point.y}`).join(' ') };
});
const activePoint = computed(() => chart.value.points[activeIndex.value ?? -1]);
const labels = computed(() =>
    [props.dates[0], props.dates[Math.floor((props.dates.length - 1) / 2)], props.dates.at(-1)].filter(
        (value) => value !== undefined,
    ),
);
watch(
    () => props.dates,
    () => (activeIndex.value = undefined),
);

function track(event: PointerEvent) {
    const bounds = (event.currentTarget as SVGElement).getBoundingClientRect();
    const ratio = (event.clientX - bounds.left) / bounds.width;
    const last = chart.value.points.length - 1;
    activeIndex.value = Math.max(0, Math.min(last, Math.round(ratio * last)));
}
</script>

<template>
    <figure class="grid min-w-0 gap-4 rounded-lg border border-zinc-200 p-4 sm:p-5">
        <figcaption class="flex flex-wrap items-baseline justify-between gap-2">
            <span class="text-sm font-semibold text-zinc-700">{{ chartTitle }}</span>
            <strong class="text-lg font-semibold tabular-nums text-zinc-950">{{ valueLabel(chart.total) }}</strong>
        </figcaption>

        <div class="grid grid-cols-[auto_minmax(0,1fr)] gap-x-3">
            <div
                class="flex h-36 flex-col justify-between text-right text-xs tabular-nums text-zinc-600 sm:h-44"
                aria-hidden="true"
            >
                <span>{{ valueLabel(chart.top) }}</span>
                <span>{{ valueLabel(chart.top / 2n) }}</span>
                <span>0</span>
            </div>
            <svg
                class="h-36 w-full overflow-visible text-mare-700 sm:h-44"
                :viewBox="`0 0 ${width} ${height}`"
                preserveAspectRatio="none"
                role="img"
                :aria-label="chartTitle"
                @pointermove="track"
                @pointerleave="activeIndex = undefined"
            >
                <path
                    :d="`M0,${padding}H${width} M0,${height / 2}H${width} M0,${height - padding}H${width}`"
                    class="fill-none stroke-zinc-200"
                    vector-effect="non-scaling-stroke"
                />
                <polygon
                    :points="`0,${height - padding} ${chart.line} ${width},${height - padding}`"
                    class="fill-mare-100/70"
                />
                <polyline
                    :points="chart.line"
                    class="fill-none stroke-current stroke-2"
                    stroke-linejoin="round"
                    vector-effect="non-scaling-stroke"
                />
                <path
                    v-if="activePoint"
                    :d="`M${activePoint.x},${padding}V${height - padding}`"
                    class="fill-none stroke-current"
                    stroke-dasharray="3 4"
                    vector-effect="non-scaling-stroke"
                />
            </svg>
            <div class="col-start-2 flex justify-between gap-1 pt-1 text-xs text-zinc-600" aria-hidden="true">
                <span v-for="label in labels" :key="label">{{ dateLabel(label) }}</span>
            </div>
        </div>
        <p class="min-h-5 text-sm text-zinc-700" aria-hidden="true">
            <span v-if="activePoint">{{ dateLabel(activePoint.date) }} · {{ valueLabel(activePoint.value) }}</span>
        </p>
        <details class="text-sm text-zinc-700">
            <summary
                class="w-fit cursor-pointer font-semibold text-brand-800 focus-visible:outline-2 focus-visible:outline-offset-2"
            >
                Tabella dati{{ currency ? ` · ${currency}` : '' }}
            </summary>
            <table class="mt-2 w-full text-left tabular-nums">
                <caption class="sr-only">
                    {{ chartTitle }}
                </caption>
                <thead class="border-b border-zinc-200">
                    <tr>
                        <th scope="col" class="py-2">{{ monthly ? 'Mese' : 'Giorno' }}</th>
                        <th scope="col" class="py-2 text-right">Valore</th>
                    </tr>
                </thead>
                <tbody class="divide-y divide-zinc-100">
                    <tr v-for="point in chart.points" :key="point.date">
                        <th scope="row" class="py-1 font-normal">{{ dateLabel(point.date) }}</th>
                        <td class="py-1 text-right">{{ valueLabel(point.value) }}</td>
                    </tr>
                </tbody>
            </table>
        </details>
    </figure>
</template>
