<script setup lang="ts">
defineProps<{ asideFirst?: boolean }>();
</script>

<template>
    <div class="grid items-start gap-6 lg:grid-cols-[minmax(0,1fr)_20rem]">
        <div class="grid min-w-0 gap-6">
            <slot />
        </div>
        <!-- top-22 keeps the sticky aside clear of the 4rem sticky admin top bar. -->
        <aside
            v-if="$slots.aside"
            class="grid min-w-0 gap-6 lg:sticky lg:top-22"
            :class="{ 'max-lg:order-first': asideFirst }"
        >
            <slot name="aside" />
        </aside>
    </div>
</template>
