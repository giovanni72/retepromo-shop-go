<script setup lang="ts">
import type { ButtonVariant } from './Button.vue';

withDefaults(defineProps<{ variant?: ButtonVariant; dot?: boolean }>(), { variant: 'sabbia' });

const variants: Record<ButtonVariant, string> = {
    primary: 'bg-mare-500/10 text-mare-800 ring-mare-600/20',
    secondary: 'bg-zinc-100 text-zinc-700 ring-zinc-500/15',
    cielo: 'bg-cielo-200/60 text-cielo-900 ring-cielo-700/20',
    sabbia: 'bg-sabbia-200/60 text-sabbia-900 ring-sabbia-700/20',
};
</script>

<template>
    <span
        class="inline-flex items-center gap-1.5 rounded-full px-2 py-0.5 text-xs font-medium whitespace-nowrap ring-1 ring-inset"
        :class="variants[variant]"
    >
        <span v-if="dot" class="size-1.5 rounded-full bg-current" aria-hidden="true" />
        <slot />
    </span>
</template>
