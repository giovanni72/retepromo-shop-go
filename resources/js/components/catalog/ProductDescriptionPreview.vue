<script setup lang="ts">
import { computed, ref } from 'vue';

const props = defineProps<{ description: string; name: string }>();
const expanded = ref(false);
const compact = computed(() => props.description.replace(/\s+/gu, ' '));
const preview = computed(() => {
    const start = compact.value.match(/^.{48}(?=.)/u)?.[0];
    if (!start) return compact.value;
    if (compact.value[start.length] === ' ') return start + '…';
    const boundary = start.lastIndexOf(' ');
    return (boundary > 24 ? start.slice(0, boundary) : start.trimEnd()) + '…';
});
</script>

<template>
    <p class="mt-1 min-w-40 max-w-xs text-xs leading-4 text-zinc-600 wrap-anywhere">
        <span v-if="!expanded">{{ preview }}</span>
        <span v-else class="whitespace-pre-line">{{ description }}</span>
        <button
            v-if="preview !== compact"
            type="button"
            class="ms-1 cursor-pointer font-semibold whitespace-nowrap text-mare-800 hover:underline"
            :aria-expanded="expanded"
            @click="expanded = !expanded"
        >
            {{ expanded ? 'Mostra meno' : 'Leggi tutto' }}
            <span class="sr-only">la descrizione di {{ name }}</span>
        </button>
    </p>
</template>
