<script setup lang="ts">
defineOptions({ inheritAttrs: false });
defineProps<{ danger?: boolean }>();
const model = defineModel<boolean | string[] | number[]>({ type: null });
</script>

<template>
    <input
        v-if="model !== undefined"
        v-model="model"
        type="checkbox"
        class="size-4"
        :class="danger ? 'accent-red-700' : 'accent-brand-800'"
        v-bind="$attrs"
    />
    <input
        v-else
        type="checkbox"
        class="size-4"
        :class="danger ? 'accent-red-700' : 'accent-brand-800'"
        v-bind="$attrs"
    />
</template>
