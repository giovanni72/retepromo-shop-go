<script lang="ts">
import { ref } from 'vue';

const hiddenKey = 'admin-sidebar-hidden';
// Shared by every page's layout instance, so navigating does not replay the hide transition.
const sidebarHidden = ref(false);
</script>

<script setup lang="ts">
import { adminDirection } from '../composables/adminLanguage';
import { useInterfaceLanguage } from '../composables/interfaceLanguage';
import messagesIT from '../../translations/ui/adminPanel.json';

import { Link, usePage } from '@inertiajs/vue3';
import { provide, defineAsyncComponent, computed, nextTick, onMounted, useTemplateRef, watch, watchEffect } from 'vue';

import AppLogo from '../components/AppLogo.vue';
import AuthForm from '../components/AuthForm.vue';
import AdminNavItems from '../components/admin/AdminNavItems.vue';
import Toaster from '../components/Toaster.vue';
import Icon from '../components/Icon.vue';
import NavLink from '../components/NavLink.vue';
import { useAdminLanguage } from '../composables/adminLanguage';
import { useAdminPermissions } from '../composables/adminPermissions';
import { koalaImportRoutes } from '../types/catalog-import';
import { activeNavItem, type NavGroup, type NavItem } from '../types/navigation';

const FirstStepGuide = defineAsyncComponent(() => import('../components/admin/FirstStepGuide.vue'));
const ShopWelcome = defineAsyncComponent(() => import('../components/admin/ShopWelcome.vue'));

const tr = useInterfaceLanguage(messagesIT);
type AdminNavLink = NavItem & { localOnly?: boolean; permission?: string[]; owner?: boolean };
type AdminNavGroup = Omit<NavGroup, 'children'> & { needsKoala?: boolean; children: AdminNavLink[] };

const props = defineProps<{ title?: string }>();

const can = useAdminPermissions();
const AdminRemo = defineAsyncComponent(() => import('../components/admin/AdminRemo.vue'));
const remoAvailable = ref(false);
provide('remoAvailable', remoAvailable);
const remoSelection = ref<number[]>([]);
provide('remoSelection', remoSelection);

const page = usePage();
const { locale } = useAdminLanguage();

