<script setup lang="ts">
import { Link } from '@inertiajs/vue3';

import { buttonBase, buttonClasses, type ButtonSize, type ButtonStyle } from './buttonStyles';
import Icon from './Icon.vue';
import type { IconName } from './icons';

withDefaults(defineProps<{ href: string; icon?: IconName; variant?: ButtonStyle; size?: ButtonSize }>(), {
    variant: 'primary',
    size: 'md',
});
</script>

<template>
    <Link :href="href" :class="[buttonBase, buttonClasses(variant, size, !!icon && !$slots.default, true)]">
        <Icon v-if="icon" :name="icon" :size="size" /><slot />
    </Link>
</template>
