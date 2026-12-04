<script setup lang="ts">
import { useRegionalDate } from '../../../composables/regionalDate';
import { Head, Link, setLayoutProps } from '@inertiajs/vue3';

import Card from '../../../components/Card.vue';
import CatalogPager from '../../../components/catalog/CatalogPager.vue';
import StatusLabel from '../../../components/orders/StatusLabel.vue';
import type { Page } from '../../../types/catalog';

type Entry = { revision: number; name_it: string; color: string; admin_id: number | null; created_at: string };
const props = defineProps<{ orderID: number; history: Page<Entry> }>();
const title = 'Cronologia stati · Ordine #' + props.orderID;
setLayoutProps({ title });
const regionalDate = useRegionalDate();
</script>
<template>
    <Head :title="title" />
    <Link :href="'/admin/orders/' + orderID" class="w-fit text-sm font-medium text-brand-800 hover:underline"
        >← Ordine #{{ orderID }}</Link
    >
    <Card title="Cronologia degli stati">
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
            </li>
        </ol>
        <CatalogPager :page="history" label="Pagine cronologia stati" />
    </Card>
</template>
