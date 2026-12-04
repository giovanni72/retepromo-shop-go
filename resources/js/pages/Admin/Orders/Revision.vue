<script setup lang="ts">
import { useRegionalDate } from '../../../composables/regionalDate';
import { Head, Link, setLayoutProps } from '@inertiajs/vue3';
import { onMounted, ref } from 'vue';

import CommercialSummary from '../../../components/orders/CommercialSummary.vue';
import { type OrderSnapshot } from '../../../types/orders';

const props = defineProps<{
    orderID: number;
    beforeLineIds: number[] | null;
    afterLineIds: number[] | null;
    record: {
        revision: number;
        previous: OrderSnapshot | null;
        snapshot: OrderSnapshot;
        reason: string;
        admin_id: number | null;
        created_at: string;
    };
}>();
const title = props.record.revision ? 'Revisione ' + props.record.revision : 'Creazione manuale';
setLayoutProps({ title });
const regionalDate = useRegionalDate();
const selectedLineId = ref<number>();
onMounted(() => {
    const hash = window.location.hash;
    const lineId = Number(hash.match(/^#order-line-(\d+)$/)?.[1]);
    if (!props.beforeLineIds?.includes(lineId) && !props.afterLineIds?.includes(lineId)) return;
    selectedLineId.value = lineId;
    document.getElementById(hash.slice(1))?.scrollIntoView();
});
</script>
<template>
    <Head :title="title" />
    <Link :href="'/admin/orders/' + orderID" class="w-fit text-sm font-medium text-brand-800 hover:underline"
        >← Ordine #{{ orderID }}</Link
    >
    <div class="grid gap-1 text-sm">
        <p>
            {{ regionalDate(record.created_at) }} <span v-if="record.admin_id">· Operatore #{{ record.admin_id }}</span>
        </p>
        <p class="font-semibold">{{ record.reason }}</p>
    </div>
    <section v-if="record.previous" class="grid gap-3">
        <h2 class="text-lg font-semibold">Prima della revisione</h2>
        <p class="text-sm">{{ record.previous.name }} · {{ record.previous.email }}</p>
        <CommercialSummary :snapshot="record.previous" :line-ids="beforeLineIds" :selected-line-id="selectedLineId" />
    </section>
    <section class="grid gap-3">
        <h2 class="text-lg font-semibold">{{ record.revision ? 'Dopo la revisione' : 'Ordine confermato' }}</h2>
        <p class="text-sm">{{ record.snapshot.name }} · {{ record.snapshot.email }}</p>
        <CommercialSummary :snapshot="record.snapshot" :line-ids="afterLineIds" :selected-line-id="selectedLineId" />
    </section>
</template>
