<script setup lang="ts" generic="Line extends { net: string | number; tax: string | number; gross: string | number }">
import { useRegionalFormat } from '../../composables/regionalFormat';
const formats = useRegionalFormat();

defineProps<{
    rows: { label: string; line: Line }[];
    totals: Pick<Line, 'net' | 'tax' | 'gross'>;
    currency: string;
    totalLabel: string;
}>();
const columns = [
    { key: 'net', label: 'Imponibile' },
    { key: 'tax', label: 'IVA' },
    { key: 'gross', label: 'Totale' },
] as const;
</script>
<template>
    <table class="w-full text-right tabular-nums">
        <thead>
            <tr class="text-zinc-600">
                <th scope="col" class="p-2 text-left">Voce</th>
                <th v-for="column in columns" :key="column.key" scope="col" class="p-2">{{ column.label }}</th>
            </tr>
        </thead>
        <tbody>
            <tr v-for="{ label, line } in rows" :key="label" class="border-t border-zinc-200">
                <th scope="row" class="p-2 text-left">
                    {{ label }}
                    <span class="block text-xs font-normal text-zinc-600"><slot name="rate" :line="line" /></span>
                </th>
                <td v-for="column in columns" :key="column.key" class="whitespace-nowrap p-2">
                    {{ formats.money(line[column.key], currency) }}
                </td>
            </tr>
        </tbody>
        <tfoot>
            <tr class="border-t border-zinc-200 font-semibold">
                <th scope="row" class="p-2 text-left">{{ totalLabel }}</th>
                <td v-for="column in columns" :key="column.key" class="whitespace-nowrap p-2">
                    {{ formats.money(totals[column.key], currency) }}
                </td>
            </tr>
        </tfoot>
    </table>
</template>
