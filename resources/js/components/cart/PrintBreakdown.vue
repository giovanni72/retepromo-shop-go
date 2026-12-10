<script setup lang="ts">
import type { CartPrint } from '../../types/cart';
import { minorMoney } from '../../types/catalog';
import { useStoreMoney } from '../../composables/storeMoney';
import { useStoreLanguage } from '../../composables/storeLanguage';

defineProps<{ prints?: CartPrint[]; orderCurrency?: string }>();
const { locale } = useStoreLanguage();
const { currency } = useStoreMoney();
</script>
<template>
    <ul v-if="prints?.length" class="grid gap-1 text-sm text-zinc-700">
        <li v-for="print in prints" :key="print.combination_id">
            {{ print.position }} · {{ print.technique }} {{ print.format }} ·
            {{ minorMoney(print.gross, orderCurrency ?? currency, locale === 'en' ? 'en-GB' : 'it-IT') }}
            <span v-if="print.filename" class="block wrap-anywhere">{{ print.filename }}</span>
        </li>
    </ul>
</template>
