<script setup lang="ts">
import { useRegionalDate } from '../../../composables/regionalDate';
import { Head } from '@inertiajs/vue3';
import PageHeader from '../../../components/PageHeader.vue';

import Card from '../../../components/Card.vue';
import CatalogPager from '../../../components/catalog/CatalogPager.vue';
import StatusLabel from '../../../components/orders/StatusLabel.vue';
import type { Page } from '../../../types/catalog';

type Entry = {
    comment: string;
    notified: boolean;
    revision: number;
    name_it: string;
    color: string;
    admin_id: number | null;
    created_at: string;
};
const props = defineProps<{ orderID: number; history: Page<Entry> }>();
const title = 'Cronologia stati · Ordine #' + props.orderID;
const regionalDate = useRegionalDate();
</script>
<template>
    <Head :title="title" />
    <PageHeader
        title="Cronologia stati"
        :back-href="'/admin/orders/' + orderID"
        :back-label="'Ordine #' + orderID"
        description="Ogni cambio di stato dell’ordine, con data e operatore."
    />
    <Card title="Cronologia degli stati" icon="list">
        <p v-if="!history.data.length" class="text-sm text-zinc-600">Nessun cambio di stato registrato.</p>
        <ol v-else class="divide-y divide-zinc-100">
            <li
                v-for="entry in history.data"
                :key="entry.revision"
                class="flex flex-wrap items-center justify-between gap-2 py-3 text-sm"
            >
                <StatusLabel :name="entry.name_it" :color="entry.color" />
                <p>
                    {{ regionalDate(entry.created_at) }}
                    <span v-if="entry.admin_id">· Operatore #{{ entry.admin_id }}</span>
                </p>
                <p v-if="entry.notified" class="text-xs">Notifica richiesta</p>
                <p v-if="entry.comment" class="w-full break-words whitespace-pre-wrap">{{ entry.comment }}</p>
            </li>
        </ol>
        <CatalogPager :page="history" label="Pagine cronologia stati" />
    </Card>
</template>
