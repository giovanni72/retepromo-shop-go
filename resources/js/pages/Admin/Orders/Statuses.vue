<script setup lang="ts">
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import messagesIT from '../../../../translations/ui/adminOrders.json';

import DataTable from '../../../components/DataTable.vue';
import { Head, Link } from '@inertiajs/vue3';
import PageNotices from '../../../components/PageNotices.vue';
import ButtonLink from '../../../components/ButtonLink.vue';
import PageHeader from '../../../components/PageHeader.vue';

import CatalogPager from '../../../components/catalog/CatalogPager.vue';
import StatusLabel from '../../../components/orders/StatusLabel.vue';
import { useAdminPermissions } from '../../../composables/adminPermissions';
import type { Page } from '../../../types/catalog';
import { statusRoles, type OrderStatus } from '../../../types/orders';

const tr = useInterfaceLanguage(messagesIT);
defineProps<{ statuses: Page<OrderStatus>; canWrite: boolean; notice?: string | null }>();
const path = '/admin/settings/order-statuses';
const allowed = useAdminPermissions();
</script>

<template>
    <Head :title="tr('Order statuses')" />
    <PageHeader
        :title="tr('Order statuses')"
        :description="tr('States that accompany an order from confirmation to delivery.')"
    >
        <template #actions>
            <ButtonLink v-if="allowed('orders.read')" href="/admin/orders" variant="secondary">{{
                tr('Orders')
            }}</ButtonLink>
            <ButtonLink v-if="allowed('payment_methods.read')" href="/admin/settings/payments" variant="secondary">{{
                tr('Payments')
            }}</ButtonLink>
            <ButtonLink v-if="canWrite" :href="path + '/new'" icon="plus">{{ tr('New state') }}</ButtonLink>
        </template>
    </PageHeader>
    <PageNotices :notice="notice" />
    <div class="grid gap-4">
        <DataTable
            :rows="statuses.data"
            row-key="id"
            :columns="[
                { key: 'name_it', label: tr('Stato', 'Status'), rowHeader: true },
                { key: 'role', label: tr('Ruolo', 'Role') },
                { key: 'sort_order', label: tr('Posizione', 'Sort position'), align: 'right' },
            ]"
            :caption="tr('Stati ordine', 'Order statuses')"
        >
            <template #cell-name_it="{ row: item }">
                <Link :href="path + '/' + item.id" class="inline-flex hover:underline">
                    <StatusLabel :name="item.name_it" :color="item.color" />
                </Link>
                <span v-if="item.name_en !== item.name_it" class="mt-1 block pl-2.5 text-zinc-600">
                    {{ item.name_en }}
                </span>
            </template>
            <template #cell-role="{ row: item }"
                >{{ statusRoles[item.role] }}<span v-if="item.is_default"> {{ tr('· Predefinite') }}</span
                ><span v-if="item.disabled"> {{ tr('· Disabled') }}</span
                ><span v-if="item.hidden"> {{ tr('· Internal') }}</span
                ><span v-if="item.notify"> · Email</span></template
            >
        </DataTable>
        <CatalogPager :page="statuses" :label="tr('Pages states order')" />
    </div>
</template>
