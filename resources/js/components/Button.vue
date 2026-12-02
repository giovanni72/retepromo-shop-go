<script setup lang="ts">
import Icon from './Icon.vue';
import type { IconName } from './icons';

export type ButtonVariant = 'primary' | 'secondary' | 'cielo' | 'sabbia';

withDefaults(
    defineProps<{
        type?: 'button' | 'submit' | 'reset';
        variant?: ButtonVariant;
        size?: 'md' | 'sm';
        icon?: IconName;
    }>(),
    { type: 'button', variant: 'primary', size: 'md' },
);

const variants: Record<ButtonVariant, string> = {
    primary:
        '[--btn-bg:var(--color-mare-600)] [--btn-hi:var(--color-mare-500)] [--btn-edge:var(--color-mare-800)] [--btn-fg:white]',
    secondary:
        '[--btn-bg:var(--color-sand-600)] [--btn-hi:var(--color-sand-500)] [--btn-edge:var(--color-sand-800)] [--btn-fg:white]',
    cielo: '[--btn-bg:var(--color-cielo-300)] [--btn-hi:var(--color-cielo-200)] [--btn-edge:var(--color-cielo-700)] [--btn-fg:var(--color-cielo-900)]',
    sabbia: '[--btn-bg:var(--color-sabbia-300)] [--btn-hi:var(--color-sabbia-200)] [--btn-edge:var(--color-sabbia-700)] [--btn-fg:var(--color-sabbia-900)]',
};

const sizes = {
    md: { button: 'min-h-11 text-sm', text: 'gap-2 px-4 py-2', square: 'w-11' },
    sm: { button: 'min-h-7 text-xs', text: 'gap-1.5 px-2.5 py-0.5', square: 'w-7' },
};
</script>

<template>
    <button
        :type="type"
        class="relative inline-flex items-center justify-center rounded-lg border border-(--btn-edge) bg-linear-to-b from-(--btn-hi) to-(--btn-bg) font-semibold text-(--btn-fg) text-shadow-xs shadow-[0_3px_0_var(--btn-edge),0_6px_12px_-4px_rgb(0_0_0/0.35)] transition-all duration-150 before:pointer-events-none before:absolute before:inset-px before:rounded-[inherit] before:border before:border-white/45 before:border-b-transparent enabled:hover:brightness-105 enabled:active:shadow-[0_0_0_var(--btn-edge),0_1px_2px_rgb(0_0_0/0.3)] motion-safe:enabled:active:translate-y-[3px] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-(--btn-edge) disabled:cursor-not-allowed disabled:opacity-60 disabled:shadow-none"
        :class="[
            variants[variant],
            sizes[size].button,
            icon && !$slots.default ? sizes[size].square : sizes[size].text,
        ]"
    >
        <Icon v-if="icon" :name="icon" :size="size" />
        <slot />
    </button>
</template>
