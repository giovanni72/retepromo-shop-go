<script setup lang="ts">
import { useRegionalFormat } from '../../composables/regionalFormat';
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';

import { computed, onMounted, onUnmounted, ref, watch } from 'vue';
const formats = useRegionalFormat();

const tr = useInterfaceLanguage(messagesIT);
const props = defineProps<{ dates: string[]; values: string[]; currency: string; monthly: boolean }>();
const activeIndex = ref<number>();
const integer = new Intl.NumberFormat(formats.locale.value);
const shortDate = new Intl.DateTimeFormat(formats.locale.value, { timeZone: 'UTC', day: 'numeric', month: 'short' });
const monthDate = new Intl.DateTimeFormat(formats.locale.value, { timeZone: 'UTC', month: 'short', year: 'numeric' });
const dateLabel = (value: string) =>
    props.monthly
        ? monthDate.format(new Date(value + '-01T00:00:00Z'))
        : shortDate.format(new Date(value + 'T00:00:00Z'));
const valueLabel = (value: bigint) =>
    props.currency ? formats.money(value.toString(), props.currency) : integer.format(value);
const chartTitle = computed(() =>
    props.currency
        ? tr('Importo degli ordini · :a', 'Order amount · :a', { a: props.currency })
        : tr('Number of orders'),
);
const plot = ref<HTMLElement>();
const plotWidth = ref(0);
const width = computed(() => plotWidth.value || 900);
const height = 180;
const padding = 6;
const plotHeight = height - padding * 2;
// Rounds the axis up to an even, readable number so its midpoint is readable too.
function axisTop(maximum: bigint) {
    let unit = 1n;
    while (maximum > unit * 10n) unit *= 10n;
    return [2n, 4n, 6n, 8n, 10n].map((factor) => factor * unit).find((top) => top >= maximum)!;
}
function column(x: number, barWidth: number, barHeight: number) {
    const radius = Math.min(4, barWidth / 2, barHeight);
    const bottom = height - padding;
    const top = bottom - barHeight;
    return `M${x},${bottom}V${top + radius}Q${x},${top} ${x + radius},${top}H${x + barWidth - radius}Q${x + barWidth},${top} ${x + barWidth},${top + radius}V${bottom}Z`;
}
const chart = computed(() => {
    let maximum = 0n;
    let total = 0n;
    const values = props.values.map((raw) => {
        const value = BigInt(raw);
        if (value > maximum) maximum = value;
        total += value;
        return value;
    });
    const top = axisTop(maximum);
    const step = width.value / Math.max(1, values.length);
    const points = values.map((value, i) => ({
        x: step * (i + 0.5),
        height: value > 0n ? Math.max(1, Number(value * BigInt(plotHeight)) / Number(top)) : 0,
        value,
        date: props.dates[i]!,
    }));
    return { top, total, points, barWidth: Math.min(step * 0.62, 40) };
});
const activePoint = computed(() => chart.value.points[activeIndex.value ?? -1]);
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
    <figure class="grid min-w-0 gap-4 border-t border-zinc-100 pt-5">
        <figcaption class="grid gap-1">
            <span class="text-sm font-medium text-zinc-700">{{ chartTitle }}</span>
            <strong class="text-3xl font-semibold tracking-tight wrap-anywhere text-zinc-950 tabular-nums">{{
                valueLabel(chart.total)
            }}</strong>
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
                        class="fill-none stroke-zinc-200"
                        vector-effect="non-scaling-stroke"
                    />
                    <rect
                        v-if="activePoint"
                        :x="activePoint.x - width / chart.points.length / 2"
                        :y="padding"
                        :width="width / chart.points.length"
                        :height="plotHeight"
                        class="fill-mare-500/10"
                    />
                    <path
                        v-for="point in chart.points.filter((point) => point.height)"
                        :key="point.date"
                        :d="column(point.x - chart.barWidth / 2, chart.barWidth, point.height)"
                        :class="point === activePoint ? 'fill-mare-600' : 'fill-mare-800'"
                    />
                </svg>
                <div
                    v-if="activePoint"
                    aria-hidden="true"
                    class="pointer-events-none absolute w-max max-w-full -translate-x-1/2 rounded-md bg-mare-800 px-3 py-1.5 text-xs text-white shadow-md"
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
                class="w-fit cursor-pointer text-[13px] font-medium text-mare-800 hover:underline focus-visible:outline-2 focus-visible:outline-offset-2"
            >
                {{ tr('Data table') }}{{ currency ? ` · ${currency}` : '' }}
            </summary>
            <table class="mt-2 w-full text-left tabular-nums">
                <caption class="sr-only">
                    {{ chartTitle }}
                </caption>
                <thead class="border-b border-zinc-200">
                    <tr>
                        <th scope="col" class="py-2">{{ monthly ? tr('Month') : tr('Day') }}</th>
                        <th scope="col" class="py-2 text-right">{{ tr('Value') }}</th>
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
