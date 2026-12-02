<script setup lang="ts">
import { useId } from 'vue';

import Icon from './Icon.vue';

export interface AccordionItem {
    id: string;
    title: string;
    content?: string;
    open?: boolean;
}

defineProps<{ items: AccordionItem[]; exclusive?: boolean }>();
defineSlots<{ [K in `item-${string}`]?: () => unknown }>();

const group = useId();
</script>

<template>
    <div class="surface-frame">
        <div class="divide-y divide-dashed divide-sabbia-300 rounded-lg border border-sabbia-700/30 bg-white">
            <details
                v-for="item in items"
                :key="item.id"
                :name="exclusive ? group : undefined"
                :open="item.open"
                class="group/item"
            >
                <summary
                    class="flex cursor-pointer list-none items-center justify-between gap-4 px-4 py-3.5 text-sm font-semibold text-zinc-900 transition-colors outline-none group-open/item:bg-sabbia-200/40 group-open/item:text-sabbia-900 group-first/item:rounded-t-lg group-last/item:not-group-open/item:rounded-b-lg hover:bg-cielo-200/40 focus-visible:bg-cielo-200/60 focus-visible:ring-2 focus-visible:ring-mare-500/40 focus-visible:ring-inset [&::-webkit-details-marker]:hidden"
                >
                    {{ item.title }}
                    <span
                        class="grid size-7 shrink-0 place-items-center rounded-md border border-sabbia-700/30 bg-linear-to-b from-sabbia-200 to-sabbia-300 text-sabbia-900 shadow-[0_2px_0_var(--color-sabbia-700)] transition group-open/item:border-mare-800/40 group-open/item:from-mare-500 group-open/item:to-mare-600 group-open/item:text-white group-open/item:shadow-[0_2px_0_var(--color-mare-800)]"
                        aria-hidden="true"
                    >
                        <Icon name="chevron-down" size="md" class="transition-transform group-open/item:rotate-180" />
                    </span>
                </summary>
                <div class="px-4 pt-1 pb-4 text-sm leading-relaxed text-zinc-700">
                    <slot :name="`item-${item.id}`">{{ item.content }}</slot>
                </div>
            </details>
        </div>
    </div>
</template>
