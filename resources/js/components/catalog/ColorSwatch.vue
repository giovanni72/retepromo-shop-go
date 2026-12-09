<script setup lang="ts">
import { computed } from 'vue';
import type { Swatch } from '../../types/catalog';

const props = withDefaults(defineProps<{ swatch?: Swatch | null; size?: 'sm' | 'card' | 'md' }>(), { size: 'md' });

// Two or three hex codes are bicolour or melange garments: split the disc into equal slices.
const background = computed(() => {
    if (props.swatch?.image) return `center / cover no-repeat url("${encodeURI(props.swatch.image)}")`;
    const hex = props.swatch?.hex_codes ?? [];
    if (hex.length < 2) return hex[0];
    const slice = 100 / hex.length;
    const stops = hex.map((color, i) => `${color} ${i * slice}% ${(i + 1) * slice}%`);
    return `linear-gradient(135deg, ${stops.join(', ')})`;
});
</script>

<template>
    <span
        v-if="background"
        aria-hidden="true"
        class="inline-block shrink-0 rounded-full ring-1 ring-zinc-900/15 ring-inset"
        :class="{ sm: 'size-4', card: 'size-5', md: 'size-8' }[size]"
        :style="{ background }"
    />
</template>
