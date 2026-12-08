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
        <div class="divide-y divide-zinc-100">
            <details
                v-for="item in items"
                :key="item.id"
                :name="exclusive ? group : undefined"
                :open="item.open"
                class="group/item"
            >
                <summary
                    class="flex cursor-pointer list-none items-center justify-between gap-4 px-4 py-3.5 text-sm font-medium text-zinc-900 transition-colors outline-none group-first/item:rounded-t-xl group-last/item:not-group-open/item:rounded-b-xl hover:bg-zinc-50 focus-visible:bg-zinc-50 focus-visible:ring-2 focus-visible:ring-mare-500/40 focus-visible:ring-inset [&::-webkit-details-marker]:hidden"
                >
                    {{ item.title }}
                    <span
                        class="grid size-6 shrink-0 place-items-center text-zinc-400 transition-colors group-open/item:text-mare-600"
                        aria-hidden="true"
                    >
                        <Icon name="chevron-down" size="md" class="transition-transform group-open/item:rotate-180" />
                    </span>
                </summary>
                <div class="px-4 pt-0 pb-4 text-sm leading-relaxed text-zinc-600">
                    <slot :name="`item-${item.id}`">{{ item.content }}</slot>
                </div>
            </details>
        </div>
    </div>
</template>
