<script setup lang="ts">
import { useRegionalFormat } from '../../composables/regionalFormat';
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';

import { useAdminPermissions } from '../../composables/adminPermissions';
import { useRegionalDate } from '../../composables/regionalDate';
import { Head, Link, usePage } from '@inertiajs/vue3';
import PageHeader from '../../components/PageHeader.vue';
import { computed } from 'vue';

import Card from '../../components/Card.vue';
import Icon from '../../components/Icon.vue';
import type { SetupProgress } from '../../composables/firstSteps';
import PurchaseStatus from '../../components/dashboard/PurchaseStatus.vue';
import type { CheckSummary } from '../../types/purchases';
import { setupSteps } from '../../composables/firstSteps';
import { useGuideLanguage } from '../../composables/guideLanguage';
import FirstSteps from '../../components/dashboard/FirstSteps.vue';
import MediaSpace from '../../components/dashboard/MediaSpace.vue';
import type { Space } from '../../components/dashboard/mediaSpace';
import SalesHistory, { type SalesHistory as SalesData } from '../../components/dashboard/SalesHistory.vue';
import type { IconName } from '../../components/icons';
import StatusLabel from '../../components/orders/StatusLabel.vue';
import { statusName } from '../../components/orders/statusOptions';
import { englishOrderStatus, orderStatus, type Order } from '../../types/orders';
const formats = useRegionalFormat();

const tr = useInterfaceLanguage(messagesIT);
const props = defineProps<{
    informationTemplates?: number;
    informationProgress?: { ready: number; total: number; required: boolean; review: boolean };
    setupProgress?: SetupProgress;
    purchaseCheck?: CheckSummary;
    mediaSpace?: Space | null;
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
        pickup_order: boolean;
    })[];
}>();
type Group = {
    title: string;
    icon: IconName;
    permission: string;
    href: string;
    value: number;
    label: string;
    meter?: { percent: number; label: string };
    links?: { label: string; value: number; href: string; attention?: boolean }[];
};
const page = usePage<{ admin?: { name: string } | null }>();
const greeting = computed(() =>
    page.props.admin?.name ? tr('Hello, :name', { name: page.props.admin.name }) : 'Dashboard',
);
const can = useAdminPermissions();
const groups = computed<Group[]>(() => {
    const overview = props.overview;
    if (!overview) return [];
    const published = overview.products ? (overview.published_products / overview.products) * 100 : 0;
    const groups: Group[] = [
        {
            title: tr('Orders'),
            permission: 'orders.read',
            icon: 'cart',
            href: '/admin/orders',
            value: overview.orders.total,
            label: tr('total orders'),
            links: [
                {
                    label: tr('Awaiting payment'),
                    value: overview.orders.payment,
                    href: '/admin/orders?work=payment',
                    attention: true,
                },
                {
                    label: tr('Awaiting fulfilment'),
                    value: overview.orders.shipment,
                    href: '/admin/orders?work=shipment',
                    attention: true,
                },
            ],
        },
        {
            title: tr('Customers'),
            permission: 'customers.read',
            icon: 'users',
            href: '/admin/catalog/customers',
            value: overview.customers,
            label: tr('registered customers'),
            links: [
                {
                    label: tr('New in the last 30 days'),
                    value: overview.recent_customers,
                    href: '/admin/catalog/customers',
                },
            ],
        },
        {
            title: tr('Catalogue'),
            permission: 'products.read',
            icon: 'box',
            href: '/admin/catalog/products?status=published',
            value: overview.published_products,
            label: tr('published products'),
            meter: { percent: published, label: tr('Products published in total') },
            links: [{ label: tr('Total products'), value: overview.products, href: '/admin/catalog/products' }],
        },
        {
            title: tr('Content [2]'),
            permission: 'pages.read',
            icon: 'document',
            href: '/admin/content/pages',
            value: overview.published_pages,
            label: tr('pages published'),
        },
    ];
    return groups.filter((group) => can(group.permission));
});
const initials = (name: string) =>
    name
        .split(/\s+/)
        .filter(Boolean)
        .slice(0, 2)
        .map((word) => [...word][0]!.toUpperCase())
        .join('');
const integer = new Intl.NumberFormat(formats.locale.value);
const storefront = [
    {
        label: tr('Public Website'),
        description: tr('See the store as your customers see it'),
        href: '/',
        icon: 'home' as const,
    },
    {
        label: tr('Promotions'),
        description: tr('Check the available offers on the site'),
        href: '/promotions',
        icon: 'tag' as const,
    },
];
const centralLinks = computed(() => [
    { ...storefront[0], href: page.props.centralSite, description: tr('Open the website of RetePromo') },
    ...(can('products.read')
        ? [
              {
                  ...storefront[1],
                  label: tr('Central catalogue'),
                  href: '/admin/open-catalog',
                  description: tr('View published products'),
              },
          ]
        : []),
]);
const regionalDate = useRegionalDate();
const guideText = useGuideLanguage();
const completed = computed(
    () =>
        !!(
            props.setupProgress &&
            page.props.firstSteps &&
            setupSteps(props.setupProgress, page.props.firstSteps, page.props.centralCatalogEnabled, guideText).every(
                (s) => s.done,
            )
        ),
);
</script>

