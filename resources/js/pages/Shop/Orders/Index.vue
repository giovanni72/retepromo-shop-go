<script setup lang="ts">
import ButtonLink from '../../../components/ButtonLink.vue';
import Card from '../../../components/Card.vue';
import CatalogPager from '../../../components/catalog/CatalogPager.vue';
import AccountPage from '../../../components/customer/AccountPage.vue';
import EmptyState from '../../../components/EmptyState.vue';
import OrderFilters, { type OrderCounts } from '../../../components/orders/OrderFilters.vue';
import OrderList, { type OrderSummary } from '../../../components/orders/OrderList.vue';
import { useStoreLanguage } from '../../../composables/storeLanguage';
import type { Page } from '../../../types/catalog';

defineProps<{ orders: Page<OrderSummary>; orderCounts: OrderCounts; filter: string; csrfToken: string }>();
const { path, text, locale } = useStoreLanguage();
</script>

<template>
    <AccountPage
        section="orders"
        :title="text('I miei ordini', 'My orders')"
        :description="
            text('Apri un ordine per vedere stato, articoli e pagamento.', 'Open an order to see its status and items.')
        "
        :csrf-token="csrfToken"
    >
        <OrderFilters :counts="orderCounts" :filter="filter" />
        <ButtonLink v-if="filter && !orders.data.length" :href="path('/account/orders')">{{
            text('Nessun risultato. Mostra tutti gli ordini', 'No matches. Show all orders')
        }}</ButtonLink>
        <EmptyState
            v-else-if="!orders.data.length"
            icon="cart"
            :title="text('Non hai ancora effettuato ordini.', 'You haven’t placed any orders yet.')"
            :description="text('Quando ordini, li ritrovi qui.', 'Once you order, you’ll find them here.')"
        >
            <ButtonLink :href="path('/products')">{{ text('Vai al catalogo', 'Browse the catalog') }}</ButtonLink>
        </EmptyState>
        <template v-else>
            <Card><OrderList :orders="orders.data" /></Card>
            <CatalogPager :locale="locale" :page="orders" :label="text('Pagine ordini', 'Order pages')" />
        </template>
    </AccountPage>
</template>
