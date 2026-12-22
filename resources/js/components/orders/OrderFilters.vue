<script setup lang="ts">
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/shop.json';

import { Link } from '@inertiajs/vue3';
import { useStoreLanguage } from '../../composables/storeLanguage';

const tr = useInterfaceLanguage(messagesIT);
export type OrderCounts = { payment: number; proof: number; processing: number };
defineProps<{ counts: OrderCounts; filter?: string }>();
const { text, path } = useStoreLanguage();
const keys = ['payment', 'proof', 'processing'] as const;
const labels = {
    payment: ['Da pagare', 'Payment due'],
    proof: ['Bozze da approvare', 'Proofs to approve'],
    processing: ['In lavorazione o produzione', 'Processing or in production'],
};
</script>
<template>
    <nav
        v-if="filter || keys.some((k) => counts[k])"
        :aria-label="tr('Filter orders')"
        class="flex flex-wrap gap-2 text-sm"
    >
        <Link
            v-if="filter !== undefined"
            :href="path('/account/orders')"
            :aria-current="!filter ? 'page' : undefined"
            class="rounded-lg border border-zinc-200 bg-white px-4 py-3 hover:border-brand-500 aria-[current=page]:bg-brand-700 aria-[current=page]:text-white"
            >{{ tr('All') }}</Link
        >
        <template v-for="k in keys" :key="k">
            <Link
                v-if="counts[k] || filter === k"
                :href="path('/account/orders?filter=' + k)"
                :aria-current="filter === k ? 'page' : undefined"
                class="rounded-lg border border-zinc-200 bg-white px-4 py-3 hover:border-brand-500 aria-[current=page]:bg-brand-700 aria-[current=page]:text-white"
                ><strong class="mr-2">{{ counts[k] }}</strong>{{ text(labels[k][0], labels[k][1]) }}</Link
            >
        </template>
    </nav>
</template>
