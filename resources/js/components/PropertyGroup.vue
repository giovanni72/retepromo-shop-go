<script setup lang="ts">
defineProps<{ title: string }>();
</script>

<template>
    <section class="max-w-4xl">
        <h3 class="px-4 pt-4 pb-1.5 font-semibold text-zinc-900">{{ title }}</h3>
        <dl><slot /></dl>
    </section>
</template>
