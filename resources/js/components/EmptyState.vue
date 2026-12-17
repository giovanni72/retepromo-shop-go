<script setup lang="ts">
import Icon from './Icon.vue';
import type { IconName } from './icons';

defineProps<{ title: string; description?: string; icon?: IconName }>();
</script>

<template>
    <div
        class="flex flex-col items-center gap-3 rounded-xl border border-dashed border-zinc-300 bg-zinc-50/60 px-6 py-8 text-center"
    >
        <span
            v-if="icon"
            class="grid size-11 place-items-center rounded-full bg-white text-zinc-500 shadow-xs ring-1 ring-zinc-200"
        >
            <Icon :name="icon" />
        </span>
        <div class="grid gap-1">
            <p class="text-sm font-semibold text-zinc-900">{{ title }}</p>
            <p v-if="description" class="max-w-sm text-sm text-zinc-600">
                {{ description }}
            </p>
        </div>
        <div v-if="$slots.default" class="mt-1 flex flex-wrap justify-center gap-2">
            <slot />
        </div>
    </div>
</template>
