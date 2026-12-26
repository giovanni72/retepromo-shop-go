<script setup lang="ts">
import Icon from '../Icon.vue';
import type { IconName } from '../icons';
defineProps<{ icon: IconName; label: string }>();
</script>
<template>
    <button
        type="button"
        class="grid size-8 shrink-0 place-items-center rounded-full text-zinc-500 hover:bg-zinc-100 hover:text-mare-800 aria-pressed:bg-mare-500/10 disabled:opacity-40 max-sm:size-7"
        :title="label"
        :aria-label="label"
    >
        <Icon :name="icon" size="md" />
    </button>
</template>
