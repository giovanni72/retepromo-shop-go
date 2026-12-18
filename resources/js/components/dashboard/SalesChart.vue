<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue';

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
    const step = width / Math.max(1, values.length);
    const points = values.map((value, i) => ({
        x: step * (i + 0.5),
        height: value > 0n ? Math.max(1, Number(value * BigInt(plotHeight)) / Number(top)) : 0,
        value,
        date: props.dates[i]!,
    }));
    return { top, total, points, barWidth: step * 0.56 };
});
const activePoint = computed(() => chart.value.points[activeIndex.value ?? -1]);
const plot = ref<HTMLElement>();
const plotWidth = ref(0);
let observer: ResizeObserver | undefined;
onMounted(() => {
    observer = new ResizeObserver(([entry]) => {
        if (entry) plotWidth.value = entry.contentRect.width;
    });
    observer.observe(plot.value!);
});
onUnmounted(() => observer?.disconnect());

const labels = computed(() => {
    const capacity = Math.max(2, Math.floor(plotWidth.value / (props.monthly ? 80 : 56)));
    const step = Math.max(1, Math.ceil(chart.value.points.length / capacity));
    return chart.value.points.filter((_, index) => index % step === 0);
});
watch(
    () => props.dates,
    () => (activeIndex.value = undefined),
);

function track(event: PointerEvent) {
    const bounds = (event.currentTarget as SVGElement).getBoundingClientRect();
    const ratio = (event.clientX - bounds.left) / bounds.width;
    const last = chart.value.points.length - 1;
    activeIndex.value = Math.max(0, Math.min(last, Math.floor(ratio * (last + 1))));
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
            <div ref="plot" class="relative">
                <svg
                    class="h-36 w-full sm:h-44"
                    :viewBox="`0 0 ${width} ${height}`"
                    preserveAspectRatio="none"
                    role="img"
                    :aria-label="chartTitle"
                    @pointerdown="track"
                    @pointermove="track"
                    @pointerleave="activeIndex = undefined"
                    @pointercancel="activeIndex = undefined"
                >
                    <path
                        :d="`M0,${padding}H${width} M0,${height / 2}H${width} M0,${height - padding}H${width}`"
                        class="fill-none stroke-[#e4e8f0]"
                        vector-effect="non-scaling-stroke"
                    />
                    <rect
                        v-for="point in chart.points"
                        :key="point.date"
                        :x="point.x - chart.barWidth / 2"
                        :y="height - padding - point.height"
                        :width="chart.barWidth"
                        :height="point.height"
                        :class="point === activePoint ? 'fill-mare-700' : 'fill-[#1d2e4e]'"
                    />
                </svg>
                <div
                    v-if="activePoint"
                    aria-hidden="true"
                    class="pointer-events-none absolute w-max max-w-full -translate-x-1/2 rounded-md bg-[#1d2e4e] px-3 py-1.5 text-xs text-white shadow-md"
                    :style="{
                        left: `clamp(min(50%, 6rem), ${(activePoint.x / width) * 100}%, max(50%, 100% - 6rem))`,
                        bottom: `calc(${((activePoint.height + padding) / height) * 100}% + 6px)`,
                    }"
                >
                    {{ dateLabel(activePoint.date) }} · {{ valueLabel(activePoint.value) }}
                </div>
            </div>
            <div class="relative col-start-2 h-5 text-xs text-zinc-600" aria-hidden="true">
                <span
                    v-for="point in labels"
                    :key="point.date"
                    class="absolute top-1 -translate-x-1/2 whitespace-nowrap"
                    :style="{ left: `clamp(1rem, ${(point.x / width) * 100}%, 100% - 1rem)` }"
                    >{{ dateLabel(point.date) }}</span
                >
            </div>
        </div>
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
