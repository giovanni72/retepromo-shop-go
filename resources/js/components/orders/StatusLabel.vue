<script setup lang="ts">
defineProps<{ name: string; color?: string }>();
</script>
<template>
    <span class="status-badge" :style="color ? { '--status-color': color } : undefined">{{ name }}</span>
</template>
