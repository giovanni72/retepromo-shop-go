<script setup lang="ts" generic="Row extends Record<string, unknown>">
import { Link } from '@inertiajs/vue3';
import { useInterfaceLanguage } from '../composables/interfaceLanguage';
import Icon from './Icon.vue';

export interface DataTableColumn<Row> {
    key: keyof Row & string;
    label: string;
    rowHeader?: boolean;
    align?: 'left' | 'center' | 'right';
    sort?: { href: string; direction?: 'ascending' | 'descending' };
}

defineProps<{
    columns: DataTableColumn<Row>[];
    rows: Row[];
    rowKey: keyof Row & string;
    caption?: string;
    empty?: string;
    sortOnly?: string[];
}>();
const t = useInterfaceLanguage({});

defineSlots<
    {
        [K in `cell-${keyof Row & string}`]?: (props: { row: Row; value: Row[keyof Row] }) => unknown;
    } & {
        [K in `header-${keyof Row & string}`]?: () => unknown;
    } & { actions?: (props: { row: Row }) => unknown; empty?: () => unknown }
>();

const alignments = { left: 'text-left', center: 'text-center', right: 'text-right' };
</script>

<template>
    <div class="surface-frame overflow-hidden">
        <div
            class="relative overflow-x-auto focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-mare-600"
            :role="caption ? 'region' : undefined"
            :aria-label="caption"
            :tabindex="caption ? 0 : undefined"
        >
            <table class="w-full border-separate border-spacing-0 text-sm text-zinc-800">
                <caption v-if="caption" class="sr-only">
                    {{ caption }}
                </caption>
                <thead>
                    <tr class="bg-zinc-50/80 text-zinc-500">
                        <th
                            v-for="column in columns"
                            :key="column.key"
                            scope="col"
                            :aria-sort="column.sort?.direction"
                            class="border-b border-zinc-200 px-4 py-2.5 text-xs font-medium whitespace-nowrap"
                            :class="alignments[column.align ?? 'left']"
                        >
                            <Link
                                v-if="column.sort"
                                :href="column.sort.href"
                                :only="sortOnly"
                                preserve-scroll
                                class="inline-flex items-center gap-1 rounded-sm hover:text-zinc-900 focus-visible:outline-2 focus-visible:outline-offset-2"
                            >
                                {{ column.label }}
                                <Icon
                                    v-if="column.sort.direction"
                                    name="chevron-down"
                                    size="sm"
                                    :class="{ 'rotate-180': column.sort.direction === 'ascending' }"
                                />
                            </Link>
                            <slot v-else :name="`header-${column.key}`">{{ column.label }}</slot>
                        </th>
                        <th
                            v-if="$slots.actions"
                            scope="col"
                            class="border-b border-zinc-200 px-4 py-2.5 text-right text-xs font-medium"
                        >
                            <span class="sr-only">{{ t('Azioni', 'Actions') }}</span>
                        </th>
                    </tr>
                </thead>
                <tbody>
                    <tr v-for="row in rows" :key="String(row[rowKey])" class="transition-colors hover:bg-zinc-50">
                        <component
                            :is="column.rowHeader ? 'th' : 'td'"
                            :scope="column.rowHeader ? 'row' : undefined"
                            v-for="column in columns"
                            :key="column.key"
                            class="border-b border-zinc-100 px-4 py-3 align-middle font-normal [tr:last-child>&]:border-b-0"
                            :class="alignments[column.align ?? 'left']"
                        >
                            <slot :name="`cell-${column.key}`" :row="row" :value="row[column.key]">
                                {{ row[column.key] }}
                            </slot>
                        </component>
                        <td
                            v-if="$slots.actions"
                            class="border-b border-zinc-100 px-4 py-2 text-right [tr:last-child>&]:border-b-0"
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
                            <slot name="empty">{{
                                empty ?? t('Nessun elemento da mostrare.', 'No items to show.')
                            }}</slot>
                        </td>
                    </tr>
                </tbody>
            </table>
        </div>
    </div>
</template>
