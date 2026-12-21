<script setup lang="ts">
import { Form, Head, Link, usePage } from '@inertiajs/vue3';
import { computed, ref, useTemplateRef, watch } from 'vue';

import StorePopups from '../components/StorePopups.vue';
import AppLogo from '../components/AppLogo.vue';
import Button from '../components/Button.vue';
import StoreCatalogMobileMenu from '../components/catalog/StoreCatalogMobileMenu.vue';
import StoreCatalogNavigation from '../components/catalog/StoreCatalogNavigation.vue';
import CatalogOperatorBar from '../components/catalog/CatalogOperatorBar.vue';
import MiniCart from '../components/cart/MiniCart.vue';
import Toaster from '../components/Toaster.vue';
import Icon from '../components/Icon.vue';
import NavLink from '../components/NavLink.vue';
import { useStoreLanguage, withoutLanguage } from '../composables/storeLanguage';
import type { CatalogFilters, PageInfo } from '../types/catalog';
import type { NavItem } from '../types/navigation';

const page = usePage();
const { locale, enabled, text, path } = useStoreLanguage();
const navigation = computed<NavItem[]>(() => [
    { label: 'Home', href: path('/'), exact: true },
    { label: text('Prodotti', 'Products'), href: path('/products') },
    { label: text('Marchi', 'Brands'), href: path('/brands') },
    { label: text('Promozioni', 'Promotions'), href: path('/promotions') },
]);
const style = computed(() => page.props.storeStyle);
const contact = computed(() => page.props.storeContact);
const location = computed(() => {
    if (!contact.value) return '';
    const { postalCode, city, region, country } = contact.value;
    const countryName = country ? new Intl.DisplayNames(locale.value, { type: 'region' }).of(country) : '';
    return [[postalCode, city].filter(Boolean).join(' '), region, countryName].filter(Boolean).join(' · ');
});
const accountLink = computed(() =>
    page.props.customer
        ? { label: text('Il mio account', 'My account'), href: path('/account') }
        : { label: text('Accedi', 'Sign in'), href: path('/login') },
);
const info = useTemplateRef<HTMLDetailsElement>('informationMenu');
const mobileMenu = useTemplateRef<HTMLDetailsElement>('mobileMenu');
const mobileMenuButton = useTemplateRef<HTMLElement>('mobileMenuButton');
const search = useTemplateRef<HTMLDetailsElement>('catalogSearch');
const searchButton = useTemplateRef<HTMLElement>('catalogSearchButton');
const searchInput = useTemplateRef<HTMLInputElement>('catalogSearchInput');
const searchFilters = computed(() =>
    page.component === 'Shop/Products/Index' ? (page.props.filters as CatalogFilters) : undefined,
);
const searchPageSize = computed(() => (searchFilters.value ? (page.props.products as PageInfo).per_page : undefined));
const searchQuery = ref('');
watch(searchFilters, (filters) => (searchQuery.value = filters?.q ?? ''), { immediate: true });

function closeSearch(restoreFocus = false) {
    if (search.value) search.value.open = false;
    if (restoreFocus) searchButton.value?.focus();
}

function closeMobileMenu(restoreFocus = false) {
    if (mobileMenu.value) mobileMenu.value.open = false;
    if (restoreFocus) mobileMenuButton.value?.focus();
}

