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
    surface: string;
    chip: string;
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
            surface: 'border-mare-600/20 from-mare-500/20 to-mare-500/5',
            chip: 'bg-mare-600',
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
            surface: 'border-cielo-700/20 from-cielo-200 to-cielo-200/25',
            chip: 'bg-cielo-700',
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
            surface: 'border-sabbia-700/25 from-sabbia-200 to-sabbia-200/25',
            chip: 'bg-sabbia-700',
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
            surface: 'border-corallo-600/20 from-corallo-200/80 to-corallo-200/20',
            chip: 'bg-corallo-600',
        },
    ];
    return groups.filter((group) => can(group.permission));
});
const avatarTones = [
    'bg-mare-500/15 text-mare-800',
    'bg-cielo-200 text-cielo-900',
    'bg-sabbia-200 text-sabbia-900',
    'bg-corallo-200 text-corallo-900',
];
const initials = (name: string) =>
    name
        .split(/\s+/)
        .filter(Boolean)
        .slice(0, 2)
        .map((word) => [...word][0]!.toUpperCase())
        .join('');
const avatarTone = (name: string) =>
    avatarTones[[...name].reduce((sum, letter) => sum + letter.codePointAt(0)!, 0) % avatarTones.length];
const integer = new Intl.NumberFormat(formats.locale.value);
const storefront = [
    {
        label: tr('Public Website'),
        description: tr('See the store as your customers see it'),
        href: '/',
        icon: 'home' as const,
        surface: 'border-mare-600/20 bg-mare-500/10 hover:bg-mare-500/15',
        chip: 'bg-mare-600',
    },
    {
        label: tr('Promotions'),
        description: tr('Check the available offers on the site'),
        href: '/promotions',
        icon: 'tag' as const,
        surface: 'border-corallo-600/20 bg-corallo-200/40 hover:bg-corallo-200/60',
        chip: 'bg-corallo-600',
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

    <PurchaseStatus v-if="purchaseCheck" :check="purchaseCheck" dashboard :completed="completed" />
    <Link
        v-if="informationTemplates"
        href="/admin/content/templates"
        class="surface-frame flex flex-wrap items-center gap-4 px-5 py-3 text-sm hover:border-mare-600"
    >
        <Icon name="document" class="text-mare-800" />
        <strong>{{ tr('Information templates') }}</strong>
        <span class="tabular-nums">{{ informationTemplates }}</span>
        <span class="ms-auto font-medium text-mare-800">{{ tr('Manage templates') }} →</span>
    </Link>
    <Link
        v-else-if="informationProgress"
        href="/admin/content/pages"
        class="surface-frame flex flex-wrap items-center gap-4 px-5 py-3 text-sm hover:border-mare-600"
    >
        <Icon name="document" class="text-mare-800" />
        <strong>{{ tr('Essential information') }}</strong>
        <progress
            :value="informationProgress.ready"
            :max="informationProgress.total"
            class="h-2 w-32 accent-mare-700"
            :aria-label="tr('Essential information')"
        />
        <span class="tabular-nums">{{ informationProgress.ready }} / {{ informationProgress.total }}</span>
        <span v-if="informationProgress.ready < informationProgress.total" class="text-amber-900">{{
            tr('To complete')
        }}</span>
        <span v-if="informationProgress.review" class="text-amber-900">{{ tr('Review needed') }}</span>
        <span class="ms-auto font-medium text-mare-800">{{ tr('Store pages') }} →</span>
    </Link>
    <FirstSteps v-if="setupProgress && page.props.firstSteps" :progress="setupProgress" />
    <div v-if="groups.length" class="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
        <section
            v-for="group in groups"
            :key="group.title"
            class="flex flex-col gap-4 rounded-xl border bg-white bg-linear-to-br p-5 shadow-xs"
            :class="group.surface"
        >
            <div class="flex items-center gap-3">
                <span
                    class="grid size-10 shrink-0 place-items-center rounded-xl text-white shadow-sm"
                    :class="group.chip"
                >
                    <Icon :name="group.icon" />
                </span>
                <h2 class="text-sm font-semibold text-zinc-900">{{ group.title }}</h2>
            </div>
            <Link :href="group.href" class="group w-fit">
                <span class="block text-3xl font-semibold tracking-tight text-zinc-950">{{
                    integer.format(group.value)
                }}</span>
                <span class="text-sm text-zinc-700 group-hover:underline">{{ group.label }}</span>
            </Link>
            <div v-if="group.links" class="mt-auto grid gap-2">
                <div
                    v-if="group.meter"
                    role="meter"
                    :aria-label="group.meter.label"
                    aria-valuemin="0"
                    aria-valuemax="100"
                    :aria-valuenow="Math.round(group.meter.percent)"
                    class="h-2 overflow-hidden rounded-full bg-white ring-1 ring-sabbia-700/20"
                >
                    <div
                        class="h-full rounded-full"
                        :class="group.chip"
                        :style="{ width: `${group.meter.percent}%` }"
                    ></div>
                </div>
                <div class="flex flex-wrap gap-2">
                    <Link
                        v-for="item in group.links"
                        :key="item.label"
                        :href="item.href"
                        class="inline-flex items-center gap-1.5 rounded-full px-2.5 py-1 text-xs font-medium ring-1 transition-colors"
                        :class="
                            item.attention && item.value
                                ? 'bg-amber-100 text-amber-900 ring-amber-300 hover:bg-amber-200'
                                : 'bg-white/80 text-zinc-700 ring-zinc-900/10 hover:bg-white'
                        "
                    >
                        {{ item.label }}
                        <strong class="font-semibold tabular-nums">{{ integer.format(item.value) }}</strong>
                    </Link>
                </div>
            </div>
        </section>
    </div>

    <MediaSpace v-if="page.props.managedShop && can('overview.read', 'media.read')" :space="mediaSpace" />
    <SalesHistory v-if="sales" :sales="sales" />

    <div class="grid gap-5 lg:grid-cols-[minmax(0,2fr)_minmax(0,1fr)]">
        <Card v-if="recentOrders" :title="tr('Latest orders')" icon="cart">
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
                    class="relative -mx-2 flex items-center gap-3 rounded-lg px-2 py-3 text-sm transition-colors hover:bg-mare-500/5"
                >
                    <span
                        aria-hidden="true"
                        class="grid size-10 shrink-0 place-items-center rounded-full text-xs font-semibold"
                        :class="avatarTone(order.customer_name)"
                    >
                        <template v-if="order.customer_name">{{ initials(order.customer_name) }}</template>
                        <Icon v-else name="cart" size="md" />
                    </span>
                    <div class="flex min-w-0 grow flex-wrap items-center justify-between gap-x-3 gap-y-2">
                        <div class="min-w-0">
                            <Link
                                :href="'/admin/orders/' + order.id"
                                class="font-semibold text-zinc-950 after:absolute after:inset-0 after:rounded-lg hover:text-mare-800"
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

        <Card :title="tr('Storefront')" icon="home">
            <component
                :is="page.props.centralSite ? 'a' : Link"
                :target="page.props.centralSite ? '_blank' : undefined"
                :rel="page.props.centralSite ? 'noopener noreferrer' : undefined"
                v-for="item in page.props.centralSite ? centralLinks : storefront"
                :key="item.href"
                :href="item.href"
                class="flex items-center gap-3 rounded-xl border p-4 text-sm transition-colors"
                :class="item.surface"
            >
                <span class="grid size-10 shrink-0 place-items-center rounded-xl text-white" :class="item.chip">
                    <Icon :name="item.icon" />
                </span>
                <span class="grid min-w-0 grow gap-0.5">
                    <span class="font-semibold text-zinc-950">{{ item.label }}</span>
                    <span class="text-xs text-zinc-700">{{ item.description }}</span>
                </span>
                <Icon name="external" size="md" class="text-zinc-600" />
            </component>
        </Card>
    </div>
</template>
