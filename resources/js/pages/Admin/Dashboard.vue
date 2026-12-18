<script setup lang="ts">
import { useAdminPermissions } from '../../composables/adminPermissions';
import { useRegionalDate } from '../../composables/regionalDate';
import { Head, Link } from '@inertiajs/vue3';
import PageHeader from '../../components/PageHeader.vue';
import { computed } from 'vue';

import Card from '../../components/Card.vue';
import Icon from '../../components/Icon.vue';
import SalesHistory, { type SalesHistory as SalesData } from '../../components/dashboard/SalesHistory.vue';
import type { IconName } from '../../components/icons';
import StatusLabel from '../../components/orders/StatusLabel.vue';
import { minorMoney } from '../../types/catalog';
import { orderStatus, type Order } from '../../types/orders';

const props = defineProps<{
    overview?: {
        orders: { total: number; payment: number; shipment: number };
        customers: number;
        recent_customers: number;
        products: number;
        published_products: number;
        published_pages: number;
    };
    sales?: SalesData;
    recentOrders?: (Pick<
        Order,
        'id' | 'reference' | 'status' | 'display_status' | 'currency' | 'gross_cents' | 'created_at'
    > & {
        customer_name: string;
    })[];
}>();
type Metric = { label: string; value: number; href: string; attention?: boolean };
type Group = { title: string; icon: IconName; permission: string; metrics: Metric[] };
const can = useAdminPermissions();
const groups = computed<Group[]>(() => {
    const overview = props.overview;
    if (!overview) return [];
    const groups: Group[] = [
        {
            title: 'Ordini',
            permission: 'orders.read',
            icon: 'cart',
            metrics: [
                { label: 'Totale ordini', value: overview.orders.total, href: '/admin/orders' },
                {
                    label: 'Da incassare',
                    value: overview.orders.payment,
                    href: '/admin/orders?work=payment',
                    attention: true,
                },
                {
                    label: 'Da evadere',
                    value: overview.orders.shipment,
                    href: '/admin/orders?work=shipment',
                    attention: true,
                },
            ],
        },
        {
            title: 'Clienti',
            permission: 'customers.read',
            icon: 'users',
            metrics: [
                { label: 'Clienti registrati', value: overview.customers, href: '/admin/catalog/customers' },
                { label: 'Nuovi in 30 giorni', value: overview.recent_customers, href: '/admin/catalog/customers' },
            ],
        },
        {
            title: 'Catalogo',
            permission: 'products.read',
            icon: 'box',
            metrics: [
                { label: 'Prodotti totali', value: overview.products, href: '/admin/catalog/products' },
                {
                    label: 'Prodotti pubblicati',
                    value: overview.published_products,
                    href: '/admin/catalog/products?status=published',
                },
            ],
        },
        {
            title: 'Contenuti',
            permission: 'pages.read',
            icon: 'folder',
            metrics: [{ label: 'Pagine pubblicate', value: overview.published_pages, href: '/admin/content/pages' }],
        },
    ];
    return groups.filter((group) => can(group.permission));
});
const integer = new Intl.NumberFormat('it-IT');
const storefront = [
    { label: 'Sito pubblico', href: '/', icon: 'home' as const },
    { label: 'Promozioni', href: '/promotions', icon: 'tag' as const },
];
const regionalDate = useRegionalDate();
</script>

<template>
    <Head title="Dashboard" />
    <PageHeader title="Dashboard" description="Andamento di vendite, ordini e catalogo del negozio." />

    <div v-if="groups.length" class="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
        <section
            v-for="group in groups"
            :key="group.title"
            class="rounded-xl border border-zinc-200 bg-white px-4 py-3 shadow-xs"
        >
            <h2 class="flex items-center gap-2 pb-2 text-sm font-semibold text-zinc-900">
                <Icon :name="group.icon" size="sm" class="text-mare-800" /> {{ group.title }}
            </h2>
            <dl class="divide-y divide-zinc-100">
                <div
                    v-for="metric in group.metrics"
                    :key="metric.label"
                    class="flex items-baseline justify-between gap-2 py-2 text-sm"
                >
                    <dt>
                        <Link :href="metric.href" class="text-zinc-700 hover:text-mare-800 hover:underline">{{
                            metric.label
                        }}</Link>
                    </dt>
                    <dd
                        class="font-semibold tabular-nums"
                        :class="metric.attention && metric.value ? 'text-amber-800' : 'text-zinc-950'"
                    >
                        {{ integer.format(metric.value) }}
                    </dd>
                </div>
            </dl>
        </section>
    </div>

    <SalesHistory v-if="sales" :sales="sales" />

    <div class="grid gap-5 lg:grid-cols-[minmax(0,2fr)_minmax(0,1fr)]">
        <Card v-if="recentOrders" title="Ultimi ordini" icon="cart">
            <template #actions>
                <Link
                    href="/admin/orders"
                    class="text-sm font-semibold whitespace-nowrap text-mare-800 hover:underline"
                >
                    Tutti gli ordini
                </Link>
            </template>
            <p v-if="!recentOrders.length" class="text-sm text-zinc-600">Nessun ordine registrato.</p>
            <ul v-else class="divide-y divide-zinc-100">
                <li
                    v-for="order in recentOrders"
                    :key="order.id"
                    class="flex flex-wrap items-center justify-between gap-3 py-3 text-sm"
                >
                    <div class="min-w-0">
                        <Link :href="'/admin/orders/' + order.id" class="font-semibold text-mare-800 hover:underline">
                            {{ order.reference }}<span v-if="order.customer_name"> · {{ order.customer_name }}</span>
                        </Link>
                        <p class="text-xs text-zinc-600">{{ regionalDate(order.created_at) }}</p>
                    </div>
                    <div class="flex flex-wrap items-center gap-2">
                        <StatusLabel
                            :name="order.display_status?.name_it ?? orderStatus[order.status]"
                            :color="order.display_status?.color"
                        />
                        <span class="font-semibold tabular-nums text-zinc-950">{{
                            minorMoney(order.gross_cents, order.currency)
                        }}</span>
                    </div>
                </li>
            </ul>
        </Card>

        <Card title="Vetrina" icon="home">
            <div class="divide-y divide-zinc-100">
                <Link
                    v-for="item in storefront"
                    :key="item.href"
                    :href="item.href"
                    class="flex min-h-11 items-center gap-3 px-1 text-sm font-medium text-zinc-700 hover:text-mare-800"
                >
                    <Icon :name="item.icon" />
                    <span class="grow">{{ item.label }}</span>
                    <Icon name="external" size="md" />
                </Link>
            </div>
        </Card>
    </div>
</template>
