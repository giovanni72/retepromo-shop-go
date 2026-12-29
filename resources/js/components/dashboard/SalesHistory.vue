<script setup lang="ts">
import FilterForm from '../admin/FilterForm.vue';
import FilterActions from '../admin/FilterActions.vue';
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';

import FormCheckbox from '../FormCheckbox.vue';
import { ref, watch } from 'vue';

import Card from '../Card.vue';
import FormSelect from '../FormSelect.vue';
import SalesChart from './SalesChart.vue';

const tr = useInterfaceLanguage(messagesIT);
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
const periods = [
    { value: '7d', label: tr('Last 7 days') },
    { value: '30d', label: tr('Last 30 days') },
    { value: '90d', label: tr('Last 90 days') },
    { value: '12m', label: tr('Last 12 months') },
];
const metrics = [
    { value: 'amount', label: tr('Import of orders') },
    { value: 'orders', label: tr('Number of orders') },
];

watch(
    () => props.sales,
    (sales) => {
        metric.value = sales.metric;
        period.value = sales.period;
        selected.value = [...sales.selected];
    },
);
</script>

<template>
    <Card :title="tr('Sales trend')" class="@container/sales min-w-0">
        <FilterForm
            action="/admin"
            class="grid items-end gap-3 @min-[28rem]/sales:grid-cols-2 @min-[44rem]/sales:grid-cols-[1fr_1fr_1.2fr_auto]"
            :only="['sales', 'storeRegional']"
            :results="sales"
            preserve-state
            v-slot="actions"
        >
            <input type="hidden" name="filtered" value="1" />
            <FormSelect id="sales-metric" v-model="metric" name="metric" :label="tr('Size [2]')" :options="metrics" />
            <FormSelect id="sales-period" v-model="period" name="period" :label="tr('Period')" :options="periods" />
            <fieldset class="min-w-0">
                <legend class="mb-1.5 text-sm font-medium text-zinc-900">{{ tr('Order statuses') }}</legend>
                <details class="relative">
                    <summary class="form-field flex cursor-pointer items-center justify-between gap-2">
                        <span>{{ tr('Select states') }}</span>
                        <span class="text-xs tabular-nums text-zinc-600"
                            >{{ selected.length }} {{ tr('of [2]') }} {{ sales.statuses.length }}</span
                        >
                    </summary>
                    <div
                        class="z-10 mt-1 grid max-h-56 gap-2 overflow-y-auto rounded-md border border-zinc-200 bg-white p-3 shadow-md @min-[28rem]/sales:absolute @min-[28rem]/sales:w-full"
                    >
                        <label
                            v-for="status in sales.statuses"
                            :key="status.id"
                            class="flex items-center gap-2 text-sm"
                        >
                            <FormCheckbox v-model="selected" name="status" :value="status.id" />
                            {{ status.name_it }}
                        </label>
                    </div>
                </details>
            </fieldset>
            <FilterActions v-bind="actions" />
        </FilterForm>

        <div class="mt-2 grid gap-4">
            <p
                v-if="!sales.series.length"
                role="status"
                class="rounded-lg border border-dashed border-zinc-300 px-4 py-8 text-center text-sm text-zinc-600"
            >
                {{
                    sales.selected.length
                        ? tr('No order in the period for selected states.')
                        : tr('Select at least one state to view orders.')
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
                {{
                    tr(
                        'The data follow the date of creation and the current status of the order. The amounts include VAT, shipping and fees',
                    )
                }}
                {{ sales.time_zone }}.
            </p>
        </div>
    </Card>
</template>
