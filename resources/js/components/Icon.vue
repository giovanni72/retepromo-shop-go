<script setup lang="ts">
import { iconPaths, type IconName } from './icons';

defineProps<{ name: IconName }>();
</script>

<template>
    <svg
        xmlns="http://www.w3.org/2000/svg"
        fill="none"
        viewBox="0 0 24 24"
        stroke-width="1.5"
        stroke="currentColor"
        aria-hidden="true"
        class="size-5 shrink-0"
    >
        <path stroke-linecap="round" stroke-linejoin="round" :d="iconPaths[name]" />
    </svg>
</template>
