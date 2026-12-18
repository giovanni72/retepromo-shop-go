<script setup lang="ts">
import Icon from './Icon.vue';
import { buttonBase, buttonClasses, type ButtonSize, type ButtonStyle } from './buttonStyles';
import type { IconName } from './icons';

export type { ButtonVariant } from './buttonStyles';

withDefaults(
    defineProps<{
        type?: 'button' | 'submit' | 'reset';
        variant?: ButtonStyle;
        size?: ButtonSize;
        icon?: IconName;
    }>(),
    { type: 'button', variant: 'primary', size: 'md' },
);
</script>

<template>
    <button
        :type="type"
        :class="[
            buttonBase,
            'motion-safe:enabled:active:scale-[0.98] disabled:cursor-not-allowed disabled:opacity-50',
            buttonClasses(variant, size, !!icon && !$slots.default),
        ]"
    >
        <Icon v-if="icon" :name="icon" :size="size" />
        <slot />
    </button>
</template>
