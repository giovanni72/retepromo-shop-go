<script setup lang="ts" generic="Row extends Record<string, unknown>">
import { Link } from '@inertiajs/vue3';
import Icon from './Icon.vue';

export interface DataTableColumn<Row> {
    key: keyof Row & string;
    label: string;
    align?: 'left' | 'center' | 'right';
    sort?: { href: string; direction?: 'ascending' | 'descending' };
}

withDefaults(
    defineProps<{
        columns: DataTableColumn<Row>[];
        rows: Row[];
        rowKey: keyof Row & string;
        caption?: string;
        empty?: string;
    }>(),
    { empty: 'Nessun elemento da mostrare.' },
);

defineSlots<
    {
        [K in `cell-${keyof Row & string}`]?: (props: { row: Row; value: Row[keyof Row] }) => unknown;
    } & { actions?: (props: { row: Row }) => unknown; empty?: () => unknown }
>();

const alignments = { left: 'text-left', center: 'text-center', right: 'text-right' };
</script>

<template>
    <div class="surface-frame">
        <div
            class="relative overflow-x-auto rounded-lg border border-sabbia-700/30 bg-white focus-visible:outline-2 focus-visible:outline-brand-800"
            :role="caption ? 'region' : undefined"
            :aria-label="caption"
            :tabindex="caption ? 0 : undefined"
        >
            <table class="w-full border-separate border-spacing-0 text-sm text-zinc-800">
                <caption v-if="caption" class="sr-only">
                    {{ caption }}
                </caption>
                <thead>
                    <tr
                        class="bg-linear-to-b from-sabbia-200 to-sabbia-300 text-sabbia-900 shadow-[inset_0_1px_0_rgb(255_255_255/0.6)]"
                    >
                        <th
                            v-for="column in columns"
                            :key="column.key"
                            scope="col"
                            :aria-sort="column.sort?.direction"
                            class="border-b-[3px] border-sabbia-700 px-4 py-3 text-xs font-semibold tracking-wider whitespace-nowrap uppercase"
                            :class="alignments[column.align ?? 'left']"
                        >
                            <Link
                                v-if="column.sort"
                                :href="column.sort.href"
                                preserve-scroll
                                class="inline-flex items-center gap-1 rounded-sm hover:underline focus-visible:outline-2 focus-visible:outline-offset-2"
                            >
                                {{ column.label }}
                                <Icon
                                    v-if="column.sort.direction"
                                    name="chevron-down"
                                    size="sm"
                                    :class="{ 'rotate-180': column.sort.direction === 'ascending' }"
                                />
                            </Link>
                            <template v-else>{{ column.label }}</template>
                        </th>
                        <th
                            v-if="$slots.actions"
                            scope="col"
                            class="border-b-[3px] border-sabbia-700 px-4 py-3 text-right text-xs font-semibold tracking-wider uppercase"
                        >
                            <span class="sr-only">Azioni</span>
                        </th>
                    </tr>
                </thead>
                <tbody>
                    <tr
                        v-for="row in rows"
                        :key="String(row[rowKey])"
                        class="transition-colors even:bg-sabbia-200/30 hover:bg-cielo-200/50"
                    >
                        <td
                            v-for="column in columns"
                            :key="column.key"
                            class="border-b border-dashed border-sabbia-300 px-4 py-3 align-middle [tr:last-child>&]:border-b-0"
                            :class="alignments[column.align ?? 'left']"
                        >
                            <slot :name="`cell-${column.key}`" :row="row" :value="row[column.key]">
                                {{ row[column.key] }}
                            </slot>
                        </td>
                        <td
                            v-if="$slots.actions"
                            class="border-b border-dashed border-sabbia-300 px-4 py-2 text-right [tr:last-child>&]:border-b-0"
                        >
                            <div class="inline-flex items-center gap-2">
                                <slot name="actions" :row="row" />
                            </div>
                        </td>
                    </tr>
                    <tr v-if="!rows.length">
                        <td
                            :colspan="columns.length + ($slots.actions ? 1 : 0)"
                            class="px-4 py-10 text-center text-zinc-500"
                        >
                            <slot name="empty">{{ empty }}</slot>
                        </td>
                    </tr>
                </tbody>
            </table>
        </div>
    </div>
</template>
