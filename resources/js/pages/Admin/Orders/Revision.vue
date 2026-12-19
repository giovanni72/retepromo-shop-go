<script setup lang="ts">
import { useRegionalDate } from '../../../composables/regionalDate';
import { Head } from '@inertiajs/vue3';
import Card from '../../../components/Card.vue';
import PageHeader from '../../../components/PageHeader.vue';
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
    <PageHeader :title="title" :back-href="'/admin/orders/' + orderID" :back-label="'Ordine #' + orderID">
        <template #actions
            ><a
                class="font-medium text-mare-800 underline"
                :href="`/admin/orders/${orderID}/history/${record.revision}/pdf`"
                download
                >Scarica revisione PDF</a
            ></template
        ><template #description>
            {{ regionalDate(record.created_at) }} <span v-if="record.admin_id">· Operatore #{{ record.admin_id }}</span>
            <span class="block font-medium text-zinc-900">{{ record.reason }}</span>
        </template>
    </PageHeader>
    <Card v-if="record.previous" title="Prima della revisione" icon="document">
        <p class="text-sm">{{ record.previous.name }} · {{ record.previous.email }}</p>
        <CommercialSummary :snapshot="record.previous" :line-ids="beforeLineIds" :selected-line-id="selectedLineId" />
    </Card>
    <Card :title="record.revision ? 'Dopo la revisione' : 'Ordine confermato'" icon="document">
        <p class="text-sm">{{ record.snapshot.name }} · {{ record.snapshot.email }}</p>
        <CommercialSummary :snapshot="record.snapshot" :line-ids="afterLineIds" :selected-line-id="selectedLineId" />
    </Card>
</template>