const alternate = computed(() => {
    const suffixStart = page.url.search(/[?#]/);
    const pathname = suffixStart < 0 ? page.url : page.url.slice(0, suffixStart);
    const current = withoutLanguage(pathname);
    const other = enabled.value.find((code) => code !== locale.value);
    if (!other) return '';
    const orderPage = /^\/(?:checkout\/receipt|account\/orders)\/(?:\d+|ORD-\d{4}-\d+)(?:\/payment)?$/i;
    const ordinaryPage =
        /^(\/|\/(?:products|catalog|brands|search)(?:\/[^/]+)?|\/promotions|\/pages\/[^/]+|\/(?:cart|checkout|login|forgot-password|verify-email|register(?:\/confirmation)?|account(?:\/(?:profile|email|password|billing|orders|addresses(?:\/(?:create|\d+\/edit))?))?))$/;
    if (!ordinaryPage.test(current) && !orderPage.test(current)) return '';
    return path(suffixStart < 0 ? current : current + page.url.slice(suffixStart), other);
});
const content = computed(() =>
    (page.props.contentNavigation ?? []).map((item) => ({
        ...item,
        href: path('/pages/' + item.slug),
        label: locale.value === 'en' ? item.name_en || item.name : item.name,
    })),
);
const headerPages = computed(() => content.value.filter((item) => item.header_menu));
const footerPages = computed(() => content.value.filter((item) => item.footer_menu));
const year = new Date().getFullYear();
watch(
    locale,
    (value) => {
        if (typeof document !== 'undefined') document.documentElement.lang = value;
    },
    { immediate: true },
);

watch(
    () => page.url,
    () => {
        closeMobileMenu();
        if (info.value) info.value.open = false;
        closeSearch();
    },
);
</script>

<template>
    <Head v-if="page.props.storeBranding?.favicon">
        <link rel="icon" head-key="store-favicon" :href="page.props.storeBranding.favicon" />
    </Head>
    <div
        :lang="locale"
        :data-theme="style?.theme_id"
        :data-palette="style?.palette"
        :data-typography="style?.typography"
        :data-density="style?.density"
        class="store-shell flex min-h-screen flex-col font-sans text-zinc-700"
    >
        <StorePopups v-if="!page.props.catalogOperator" />
        <header class="store-header sticky top-0 z-30 border-b border-zinc-200/80 bg-white/80 backdrop-blur">
            <CatalogOperatorBar v-if="page.props.catalogOperator" :operator="page.props.catalogOperator" />
            <div v-if="page.props.assistance" class="bg-amber-100 text-amber-950 print:hidden">
                <div class="mx-auto flex max-w-storefront items-center justify-between gap-3 px-4 py-2 text-sm sm:px-6">
                    <p class="min-w-0 wrap-anywhere">
                        {{ text('Stai operando per conto di', 'You are acting on behalf of') }}
                        <strong>{{ page.props.assistance.name }} · {{ page.props.assistance.email }}</strong>
                        <span class="hidden md:inline"> (Admin · {{ page.props.assistance.admin }})</span>
                    </p>
                    <form :action="path('/logout')" method="post" class="shrink-0">
                        <input type="hidden" name="_token" :value="page.props.assistance.csrf" />
                        <button
                            class="cursor-pointer rounded-md bg-amber-950 px-3 py-2 font-semibold text-white hover:bg-amber-800"
                            type="submit"
                        >
                            {{ text('Termina assistenza', 'End assistance') }}
                        </button>
                    </form>
                </div>
            </div>
            <div class="mx-auto flex h-16 max-w-storefront items-center justify-between gap-2 px-4 sm:gap-6 sm:px-6">
                <AppLogo :href="path('/')" />

                <nav
                    v-if="headerPages.length"
                    class="hidden items-center gap-1 md:flex"
                    :aria-label="text('Navigazione principale', 'Main navigation')"
                >
                    <details ref="informationMenu" name="store-header-controls" class="relative">
                        <summary class="cursor-pointer rounded-lg px-3 py-2 text-sm text-zinc-700">
                            {{ text('Informazioni', 'Information') }}
                        </summary>
                        <div
                            class="absolute top-full right-0 grid max-h-80 min-w-48 overflow-auto rounded-lg border border-zinc-200 bg-white p-2 shadow-lg"
                        >
                            <NavLink v-for="item in headerPages" :key="item.href" :item="item" />
                        </div>
                    </details>
                </nav>

                <div class="flex shrink-0 items-center gap-1 sm:gap-2">
                    <details
                        ref="catalogSearch"
                        name="store-header-controls"
                        @toggle="search?.open && searchInput?.focus()"
                        @keydown.esc.stop="closeSearch(true)"
                    >
                        <summary
                            ref="catalogSearchButton"
                            class="grid size-11 cursor-pointer list-none place-items-center rounded-lg text-zinc-600 hover:bg-zinc-100 [&::-webkit-details-marker]:hidden"
                            :aria-label="text('Cerca nel catalogo', 'Search catalogue')"
                        >
                            <Icon name="search" />
                        </summary>
                        <div class="absolute inset-x-0 top-full border-b border-zinc-200 bg-white shadow-sm">
                            <Form
                                role="search"
                                :aria-label="text('Ricerca nel catalogo', 'Catalogue search')"
                                :action="path('/search')"
                                method="get"
                                class="mx-auto flex max-w-storefront items-center gap-2 px-4 py-3 sm:px-6"
                                @success="closeSearch()"
                            >
                                <label for="store-catalog-search" class="sr-only">
                                    {{ text('Cerca per nome o codice', 'Search by name or code') }}
                                </label>
                                <input
                                    id="store-catalog-search"
                                    ref="catalogSearchInput"
                                    v-model="searchQuery"
                                    name="q"
                                    type="search"
                                    maxlength="120"
                                    class="form-field min-w-0 flex-1"
                                    :placeholder="text('Nome o codice prodotto', 'Product name or code')"
                                />
                                <input
                                    v-if="searchFilters?.category"
                                    type="hidden"
                                    name="category"
                                    :value="searchFilters.category"
                                />
                                <input
                                    v-if="searchFilters?.brand"
                                    type="hidden"
                                    name="brand"
                                    :value="searchFilters.brand"
                                />
                                <input v-if="page.props.scope === 'brand'" type="hidden" name="scope" value="brand" />
                                <input v-if="searchFilters?.available" type="hidden" name="available" value="true" />
                                <input v-if="searchPageSize" type="hidden" name="per_page" :value="searchPageSize" />
                                <Button type="submit">{{ text('Cerca', 'Search') }}</Button>
                            </Form>
                        </div>
                    </details>
                    <Link
                        v-if="alternate"
                        :href="alternate"
                        :hreflang="text('en', 'it')"
                        :lang="text('en', 'it')"
                        :aria-label="text('English', 'Italiano')"
                        class="grid min-h-11 min-w-11 place-items-center rounded-lg text-xs font-semibold text-brand-800 hover:bg-brand-50"
                        >{{ text('EN', 'IT') }}</Link
                    >
                    <Link
                        v-if="!page.props.catalogOperator"
                        :href="accountLink.href"
                        class="hidden rounded-lg bg-zinc-900 px-3.5 py-2 text-sm font-medium text-white transition-colors hover:bg-zinc-700 sm:inline-flex"
                    >
                        {{ accountLink.label }}
                    </Link>
                    <MiniCart v-if="!page.props.catalogOperator" />
                    <details
                        ref="mobileMenu"
                        name="store-header-controls"
                        class="group md:hidden"
                        @keydown.esc.stop="closeMobileMenu(true)"
                    >
                        <summary
                            ref="mobileMenuButton"
                            class="grid size-11 cursor-pointer list-none place-items-center rounded-lg text-zinc-600 hover:bg-zinc-100 [&::-webkit-details-marker]:hidden"
                            :aria-label="text('Menu di navigazione', 'Navigation menu')"
                            aria-controls="mobile-menu"
                        >
                            <Icon name="menu" class="group-open:hidden" />
                            <Icon name="close" class="hidden group-open:block" />
                        </summary>
                        <nav
                            id="mobile-menu"
                            class="absolute inset-x-0 top-full flex max-h-[75dvh] flex-col gap-1 overflow-y-auto border-y border-zinc-200 bg-white px-4 py-3 shadow-sm"
                            :aria-label="text('Navigazione mobile', 'Mobile navigation')"
                        >
                            <StoreCatalogMobileMenu />
                            <NavLink v-for="item in headerPages" :key="item.href" :item="item" />
                            <NavLink v-if="!page.props.catalogOperator" :item="accountLink" />
                        </nav>
                    </details>
                </div>
            </div>
            <StoreCatalogNavigation />
        </header>

        <main class="store-main mx-auto flex w-full max-w-storefront grow flex-col px-4 sm:px-6">
            <Toaster class="print:hidden" />
            <slot />
        </main>

        <footer class="border-t border-zinc-200 bg-white">
            <div
                class="mx-auto grid max-w-storefront gap-8 px-4 py-10 sm:grid-cols-2 sm:px-6"
                :class="footerPages.length ? 'lg:grid-cols-4' : 'lg:grid-cols-3'"
            >
                <div class="flex flex-col gap-3">
                    <AppLogo :href="path('/')" />
                    <address
                        v-if="
                            contact &&
                            (contact.legalName || contact.address || location || contact.email || contact.phone)
                        "
                        class="grid gap-1 text-sm text-zinc-600 not-italic"
                    >
                        <span v-if="contact.legalName">{{ contact.legalName }}</span>
                        <span v-if="contact.address">{{ contact.address }}</span>
                        <span v-if="location">{{ location }}</span>
                        <a v-if="contact.email" :href="'mailto:' + contact.email" class="break-words hover:underline">{{
                            contact.email
                        }}</a>
                        <a v-if="contact.phone" :href="'tel:' + contact.phone" class="hover:underline">{{
                            contact.phone
                        }}</a>
                    </address>
                </div>
                <div class="flex flex-col gap-2 text-sm">
                    <h2 class="font-semibold text-zinc-900">{{ text('Esplora', 'Explore') }}</h2>
                    <Link
                        v-for="item in navigation"
                        :key="item.href"
                        :href="item.href"
                        class="text-zinc-500 hover:text-zinc-900"
                    >
                        {{ item.label }}
                    </Link>
                </div>
                <nav
                    v-if="!page.props.catalogOperator"
                    class="flex flex-col gap-2 text-sm"
                    aria-labelledby="store-footer-purchases"
                >
                    <h2 id="store-footer-purchases" class="font-semibold text-zinc-900">
                        {{ text('Acquisti', 'Purchases') }}
                    </h2>
                    <Link :href="path('/account')" class="text-zinc-500 hover:text-zinc-900">
                        {{ text('Il mio account', 'My account') }}
                    </Link>
                    <Link :href="path('/cart')" class="text-zinc-500 hover:text-zinc-900">
                        {{ text('Carrello', 'Cart') }}
                    </Link>
                </nav>
                <div v-if="footerPages.length" class="flex flex-col gap-2 text-sm">
                    <h2 class="font-semibold text-zinc-900">{{ text('Informazioni', 'Information') }}</h2>
                    <Link
                        v-for="item in footerPages"
                        :key="item.href"
                        :href="item.href"
                        class="text-zinc-500 hover:text-zinc-900"
                        >{{ item.label }}</Link
                    >
                </div>
            </div>
            <div class="border-t border-zinc-100">
                <div
                    class="mx-auto flex max-w-storefront flex-wrap items-baseline justify-between gap-x-6 gap-y-2 px-4 py-5 text-xs text-zinc-600 sm:px-6"
                >
                    <span
                        >© {{ year }} {{ page.props.name }}.
                        {{ text('Tutti i diritti riservati.', 'All rights reserved.') }}</span
                    >
                    <span v-if="page.props.storeBuildVersion" class="tabular-nums">
                        {{ text('Versione build', 'Build version') }} {{ page.props.storeBuildVersion }}
                    </span>
                </div>
            </div>
        </footer>
    </div>
</template>
