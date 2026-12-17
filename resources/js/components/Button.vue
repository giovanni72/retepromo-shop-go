<script setup lang="ts">
import Icon from './Icon.vue';
import type { IconName } from './icons';

export type ButtonVariant = 'primary' | 'secondary' | 'cielo' | 'sabbia';
type ButtonStyle = ButtonVariant | 'danger' | 'text' | 'danger-text';

withDefaults(
    defineProps<{
        type?: 'button' | 'submit' | 'reset';
        variant?: ButtonStyle;
        size?: 'md' | 'sm';
        icon?: IconName;
    }>(),
    { type: 'button', variant: 'primary', size: 'md' },
);

const variants: Record<ButtonStyle, string> = {
    text: 'text-mare-800 enabled:hover:underline',
    'danger-text': 'text-red-700 enabled:hover:underline',
    primary: 'border-transparent bg-mare-600 text-white enabled:hover:bg-mare-800 focus-visible:outline-mare-600',
    secondary: 'border-zinc-300 bg-white text-zinc-800 enabled:hover:bg-zinc-50 focus-visible:outline-zinc-400',
    cielo: 'border-transparent bg-cielo-200 text-cielo-900 enabled:hover:bg-cielo-300 focus-visible:outline-cielo-700',
    sabbia: 'border-transparent bg-sabbia-200 text-sabbia-900 enabled:hover:bg-sabbia-300 focus-visible:outline-sabbia-700',
    danger: 'border-transparent bg-red-700 text-white enabled:hover:bg-red-800 focus-visible:outline-red-700',
};

const sizes = {
    md: { button: 'min-h-10 text-sm', text: 'gap-2 px-4 py-2', square: 'w-10' },
    sm: { button: 'min-h-8 text-xs', text: 'gap-1.5 px-3 py-1', square: 'w-8' },
};
</script>

<template>
    <button
        :type="type"
        class="inline-flex items-center justify-center font-medium transition-colors duration-150 focus-visible:outline-2 focus-visible:outline-offset-2 motion-safe:enabled:active:scale-[0.98] disabled:cursor-not-allowed disabled:opacity-50"
        :class="[
            variants[variant],
            variant === 'text' || variant === 'danger-text'
                ? 'gap-1 text-sm'
                : [
                      'rounded-lg border shadow-xs',
                      sizes[size].button,
                      icon && !$slots.default ? sizes[size].square : sizes[size].text,
                  ],
        ]"
    >
        <Icon v-if="icon" :name="icon" :size="size" />
        <slot />
    </button>
</template>
