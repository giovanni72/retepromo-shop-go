<script setup lang="ts">
import { Link, router } from '@inertiajs/vue3';
import { ref, watch } from 'vue';

import Button from '../Button.vue';
import Card from '../Card.vue';
import FormSelect from '../FormSelect.vue';
import SalesChart from './SalesChart.vue';

export type SalesHistory = {
    metric: 'amount' | 'orders';
    period: '7d' | '30d' | '90d' | '12m';
    time_zone: string;
    statuses: { id: number; name_it: string }[];
    selected: number[];
    dates: string[];
    series: { currency: string; values: string[] }[];
};

const props = defineProps<{ sales: SalesHistory }>();
const metric = ref<string>(props.sales.metric);
const period = ref<string>(props.sales.period);
const selected = ref([...props.sales.selected]);
const processing = ref(false);
const periods = [
    { value: '7d', label: 'Ultimi 7 giorni' },
    { value: '30d', label: 'Ultimi 30 giorni' },
    { value: '90d', label: 'Ultimi 90 giorni' },
    { value: '12m', label: 'Ultimi 12 mesi' },
];
const metrics = [
    { value: 'amount', label: 'Importo degli ordini' },
    { value: 'orders', label: 'Numero di ordini' },
];

watch(
    () => props.sales,
    (sales) => {
        metric.value = sales.metric;
        period.value = sales.period;
        selected.value = [...sales.selected];
    },
);

function apply(event: SubmitEvent) {
    const form = event.currentTarget as HTMLFormElement;
    const query = new URLSearchParams();
    for (const [name, value] of new FormData(form)) query.append(name, String(value));
    router.get(
        `/admin?${query}`,
        {},
        {
            only: ['sales', 'storeRegional'],
            preserveScroll: true,
            preserveState: true,
            onStart: () => (processing.value = true),
            onFinish: () => (processing.value = false),
        },
    );
}
</script>

<template>
    <Card title="Andamento vendite">
        <form
            action="/admin"
            method="get"
            class="grid items-end gap-3 md:grid-cols-[1fr_1fr_1.2fr_auto]"
            @submit.prevent="apply"
        >
            <input type="hidden" name="filtered" value="1" />
            <FormSelect id="sales-metric" v-model="metric" name="metric" label="Misura" :options="metrics" />
            <FormSelect id="sales-period" v-model="period" name="period" label="Periodo" :options="periods" />
            <fieldset class="min-w-0">
                <legend class="mb-1.5 text-sm font-medium text-zinc-900">Stati ordine</legend>
                <details class="relative">
                    <summary class="form-field flex cursor-pointer items-center justify-between gap-2">
                        <span>Seleziona stati</span>
                        <span class="text-xs tabular-nums text-zinc-600"
                            >{{ selected.length }} di {{ sales.statuses.length }}</span
                        >
                    </summary>
                    <div
                        class="z-10 mt-1 grid max-h-56 gap-2 overflow-y-auto rounded-md border border-zinc-200 bg-white p-3 shadow-md md:absolute md:w-full"
                    >
                        <label
                            v-for="status in sales.statuses"
                            :key="status.id"
                            class="flex items-center gap-2 text-sm"
                        >
                            <input
                                v-model="selected"
                                type="checkbox"
                                name="status"
                                :value="status.id"
                                class="accent-brand-800"
                            />
                            {{ status.name_it }}
                        </label>
                    </div>
                </details>
            </fieldset>
            <div class="flex flex-wrap items-center gap-3">
                <Button type="submit" :disabled="processing">{{ processing ? 'Aggiornamento…' : 'Applica' }}</Button>
                <Link
                    href="/admin"
                    :only="['sales', 'storeRegional']"
                    preserve-scroll
                    preserve-state
                    class="text-sm font-semibold text-brand-800 hover:underline"
                    >Azzera filtri</Link
                >
            </div>
        </form>

        <div class="mt-2 grid gap-4" :aria-busy="processing">
            <p
                v-if="!sales.series.length"
                role="status"
                class="rounded-lg border border-dashed border-zinc-300 px-4 py-8 text-center text-sm text-zinc-600"
            >
                {{
                    sales.selected.length
                        ? 'Nessun ordine nel periodo per gli stati selezionati.'
                        : 'Seleziona almeno uno stato per visualizzare gli ordini.'
                }}
            </p>
            <SalesChart
                v-for="series in sales.series"
                :key="series.currency"
                :currency="series.currency"
                :dates="sales.dates"
                :values="series.values"
                :monthly="sales.period === '12m'"
            />
            <p class="text-xs text-zinc-600">
                I dati seguono la data di creazione e lo stato attuale dell’ordine. Gli importi includono IVA,
                spedizione e commissioni. Fuso orario {{ sales.time_zone }}.
            </p>
        </div>
    </Card>
</template>
