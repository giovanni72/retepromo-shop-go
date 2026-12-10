<script setup lang="ts">
import DataTable from '../../../components/DataTable.vue';
import { Head, Link } from '@inertiajs/vue3';

import Card from '../../../components/Card.vue';
import CatalogPager from '../../../components/catalog/CatalogPager.vue';
import StatusLabel from '../../../components/orders/StatusLabel.vue';
import { useAdminPermissions } from '../../../composables/adminPermissions';
import type { Page } from '../../../types/catalog';
import { statusRoles, type OrderStatus } from '../../../types/orders';

defineProps<{ statuses: Page<OrderStatus>; canWrite: boolean; notice?: string | null }>();
defineOptions({ layout: { title: 'Stati ordine' } });
const path = '/admin/settings/order-statuses';
const allowed = useAdminPermissions();
</script>

<template>
    <Head title="Stati ordine" />
    <nav aria-label="Collegamenti" class="flex flex-wrap gap-4 text-sm font-medium text-brand-800">
        <Link v-if="allowed('orders.read')" href="/admin/orders" class="hover:underline">Ordini</Link>
        <Link href="/admin/settings/payments" class="hover:underline">Pagamenti</Link>
    </nav>
    <p v-if="notice" role="status" class="rounded-lg border border-emerald-200 bg-emerald-50 p-3 text-emerald-900">
        {{ notice }}
    </p>
    <Card title="Stati ordine">
        <template #actions>
            <Link v-if="canWrite" :href="path + '/new'" class="text-sm font-semibold text-brand-800 hover:underline">
                Nuovo stato
            </Link>
        </template>
        <DataTable
            :rows="statuses.data"
            row-key="id"
            :columns="[
                { key: 'name_it', label: 'Stato', rowHeader: true },
                { key: 'role', label: 'Ruolo' },
                { key: 'sort_order', label: 'Posizione', align: 'right' },
            ]"
            caption="Stati ordine"
        >
            <template #cell-name_it="{ row: item }">
                <Link :href="path + '/' + item.id" class="inline-flex hover:underline">
                    <StatusLabel :name="item.name_it" :color="item.color" />
                </Link>
                <span v-if="item.name_en !== item.name_it" class="mt-1 block pl-2 text-zinc-600">
                    {{ item.name_en }}
                </span>
            </template>
            <template #cell-role="{ row: item }">{{ statusRoles[item.role] }}</template>
        </DataTable>
        <CatalogPager :page="statuses" label="Pagine stati ordine" />
    </Card>
</template>
