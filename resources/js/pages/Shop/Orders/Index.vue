<script setup lang="ts">
import { useRegionalDate } from '../../../composables/regionalDate';
import { Head, Link } from '@inertiajs/vue3';

import Card from '../../../components/Card.vue';
import CatalogPager from '../../../components/catalog/CatalogPager.vue';
import StatusLabel from '../../../components/orders/StatusLabel.vue';
import { minorMoney, type Page } from '../../../types/catalog';
import { englishOrderStatus, orderStatus, type Order } from '../../../types/orders';
import { useStoreLanguage } from '../../../composables/storeLanguage';

const { path, text, locale } = useStoreLanguage();

defineProps<{
    orders: Page<
        Pick<Order, 'id' | 'reference' | 'currency' | 'gross_cents' | 'created_at' | 'status' | 'display_status'>
    >;
}>();
const regionalDate = useRegionalDate();
</script>
<template>
    <Head :title="text('I miei ordini', 'My orders')" />
    <h1 class="text-3xl font-semibold tracking-tight text-zinc-900">{{ text('I miei ordini', 'My orders') }}</h1>
    <Link :href="path('/account')" class="w-fit text-sm font-medium text-brand-800 hover:underline">{{
        text('← Il mio account', '← My account')
    }}</Link>
    <p v-if="!orders.data.length">
        {{ text('Non hai ancora effettuato ordini.', 'You haven’t placed any orders yet.') }}
    </p>
    <Card v-else>
        <ul class="divide-y divide-zinc-100">
            <li v-for="order in orders.data" :key="order.id" class="flex flex-wrap justify-between gap-3 py-3">
                <Link
                    :href="path('/account/orders/' + order.reference)"
                    class="font-semibold text-brand-800 hover:underline"
                    >{{ order.reference }}</Link
                >
                <span>{{ regionalDate(order.created_at) }}</span>
                <StatusLabel
                    :name="
                        text(
                            order.display_status?.name_it || orderStatus[order.status],
                            order.display_status?.name_en || englishOrderStatus[order.status],
                        )
                    "
                    :color="order.display_status?.color"
                />
                <span class="font-semibold">{{
                    minorMoney(order.gross_cents, order.currency, locale === 'en' ? 'en-GB' : 'it-IT')
                }}</span>
            </li>
        </ul>
        <CatalogPager :page="orders" :label="text('Pagine ordini', 'Order pages')" />
    </Card>
</template>
