<script setup lang="ts">
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import messagesIT from '../../../../translations/ui/shop.json';

import ButtonLink from '../../../components/ButtonLink.vue';
import Card from '../../../components/Card.vue';
import CatalogPager from '../../../components/catalog/CatalogPager.vue';
import AccountPage from '../../../components/customer/AccountPage.vue';
import EmptyState from '../../../components/EmptyState.vue';
import OrderFilters, { type OrderCounts } from '../../../components/orders/OrderFilters.vue';
import OrderList, { type OrderSummary } from '../../../components/orders/OrderList.vue';
import { useStoreLanguage } from '../../../composables/storeLanguage';
import type { Page } from '../../../types/catalog';

const tr = useInterfaceLanguage(messagesIT);
defineProps<{ orders: Page<OrderSummary>; orderCounts: OrderCounts; filter: string; csrfToken: string }>();
const { path, locale } = useStoreLanguage();
</script>

<template>
    <AccountPage
        section="orders"
        :title="tr('My orders')"
        :description="tr('Open an order to see its status and items.')"
        :csrf-token="csrfToken"
    >
        <OrderFilters :counts="orderCounts" :filter="filter" />
        <ButtonLink v-if="filter && !orders.data.length" :href="path('/account/orders')">{{
            tr('No matches. Show all orders')
        }}</ButtonLink>
        <EmptyState
            v-else-if="!orders.data.length"
            icon="cart"
            :title="tr('You haven’t placed any orders yet.')"
            :description="tr('Once you order, you’ll find them here.')"
        >
            <ButtonLink :href="path('/products')">{{ tr('Browse the catalog') }}</ButtonLink>
        </EmptyState>
        <template v-else>
            <Card><OrderList :orders="orders.data" /></Card>
            <CatalogPager :locale="locale" :page="orders" :label="tr('Order pages')" />
        </template>
    </AccountPage>
</template>
