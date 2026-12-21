<script setup lang="ts">
import type { PricePart } from '../types/priceDisplay';

defineProps<{ parts: PricePart[] | null }>();
</script>

<template>
    <span v-if="parts"
        ><template v-for="({ amount, tax }, index) in parts" :key="index"
            >{{ index ? ' (' : '' }}{{ amount }} <span class="price-tax">{{ tax }}</span
            >{{ index ? ')' : '' }}</template
        ></span
    >
    <span v-else>—</span>
</template>
