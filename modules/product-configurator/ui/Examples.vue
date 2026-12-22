<script setup lang="ts">
import { useInterfaceLanguage } from '../../../resources/js/composables/interfaceLanguage';
import messagesIT from '../../../resources/translations/ui/configurator.json';

import { computed } from 'vue';
import type { ConfiguratorData } from './productQuote';
import PriceAmount from '@/components/PriceAmount.vue';
import { useStoreMoney } from '@/composables/storeMoney';

const tr = useInterfaceLanguage(messagesIT, 'configurator');
const props = defineProps<{ catalog: ConfiguratorData }>();
const { priceParts } = useStoreMoney();

const startingPrices = computed(() => {
    const examples = props.catalog.examples ?? [];
    const neutral = examples.toSorted((a, b) => a.neutral - b.neutral)[0];
    const printed = examples.filter((row) => row.printed !== null).sort((a, b) => a.printed! - b.printed!)[0];
    return {
        neutral: neutral && { net: neutral.neutral_net!, amount: neutral.neutral, quantity: neutral.quantity },
        printed: printed && { net: printed.printed_net!, amount: printed.printed!, quantity: printed.quantity },
    };
});
</script>
<template>
    <div v-if="startingPrices.neutral" class="grid gap-3 sm:grid-cols-2">
        <div class="grid gap-1 rounded-2xl border border-zinc-200 bg-white p-4">
            <span class="text-xs text-zinc-600">{{ tr('Plain, from') }}</span>
            <strong class="text-xl text-zinc-950 tabular-nums"
                ><PriceAmount :parts="priceParts(startingPrices.neutral.net, startingPrices.neutral.amount)"
            /></strong>
            <span class="text-xs text-zinc-500"
                >{{ tr('for') }} {{ startingPrices.neutral.quantity }} {{ tr('pcs') }}</span
            >
        </div>
        <div v-if="startingPrices.printed" class="grid gap-1 rounded-2xl bg-zinc-900 p-4 text-white">
            <span class="text-xs text-zinc-300">{{ tr('Printed, from') }}</span>
            <strong class="text-xl tabular-nums"
                ><PriceAmount :parts="priceParts(startingPrices.printed.net, startingPrices.printed.amount)"
            /></strong>
            <span class="text-xs text-zinc-400"
                >{{ tr('for') }} {{ startingPrices.printed.quantity }} {{ tr('pcs') }}</span
            >
        </div>
    </div>
</template>
