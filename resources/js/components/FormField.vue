<script setup lang="ts">
defineProps<{ id: string; label: string; error?: string; hint?: string }>();
</script>

<template>
    <div class="flex flex-col gap-1.5">
        <div class="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-1">
            <label :for="id" class="text-sm font-medium text-zinc-900">{{ label }}</label>
            <slot name="action" />
        </div>
        <slot :described-by="error ? `${id}-error` : hint ? `${id}-hint` : undefined" />
        <p v-if="error" :id="`${id}-error`" role="alert" class="text-sm text-red-700">{{ error }}</p>
        <p v-else-if="hint" :id="`${id}-hint`" class="text-sm text-zinc-600">{{ hint }}</p>
    </div>
</template>
