<script setup lang="ts">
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
        <div class="overflow-x-auto">
            <table class="w-full min-w-[32rem] text-left text-sm">
                <thead class="border-b border-zinc-200 text-zinc-700">
                    <tr>
                        <th scope="col" class="py-2 pr-4">Stato</th>
                        <th scope="col" class="py-2 pr-4">Ruolo</th>
                        <th scope="col" class="py-2 pr-4 text-right">Posizione</th>
                    </tr>
                </thead>
                <tbody class="divide-y divide-zinc-100">
                    <tr v-for="item in statuses.data" :key="item.id">
                        <th scope="row" class="py-3 pr-4 font-normal">
                            <Link :href="path + '/' + item.id" class="inline-flex hover:underline">
                                <StatusLabel :name="item.name_it" :color="item.color" />
                            </Link>
                            <span v-if="item.name_en !== item.name_it" class="mt-1 block pl-2 text-zinc-600">
                                {{ item.name_en }}
                            </span>
                        </th>
                        <td class="py-3 pr-4 text-zinc-700">{{ statusRoles[item.role] }}</td>
                        <td class="py-3 pr-4 text-right text-zinc-700 tabular-nums">{{ item.sort_order }}</td>
                    </tr>
                </tbody>
            </table>
        </div>
        <CatalogPager :page="statuses" label="Pagine stati ordine" />
    </Card>
</template>
