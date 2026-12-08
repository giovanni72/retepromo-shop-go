<script setup lang="ts">
import { ref, useId } from 'vue';

withDefaults(defineProps<{ text: string; placement?: 'top' | 'bottom' }>(), { placement: 'top' });
defineSlots<{ default(props: { describedBy: string }): unknown }>();

const id = useId();
const open = ref(false);

const placements = {
    top: 'bottom-full mb-2 after:top-full after:border-t-zinc-900',
    bottom: 'top-full mt-2 after:bottom-full after:border-b-zinc-900',
};
</script>

<template>
    <span
        class="relative inline-flex"
        @mouseenter="open = true"
        @mouseleave="open = false"
        @focusin="open = true"
        @focusout="open = false"
        @keydown.esc="open = false"
    >
        <slot :described-by="id" />
        <span
            :id="id"
            role="tooltip"
            class="pointer-events-none absolute left-1/2 z-20 -translate-x-1/2 rounded-md bg-zinc-900 px-2 py-1 text-xs font-medium whitespace-nowrap text-white shadow-md transition duration-150 after:absolute after:left-1/2 after:-translate-x-1/2 after:border-4 after:border-transparent"
            :class="[placements[placement], open ? 'visible opacity-100' : 'invisible opacity-0']"
        >
            {{ text }}
        </span>
    </span>
</template>
