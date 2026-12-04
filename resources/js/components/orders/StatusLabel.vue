<script setup lang="ts">
defineProps<{ name: string; color?: string }>();
</script>
<template>
    <span class="inline-flex items-center gap-1.5 rounded-md bg-zinc-100 px-2 py-1 text-sm font-medium text-zinc-900">
        <span
            v-if="color"
            aria-hidden="true"
            class="size-2.5 shrink-0 rounded-full border border-black/15"
            :style="{ backgroundColor: color }"
        ></span>
        {{ name }}
    </span>
</template>