const rtl = adminDirection();
watchEffect(() => {
    if (typeof document !== 'undefined') {
        document.documentElement.lang = locale.value;
        document.documentElement.dir = rtl.value ? 'rtl' : 'ltr';
    }
});
const items = computed<(AdminNavLink | AdminNavGroup)[]>(() => [
    ...(page.props.shopNetwork
        ? [
              {
                  label: tr('Subscription plans'),
                  href: '/admin/plans',
                  icon: 'tag' as const,
                  owner: true,
              },
              { label: tr('AI lab'), href: '/admin/ai-lab', icon: 'box' as const, owner: true },
              { label: tr('Stores'), href: '/admin/shops', icon: 'box' as const, owner: true },
          ]
        : []),
    { label: 'Dashboard', href: '/admin', icon: 'dashboard', exact: true },
    {
        label: tr('Catalogue'),
        icon: 'tag',
        children: [
            {
                label: tr('Products'),
                href: '/admin/catalog/products',
                permission: ['products.read'],
                excludes: ['/admin/catalog/products/import'],
            },
            {
                label: tr('Import products'),
                href: '/admin/catalog/products/import',
                permission: ['products.import'],
                excludes: [koalaImportRoutes.products],
            },
            ...(page.props.centralCatalogEnabled
                ? [
                      {
                          label: tr('Central catalogue'),
                          href: '/admin/catalog/central',
                          permission: ['products.import'],
                      },
                  ]
                : []),
            {
                label: tr('Brands'),
                href: '/admin/catalog/brands',
                permission: ['brands.read'],
            },
            {
                label: tr('Categories'),
                href: '/admin/catalog/categories',
                permission: ['categories.read'],
            },
            {
                label: tr('Options'),
                href: '/admin/catalog/options',
                permission: ['products.read'],
            },
            {
                label: tr('Attributes'),
                href: '/admin/catalog/attributes',
                permission: ['products.read'],
            },
            {
                label: tr('Colours'),
                href: '/admin/catalog/colors',
                permission: ['products.read'],
            },
        ],
    },
    {
        label: tr('Customizations'),
        icon: 'pencil',
        children:
            page.props.configuratorViews && page.props.configuratorState === 'ready'
                ? [
                      {
                          label: tr('Techniques'),
                          href: '/admin/catalog/customizations/types',
                          permission: ['products.read'],
                      },
                      {
                          label: tr('Positions'),
                          href: '/admin/catalog/customizations/positions',
                          permission: ['products.read'],
                      },
                      {
                          label: tr('Print codes'),
                          href: '/admin/catalog/customizations/codes',
                          permission: ['products.read'],
                      },
                      {
                          label: tr('Quantity tiers'),
                          href: '/admin/catalog/customizations/tiers',
                          permission: ['products.read'],
                      },
                      {
                          label: tr('Print price lists'),
                          href: '/admin/catalog/customizations/lists',
                          permission: ['products.read'],
                      },
                      {
                          label: tr('Matrix'),
                          href: '/admin/catalog/customizations/matrix',
                          permission: ['products.read'],
                      },
                  ]
                : [],
    },
    ...(page.props.suppliersEnabled &&
    !page.props.managedShop &&
    can('integrations.write') &&
    can('products.import') &&
    can('products.write') &&
    can('media.write')
        ? [
              {
                  label: tr('Fornitori', 'Suppliers'),
                  icon: 'box' as const,
                  children: [{ label: tr('Gestione fornitori', 'Manage suppliers'), href: '/admin/suppliers' }],
              },
          ]
        : []),
    {
        needsKoala: true,
        label: tr('Koala import'),
        icon: 'box',
        children: [
            {
                label: tr('Settings'),
                href: koalaImportRoutes.settings,
                permission: ['integrations.read'],
            },
            {
                label: tr('Imports'),
                href: koalaImportRoutes.index,
                permission: ['products.import', 'categories.write', 'brands.write'],
                matches: [koalaImportRoutes.products, koalaImportRoutes.taxonomy],
            },
        ],
    },
    {
        label: tr('Sales'),
        icon: 'cart',
        children: [
            {
                label: tr('Orders'),
                href: '/admin/orders',
                permission: ['orders.read'],
                excludes: ['/admin/orders/drafts'],
            },
            { label: tr('Order drafts'), href: '/admin/orders/drafts', permission: ['orders.write'] },
            {
                label: tr('Order statuses'),
                href: '/admin/settings/order-statuses',
                permission: ['statuses.read'],
            },
            { label: tr('Coupons'), href: '/admin/settings/coupons', permission: ['promotions.read'] },
            {
                label: tr('Shipping'),
                href: '/admin/settings/shipping',
                permission: ['shipping.read'],
            },
            {
                label: tr('Payments'),
                href: '/admin/settings/payments',
                permission: ['payment_methods.read'],
            },
        ],
    },
    {
        label: tr('Customers'),
        icon: 'users',
        children: [
            { label: tr('Customers'), href: '/admin/catalog/customers', permission: ['customers.read'] },
            {
                label: tr('Customer fields'),
                href: '/admin/settings/customer-fields',
                permission: ['registration.read'],
            },
            {
                label: tr('Customer groups'),
                href: '/admin/catalog/customer-groups',
                permission: ['groups.read'],
            },
        ],
    },
    {
        label: 'Marketing',
        icon: 'tag',
        children: [{ label: 'SEO', href: '/admin/marketing/seo', permission: ['settings.read'] }],
    },
    {
        label: tr('Settings'),
        icon: 'settings',
        children: [
            {
                label: tr('Lingue e traduzioni', 'Languages and translations'),
                href: '/admin/settings/translations',
                permission: ['settings.read'],
            },
            { label: tr('Store settings'), href: '/admin/settings', permission: ['settings.read'], exact: true },
            { label: tr('Taxes'), href: '/admin/settings/taxes', permission: ['taxes.read'] },
            { label: tr('Email', 'Email'), href: '/admin/settings/email', permission: ['email.read'] },
        ],
    },
    {
        label: tr('Users'),
        icon: 'users',
        children: [
            {
                label: tr('Administrators'),
                href: '/admin/settings/administrators',
                permission: ['users.read'],
            },
            { label: tr('Roles'), href: '/admin/settings/roles', permission: ['roles.read'] },
        ],
    },
    {
        localOnly: true,
        label: tr('Modules'),
        href: '/admin/modules',
        icon: 'box',
        permission: ['operations.read'],
    },
    {
        label: 'Utility',
        icon: 'folder',
        children: [
            { label: tr('Media library'), href: '/admin/media', permission: ['media.read'] },
            {
                label: tr('Popups and messages'),
                href: '/admin/content/popups',
                permission: ['pages.read'],
            },
            { label: tr('Home banners'), href: '/admin/content/banners', permission: ['pages.read'] },
            { label: tr('Store pages'), href: '/admin/content/pages', permission: ['pages.read'] },
            { label: tr('Diagnostics'), href: '/admin/diagnostics', permission: ['operations.read'] },
            ...(page.props.errorJournalEnabled
                ? [{ label: tr('Error log'), href: '/admin/error-logs', owner: true }]
                : []),
            { localOnly: true, label: tr('Updates'), href: '/admin/updates', owner: true },
            { label: tr('Components'), href: '/admin/components', permission: ['operations.read'] },
            {
                label: tr('Operation log'),
                href: '/admin/operations',
                permission: ['operations.read'],
            },
        ],
    },
]);
function showLink(item: AdminNavLink) {
    return (
        (!item.localOnly || !page.props.managedShop) &&
        (!item.owner || page.props.admin?.owner) &&
        (!item.permission || can(...item.permission))
    );
}

