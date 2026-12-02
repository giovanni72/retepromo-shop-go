<script setup lang="ts">
import { ref, useId } from 'vue';

withDefaults(defineProps<{ text: string; placement?: 'top' | 'bottom' }>(), { placement: 'top' });
defineSlots<{ default(props: { describedBy: string }): unknown }>();

const id = useId();
const open = ref(false);

const placements = {
    top: 'bottom-full mb-2.5 after:top-full after:border-t-mare-800',
    bottom: 'top-full mt-2.5 after:bottom-full after:border-b-mare-800',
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
            class="pointer-events-none absolute left-1/2 z-20 -translate-x-1/2 rounded-md border border-mare-800 bg-mare-600 px-2.5 py-1.5 text-xs font-medium whitespace-nowrap text-white shadow-[inset_0_0_0_1px_rgb(255_255_255/0.25),0_2px_0_var(--color-mare-800),0_6px_12px_-6px_rgb(0_0_0/0.4)] transition duration-150 after:absolute after:left-1/2 after:-translate-x-1/2 after:border-[6px] after:border-transparent"
            :class="[placements[placement], open ? 'visible opacity-100' : 'invisible opacity-0']"
        >
            {{ text }}
        </span>
    </span>
</template>
