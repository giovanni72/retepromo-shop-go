<script setup lang="ts">
import Icon from '../Icon.vue';

defineProps<{
    title: string;
    /** The current choice, readable while the section is closed. */
    value?: string;
    open?: boolean;
}>();
</script>

<template>
    <details :open="open" class="group/section border-t border-zinc-100 px-5 py-4">
        <summary
            class="flex cursor-pointer list-none items-center justify-between gap-3 rounded text-sm font-semibold text-zinc-900 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand-600 [&::-webkit-details-marker]:hidden"
        >
            <span class="shrink-0">{{ title }}</span>
            <span v-if="value" class="ml-auto min-w-0 truncate font-medium text-brand-800">{{ value }}</span>
            <Icon
                name="chevron-down"
                size="sm"
                class="shrink-0 text-zinc-500 transition-transform group-open/section:rotate-180"
            />
        </summary>
        <div class="mt-3 grid gap-2"><slot /></div>
    </details>
</template>
