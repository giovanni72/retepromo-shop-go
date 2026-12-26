<script setup lang="ts">
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import messagesIT from '../../../../translations/ui/adminOrders.json';

import { useRegionalDate } from '../../../composables/regionalDate';
import { Head } from '@inertiajs/vue3';
import PageHeader from '../../../components/PageHeader.vue';

import Card from '../../../components/Card.vue';
import CatalogPager from '../../../components/catalog/CatalogPager.vue';
import StatusLabel from '../../../components/orders/StatusLabel.vue';
import { statusName } from '../../../components/orders/statusOptions';
import type { OrderStatus } from '../../../types/orders';
import type { Page } from '../../../types/catalog';

const tr = useInterfaceLanguage(messagesIT);
type Entry = Pick<OrderStatus, 'role' | 'name_it' | 'color'> & {
    comment: string;
    notified: boolean;
    revision: number;
    admin_id: number | null;
    created_at: string;
};
const props = defineProps<{ orderID: number; history: Page<Entry>; pickup: boolean }>();
const title = tr('Cronologia stati · Ordine', 'Status history · Order') + ' #' + props.orderID;
const regionalDate = useRegionalDate();
</script>
<template>
    <Head :title="title" />
    <PageHeader
        :title="tr('Country history')"
        :back-href="'/admin/orders/' + orderID"
        :back-label="tr('Ordine', 'Order') + ' #' + orderID"
        :description="tr('Every change of status of the order, with date and operator.')"
    />
    <Card :title="tr('Chronology of states')" icon="list">
        <p v-if="!history.data.length" class="text-sm text-zinc-600">{{ tr('No change of status recorded.') }}</p>
        <ol v-else class="divide-y divide-zinc-100">
            <li
                v-for="entry in history.data"
                :key="entry.revision"
                class="flex flex-wrap items-center justify-between gap-2 py-3 text-sm"
            >
                <StatusLabel :name="statusName(entry, pickup)" :color="entry.color" />
                <p>
                    {{ regionalDate(entry.created_at) }}
                    <span v-if="entry.admin_id">{{ tr('- Operator #') }}{{ entry.admin_id }}</span>
                </p>
                <p v-if="entry.notified" class="text-xs">{{ tr('Notification request') }}</p>
                <p v-if="entry.comment" class="w-full break-words whitespace-pre-wrap">{{ entry.comment }}</p>
            </li>
        </ol>
        <CatalogPager :page="history" :label="tr('Pages history states')" />
    </Card>
</template>
