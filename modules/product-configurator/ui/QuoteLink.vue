<script setup lang="ts">
import Icon from '@/components/Icon.vue';
import { useStoreLanguage } from '@/composables/storeLanguage';
const { text } = useStoreLanguage();
</script>
<template>
    <a
        href="#product-quote"
        class="inline-flex min-h-12 items-center justify-center gap-2 rounded-xl bg-mare-600 px-5 py-3 text-sm font-semibold tracking-wide text-white uppercase transition-colors hover:bg-mare-800"
    >
        <Icon name="list" />{{ text('Calcola preventivo', 'Get a quote') }}
    </a>
</template>
