<script setup lang="ts">
defineProps<{ title?: string }>();
</script>

<template>
    <section class="flex flex-col rounded-xl border border-zinc-200 bg-white shadow-xs">
        <header
            v-if="title || $slots.actions"
            class="flex items-center justify-between gap-4 border-b border-zinc-100 px-5 py-4"
        >
            <h2 class="text-sm font-semibold text-zinc-900">{{ title }}</h2>
            <slot name="actions" />
        </header>
        <div class="flex grow flex-col gap-3 p-5">
            <slot />
        </div>
    </section>
</template>