const navigation = computed(() =>
    items.value.flatMap<NavItem | NavGroup>((item) => {
        if (!('children' in item)) return showLink(item) ? [item] : [];
        if (item.needsKoala && !page.props.koalaEnabled) return [];
        const children = item.children.filter(showLink);
        return children.length ? [{ ...item, children }] : [];
    }),
);
const trail = computed(() => {
    const links = navigation.value.flatMap((entry) =>
        'children' in entry ? entry.children.map((item) => ({ section: entry.label, item })) : [{ item: entry }],
    );
    const item = activeNavItem(
        links.map((link) => link.item),
        page.url,
    );
    const match = links.find((link) => link.item === item);
    if (!match) return { section: undefined, item: undefined };
    return {
        section: 'section' in match && match.section !== match.item.label ? match.section : undefined,
        item: match.item.label === props.title ? undefined : match.item,
    };
});
const sidebarOpen = ref(false);
const enhanced = ref(false);
onMounted(() => {
    enhanced.value = true;
    try {
        sidebarHidden.value = localStorage.getItem(hiddenKey) === '1';
    } catch {
        // The menu also works without browser storage.
    }
});

const openButton = useTemplateRef<HTMLButtonElement>('openButton');
const hideButton = useTemplateRef<HTMLButtonElement>('hideButton');

async function setHidden(hidden: boolean) {
    sidebarHidden.value = hidden;
    try {
        localStorage.setItem(hiddenKey, hidden ? '1' : '0');
    } catch {
        // The choice then lasts until the page is reloaded.
    }
    await nextTick();
    (hidden ? openButton : hideButton).value?.focus();
}

function openMenu() {
    if (matchMedia('(min-width: 64rem)').matches) void setHidden(false);
    else sidebarOpen.value = true;
}

watch(
    () => page.url,
    () => (sidebarOpen.value = false),
);
</script>