<template>
    <Head title="Dashboard" />
    <PageHeader :title="greeting" :description="tr('Here is how your store is performing.')" />

    <FirstSteps v-if="setupProgress && page.props.firstSteps" :progress="setupProgress" />

    <div class="@container grid min-w-0 gap-5">
        <div
            v-if="groups.length"
            class="grid gap-px overflow-hidden rounded-xl border border-zinc-200 bg-zinc-200 shadow-xs"
            :class="{
                '@min-[20rem]:grid-cols-2': groups.length > 1,
                '@min-[42rem]:grid-cols-3': groups.length === 3,
                '@min-[56rem]:grid-cols-4': groups.length === 4,
            }"
        >
            <section
                v-for="group in groups"
                :key="group.title"
                class="relative flex min-w-0 flex-col gap-3 bg-white p-4 transition-colors hover:bg-zinc-50 sm:p-5"
                :class="groups.length === 3 && 'first:col-span-full @min-[42rem]:first:col-auto'"
            >
                <div class="flex items-center gap-2">
                    <Icon :name="group.icon" size="md" class="text-zinc-500" />
                    <h2 class="text-sm font-semibold text-zinc-800">{{ group.title }}</h2>
                    <Icon name="arrow-right" size="md" class="ms-auto text-zinc-400 rtl:rotate-180" />
                </div>
                <Link
                    :href="group.href"
                    class="grid gap-0.5 after:absolute after:inset-0 hover:text-mare-800 focus-visible:outline-none focus-visible:after:outline-2 focus-visible:after:-outline-offset-2 focus-visible:after:outline-mare-700"
                >
                    <strong class="text-3xl font-semibold tracking-tight text-zinc-950 tabular-nums sm:text-4xl">{{
                        integer.format(group.value)
                    }}</strong>
                    <span class="text-[13px] text-zinc-600">{{ group.label }}</span>
                </Link>
                <div v-if="group.links" class="mt-auto flex flex-wrap items-center gap-x-4 gap-y-1">
                    <Link
                        v-for="item in group.links"
                        :key="item.label"
                        :href="item.href"
                        class="relative inline-flex min-h-6 items-center gap-1.5 text-xs font-medium text-zinc-600 underline-offset-4 hover:text-mare-800 hover:underline"
                    >
                        <span
                            v-if="item.attention && item.value"
                            class="size-1.5 shrink-0 rounded-full bg-amber-600"
                        ></span>
                        {{ item.label }}
                        <strong class="font-semibold text-zinc-900 tabular-nums">{{
                            integer.format(item.value)
                        }}</strong>
                    </Link>
                    <div
                        v-if="group.meter"
                        role="meter"
                        :aria-label="group.meter.label"
                        aria-valuemin="0"
                        aria-valuemax="100"
                        :aria-valuenow="Math.round(group.meter.percent)"
                        class="h-1 w-16 overflow-hidden rounded-full bg-zinc-200"
                    >
                        <div
                            class="h-full rounded-full bg-zinc-500"
                            :style="{ width: group.meter.percent + '%' }"
                        ></div>
                    </div>
                </div>
            </section>
        </div>

        <div
            class="grid items-start gap-5"
            :class="(sales || recentOrders) && '@min-[65rem]:grid-cols-[minmax(0,1fr)_clamp(20rem,29%,25rem)]'"
        >
            <div v-if="sales || recentOrders" class="grid min-w-0 gap-5">
                <SalesHistory v-if="sales" :sales="sales" />
                <Card v-if="recentOrders" :title="tr('Latest orders')">
                    <template #actions>
                        <Link
                            href="/admin/orders"
                            class="text-sm font-semibold whitespace-nowrap text-mare-800 hover:underline"
                        >
                            {{ tr('All orders') }}
                        </Link>
                    </template>
                    <p v-if="!recentOrders.length" class="text-sm text-zinc-600">{{ tr('No order registered.') }}</p>
                    <ul v-else class="divide-y divide-zinc-100">
                        <li
                            v-for="order in recentOrders"
                            :key="order.id"
                            class="relative -mx-2 flex items-center gap-3 rounded-lg px-2 py-3 text-sm transition-colors hover:bg-zinc-50"
                        >
                            <span
                                aria-hidden="true"
                                class="grid size-10 shrink-0 place-items-center rounded-full bg-zinc-100 text-xs font-semibold text-zinc-600"
                            >
                                <template v-if="order.customer_name">{{ initials(order.customer_name) }}</template>
                                <Icon v-else name="cart" size="md" />
                            </span>
                            <div class="flex min-w-0 grow flex-wrap items-center justify-between gap-x-3 gap-y-2">
                                <div class="min-w-0">
                                    <Link
                                        :href="'/admin/orders/' + order.id"
                                        class="font-semibold wrap-anywhere text-zinc-950 after:absolute after:inset-0 after:rounded-lg hover:text-mare-800"
                                    >
                                        {{ order.customer_name || order.reference }}
                                    </Link>
                                    <p class="text-xs text-zinc-600">
                                        <template v-if="order.customer_name">{{ order.reference }} · </template
                                        >{{ regionalDate(order.created_at) }}
                                    </p>
                                </div>
                                <div class="flex flex-wrap items-center gap-3">
                                    <StatusLabel
                                        :name="
                                            order.display_status
                                                ? statusName(order.display_status, order.pickup_order)
                                                : tr(orderStatus[order.status], englishOrderStatus[order.status])
                                        "
                                        :color="order.display_status?.color"
                                    />
                                    <span class="font-semibold tabular-nums text-zinc-950 sm:min-w-20 sm:text-right">{{
                                        formats.money(order.gross_cents, order.currency)
                                    }}</span>
                                </div>
                            </div>
                        </li>
                    </ul>
                </Card>
            </div>

            <div
                class="grid min-w-0 gap-5"
                :class="
                    sales || recentOrders
                        ? '@max-[65rem]:contents'
                        : 'grid-cols-[repeat(auto-fit,minmax(min(100%,20rem),1fr))]'
                "
            >
                <div
                    v-if="purchaseCheck || informationTemplates || informationProgress"
                    class="surface-frame -order-1 divide-y divide-zinc-200"
                >
                    <PurchaseStatus v-if="purchaseCheck" :check="purchaseCheck" dashboard :completed="completed" />
                    <Link
                        v-if="informationTemplates"
                        href="/admin/content/templates"
                        class="group grid gap-2 p-5 text-sm"
                    >
                        <span class="flex items-center justify-between gap-3 font-semibold text-zinc-900">
                            {{ tr('Information templates') }}
                            <span class="tabular-nums">{{ informationTemplates }}</span>
                        </span>
                        <span
                            class="flex items-center gap-1.5 text-[13px] font-medium text-mare-800 group-hover:underline"
                        >
                            {{ tr('Manage templates') }} <Icon name="arrow-right" size="sm" class="rtl:rotate-180" />
                        </span>
                    </Link>
                    <Link
                        v-else-if="informationProgress"
                        href="/admin/content/pages"
                        class="group grid gap-2 p-5 text-sm"
                    >
                        <span class="flex items-center justify-between gap-3">
                            <strong class="font-semibold text-zinc-900">{{ tr('Essential information') }}</strong>
                            <span class="whitespace-nowrap text-zinc-600 tabular-nums"
                                >{{ informationProgress.ready }} / {{ informationProgress.total }}</span
                            >
                        </span>
                        <progress
                            :value="informationProgress.ready"
                            :max="informationProgress.total"
                            class="h-1 w-full overflow-hidden rounded-full appearance-none bg-zinc-100 [&::-moz-progress-bar]:bg-mare-700 [&::-webkit-progress-bar]:bg-zinc-100 [&::-webkit-progress-value]:bg-mare-700"
                            :aria-label="tr('Essential information')"
                        />
                        <span v-if="informationProgress.ready < informationProgress.total" class="text-amber-900">{{
                            tr('To complete')
                        }}</span>
                        <span v-if="informationProgress.review" class="text-amber-900">{{ tr('Review needed') }}</span>
                        <span
                            class="flex items-center gap-1.5 text-[13px] font-medium text-mare-800 group-hover:underline"
                        >
                            {{ tr('Store pages') }} <Icon name="arrow-right" size="sm" class="rtl:rotate-180" />
                        </span>
                    </Link>
                </div>
                <MediaSpace v-if="page.props.managedShop && can('overview.read', 'media.read')" :space="mediaSpace" />
                <Card :title="tr('Storefront')">
                    <component
                        :is="page.props.centralSite ? 'a' : Link"
                        :target="page.props.centralSite ? '_blank' : undefined"
                        :rel="page.props.centralSite ? 'noopener noreferrer' : undefined"
                        v-for="item in page.props.centralSite ? centralLinks : storefront"
                        :key="item.href"
                        :href="item.href"
                        class="-mx-2 flex items-center gap-3 rounded-lg px-2 py-2 text-sm transition-colors hover:bg-zinc-50"
                    >
                        <Icon :name="item.icon" class="text-zinc-500" />
                        <span class="grid min-w-0 grow gap-0.5">
                            <span class="font-semibold text-zinc-950">{{ item.label }}</span>
                            <span class="text-xs text-zinc-600">{{ item.description }}</span>
                        </span>
                        <Icon name="external" size="md" class="text-zinc-500" />
                    </component>
                </Card>
            </div>
        </div>
    </div>
</template>
