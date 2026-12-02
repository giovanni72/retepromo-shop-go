<script setup lang="ts">
import { iconPaths, type IconName } from './icons';

withDefaults(defineProps<{ name: IconName; size?: 'sm' | 'md' | 'lg' }>(), { size: 'lg' });

const sizes = { sm: 'size-3.5', md: 'size-4', lg: 'size-5' };
</script>

<template>
    <svg
        xmlns="http://www.w3.org/2000/svg"
        fill="none"
        viewBox="0 0 24 24"
        stroke-width="1.5"
        stroke="currentColor"
        aria-hidden="true"
        class="shrink-0"
        :class="sizes[size]"
    >
        <path stroke-linecap="round" stroke-linejoin="round" :d="iconPaths[name]" />
    </svg>
</template>