<template>
    <div class="min-h-screen bg-zinc-100 font-sans text-zinc-700">
        <div
            v-show="sidebarOpen"
            class="fixed inset-0 z-40 bg-zinc-900/50 lg:hidden"
            aria-hidden="true"
            @click="sidebarOpen = false"
        ></div>

        <aside
            :class="[
                'admin-sidebar-surface fixed inset-y-0 left-0 z-50 flex w-60 flex-col transition-[translate,visibility] motion-reduce:transition-none',
                sidebarHidden ? 'lg:invisible lg:-translate-x-full' : 'lg:translate-x-0',
                sidebarOpen ? 'translate-x-0' : '-translate-x-full',
                !enhanced && 'max-lg:hidden',
            ]"
        >
            <div class="flex h-16 shrink-0 items-center justify-center gap-2.5 border-b border-zinc-200 bg-white px-5">
                <AppLogo href="/admin" admin class="w-44" />
                <button
                    type="button"
                    class="grid size-8 shrink-0 place-items-center rounded text-zinc-600 hover:bg-zinc-100 hover:text-zinc-900 lg:hidden"
                    :aria-label="tr('Close menu')"
                    @click="sidebarOpen = false"
                >
                    <Icon name="close" />
                </button>
            </div>

            <nav
                class="flex grow flex-col gap-[3px] overflow-y-auto px-3 pt-7 pb-4"
                :aria-label="tr('Admin navigation')"
            >
                <div class="px-2.5 pb-4">
                    <p class="text-[15px] font-semibold">{{ tr('Control panel') }}</p>
                    <p class="mt-0.5 text-xs text-zinc-400">
                        {{
                            page.props.shopNetwork && page.props.admin?.owner
                                ? tr('Manage your store network')
                                : tr('Manage your store')
                        }}
                    </p>
                </div>
                <AdminNavItems :items="navigation" />
                <div class="mt-auto flex flex-col gap-[3px] border-t border-white/15 pt-4">
                    <a
                        v-if="page.props.centralSite"
                        :href="page.props.centralSite"
                        target="_blank"
                        rel="noopener noreferrer"
                        class="admin-menu-row"
                    >
                        <Icon name="external" size="md" /> {{ tr('View site') }}
                    </a>
                    <NavLink v-else :item="{ label: tr('View store'), href: '/', icon: 'external' }" variant="side" />
                    <AuthForm
                        v-if="page.props.adminCsrfToken"
                        action="/admin/logout"
                        :csrf-token="page.props.adminCsrfToken"
                        v-slot="{ processing }"
                    >
                        <button type="submit" :disabled="processing" class="admin-menu-row w-full">
                            <Icon name="logout" size="md" />
                            {{ tr('Sign out') }}
                        </button>
                    </AuthForm>
                    <div v-if="enhanced" class="max-lg:hidden">
                        <button ref="hideButton" type="button" class="admin-menu-row w-full" @click="setHidden(true)">
                            <Icon name="columns" size="md" />
                            {{ tr('Hide menu') }}
                        </button>
                    </div>
                </div>
            </nav>
        </aside>

        <div
            class="flex min-h-screen flex-col transition-[padding] motion-reduce:transition-none"
            :class="!sidebarHidden && 'lg:pl-60'"
        >
            <header
                class="sticky top-0 z-30 flex h-16 items-center gap-2 border-b border-zinc-200 bg-white/80 admin-gutter backdrop-blur sm:gap-4"
            >
                <button
                    v-if="enhanced"
                    ref="openButton"
                    type="button"
                    class="grid size-9 place-items-center rounded-lg text-zinc-600 hover:bg-zinc-100"
                    :class="!sidebarHidden && 'lg:hidden'"
                    :aria-label="tr('Open menu')"
                    @click="openMenu"
                >
                    <Icon name="menu" />
                </button>
                <details v-else class="lg:hidden">
                    <summary
                        :aria-label="tr('Admin menu')"
                        class="grid size-9 cursor-pointer list-none place-items-center rounded-lg text-zinc-600 hover:bg-zinc-100 [&::-webkit-details-marker]:hidden"
                    >
                        <Icon name="menu" />
                    </summary>
                    <nav
                        :aria-label="tr('Admin navigation')"
                        class="admin-sidebar-surface absolute inset-x-0 top-full grid max-h-[calc(100dvh-4rem)] gap-[3px] overflow-y-auto p-3 shadow-lg"
                    >
                        <AdminNavItems :items="navigation" />
                        <a
                            v-if="page.props.centralSite"
                            :href="page.props.centralSite"
                            target="_blank"
                            rel="noopener noreferrer"
                            class="admin-menu-row"
                        >
                            <Icon name="external" size="md" /> {{ tr('View site') }}
                        </a>
                        <NavLink
                            v-else
                            :item="{ label: tr('View store'), href: '/', icon: 'external' }"
                            variant="side"
                        />
                        <AuthForm
                            v-if="page.props.adminCsrfToken"
                            action="/admin/logout"
                            :csrf-token="page.props.adminCsrfToken"
                        >
                            <button type="submit" class="admin-menu-row w-full">
                                <Icon name="logout" size="md" />
                                {{ tr('Sign out') }}
                            </button>
                        </AuthForm>
                    </nav>
                </details>
                <div class="flex min-w-0 grow items-center gap-2 text-sm">
                    <nav
                        v-if="trail.section || trail.item"
                        :aria-label="tr('Breadcrumb')"
                        class="min-w-0"
                        :class="{ 'max-sm:hidden': title }"
                    >
                        <ol class="flex min-w-0 items-center gap-2">
                            <li v-if="trail.section" class="shrink-0 text-zinc-500 max-sm:hidden">
                                {{ trail.section }}
                            </li>
                            <li
                                v-if="trail.section && trail.item"
                                aria-hidden="true"
                                class="text-zinc-300 max-sm:hidden"
                            >
                                /
                            </li>
                            <li v-if="trail.item" class="min-w-0 truncate">
                                <Link
                                    :href="trail.item.href"
                                    :aria-current="title ? undefined : 'page'"
                                    class="font-medium text-zinc-700 hover:text-mare-800 aria-[current=page]:font-semibold aria-[current=page]:text-zinc-900"
                                >
                                    {{ trail.item.label }}
                                </Link>
                            </li>
                        </ol>
                    </nav>
                    <span
                        v-if="title && (trail.section || trail.item)"
                        aria-hidden="true"
                        class="text-zinc-300 max-sm:hidden"
                    >
                        /
                    </span>
                    <!-- Pages not yet on PageHeader still get their heading from the layout title. -->
                    <h1 v-if="title" :lang="locale" class="truncate font-semibold text-zinc-900">
                        {{ title }}
                    </h1>
                </div>
                <AdminRemo
                    v-if="can('products.read') && !page.props.supportShop"
                    :selection="remoSelection"
                    @available="remoAvailable = $event"
                />
                <a
                    v-if="page.props.centralSite && can('products.read')"
                    href="/admin/open-catalog"
                    target="_blank"
                    rel="noopener noreferrer"
                    :aria-label="tr('View catalogue')"
                    class="shrink-0 rounded-lg px-2 py-1 text-sm font-medium text-zinc-700 hover:bg-zinc-100"
                >
                    <Icon name="external" class="sm:hidden" />
                    <span class="max-sm:hidden">{{ tr('View catalogue') }}</span>
                </a>
                <Link
                    v-if="page.props.admin"
                    href="/admin/account"
                    :aria-label="tr('My account')"
                    :aria-current="page.component === 'Admin/Account' ? 'page' : undefined"
                    class="flex min-w-0 max-w-[55%] items-center gap-2 rounded-lg px-2 py-1 text-sm font-medium text-zinc-700 hover:bg-zinc-100 aria-[current=page]:bg-zinc-100"
                >
                    <img
                        v-if="page.props.admin.avatar"
                        :src="page.props.admin.avatar"
                        alt=""
                        width="32"
                        height="32"
                        class="size-8 shrink-0 rounded-full object-cover"
                    />
                    <span v-else class="grid size-8 shrink-0 place-items-center rounded-full bg-zinc-100 text-zinc-600">
                        <Icon name="users" size="md" />
                    </span>
                    <span class="truncate max-sm:hidden">{{ page.props.admin.name }}</span>
                </Link>
            </header>
            <div
                v-if="page.props.supportShop"
                class="sticky top-16 z-20 flex flex-wrap items-center justify-between gap-2 border-b border-amber-300 bg-amber-100 admin-gutter py-2 text-sm text-amber-950"
            >
                <span
                    ><strong>{{ tr('Support mode') }} · {{ page.props.supportShop }}</strong> — {{ tr('Acting as') }}
                    {{ page.props.admin?.name }}</span
                >
                <AuthForm action="/admin/logout" :csrf-token="page.props.adminCsrfToken ?? ''" v-slot="{ processing }">
                    <button type="submit" class="font-semibold underline underline-offset-2" :disabled="processing">
                        {{ tr('End support') }}
                    </button>
                </AuthForm>
            </div>

            <main class="admin-content admin-gutter flex w-full min-w-0 grow flex-col gap-6 py-4 sm:py-6 lg:py-8">
                <Toaster />
                <ShopWelcome v-if="page.props.firstSteps && !page.props.firstSteps.operator" />
                <FirstStepGuide v-if="page.props.firstSteps" />
                <div :lang="locale" class="contents">
                    <slot />
                </div>
            </main>
        </div>
    </div>
</template>
