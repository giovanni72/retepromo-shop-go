<script setup lang="ts">
import type { ButtonVariant } from './Button.vue';

withDefaults(defineProps<{ variant?: ButtonVariant; dot?: boolean }>(), { variant: 'sabbia' });

const variants: Record<ButtonVariant, string> = {
    primary: 'border-mare-800 bg-mare-600 text-white',
    secondary: 'border-sand-800 bg-sand-600 text-white',
    cielo: 'border-cielo-700/50 bg-cielo-200 text-cielo-900',
    sabbia: 'border-sabbia-700/50 bg-sabbia-200 text-sabbia-900',
};
</script>

<template>
    <span
        class="inline-flex items-center gap-1.5 rounded-full border px-2.5 py-0.5 text-xs font-semibold whitespace-nowrap shadow-[inset_0_0_0_1.5px_rgb(255_255_255/0.45)]"
        :class="variants[variant]"
    >
        <span v-if="dot" class="size-1.5 rounded-full bg-current ring-2 ring-current/25" aria-hidden="true" />
        <slot />
    </span>
</template>
