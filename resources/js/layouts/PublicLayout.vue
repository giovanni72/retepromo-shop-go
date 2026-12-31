<script setup lang="ts">
import { useInterfaceLanguage } from '../composables/interfaceLanguage';
import messagesIT from '../../translations/ui/shop.json';

import { useCatalogAISearch } from '../composables/catalogAISearch';
import { Form, Link, usePage } from '@inertiajs/vue3';
import { defineAsyncComponent, computed, nextTick, ref, useTemplateRef, watch } from 'vue';

import { recentQueries } from '../components/catalog/headerSearch';
import SearchSuggestions from '../components/catalog/SearchSuggestions.vue';
import AssistantAvatar from '../components/catalog/AssistantAvatar.vue';
import { assistantIdentity } from '../types/assistantIdentity';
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
import { useRegistry, useStoreLanguage, withoutLanguage } from '../composables/storeLanguage';
const { languageNames } = useRegistry();
import type { CatalogFilters, PageInfo } from '../types/catalog';
import type { NavItem } from '../types/navigation';

import { provideRemoDock } from '../composables/remoDock';

provideRemoDock();
const CommercialAssistant = defineAsyncComponent(() => import('../components/catalog/CommercialAssistant.vue'));
const tr = useInterfaceLanguage(messagesIT);
const page = usePage();
const { locale, enabled, text, path } = useStoreLanguage();
const navigation = computed<NavItem[]>(() => [
    { label: 'Home', href: path('/'), exact: true },
    { label: tr('Products'), href: path('/products') },
    { label: tr('Brands'), href: path('/brands') },
    { label: tr('Promotions'), href: path('/promotions') },
]);
const style = computed(() => page.props.storeStyle);
const assistant = computed(() => assistantIdentity(style.value));
const searchLabel = computed(() => tr('Search with :name', { name: assistant.value.name }));
const contact = computed(() => page.props.storeContact);
const location = computed(() => {
    if (!contact.value) return '';
    const { postalCode, city, region, country } = contact.value;
    const countryName = country ? new Intl.DisplayNames(locale.value, { type: 'region' }).of(country) : '';
    return [[postalCode, city].filter(Boolean).join(' '), region, countryName].filter(Boolean).join(' · ');
});
const accountLink = computed(() =>
    page.props.customer
        ? { label: tr('My account'), href: path('/account') }
        : { label: tr('Sign in'), href: path('/login') },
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
const searchResults = computed(() => (searchFilters.value ? (page.props.products as PageInfo) : undefined));
const searchPageSize = computed(() => searchResults.value?.per_page);
const searchQuery = ref('');
const suggestionQuery = ref('');
const recent = ref<string[]>([]);
const historyKey = computed(() => 'rp-search:' + locale.value);
const searchOpen = ref(false);
function rememberSearch(term: string) {
    recent.value = term ? recentQueries(recent.value, term) : [];
    try {
        if (recent.value.length) sessionStorage.setItem(historyKey.value, JSON.stringify(recent.value));
        else sessionStorage.removeItem(historyKey.value);
    } catch {
        /* Private browsing may disable storage. */
    }
}
function submitHeader(event: Event) {
    if (searchQuery.value.trim()) rememberSearch(searchQuery.value);
    suggestionQuery.value = '';
    void submitAI(event);
}
async function runSuggestion(value: string) {
    cancelAI();
    searchQuery.value = value;
    await nextTick();
    searchInput.value?.form?.requestSubmit();
}
function navigateSearch(event: KeyboardEvent) {
    if (
        event.isComposing ||
        event.altKey ||
        event.ctrlKey ||
        event.metaKey ||
        !search.value?.open ||
        !searchInput.value
    )
        return;
    if (event.key !== 'ArrowDown' && event.key !== 'ArrowUp') return;
    const items = [searchInput.value, ...search.value.querySelectorAll<HTMLElement>('[data-search-choice]')];
    if (items.length === 1) return;
    const index = items.indexOf(event.target as HTMLElement);
    if (index < 0) return;
    event.preventDefault();
    items[(index + (event.key === 'ArrowDown' ? 1 : -1) + items.length) % items.length]?.focus();
}
function editSearch(event: Event) {
    cancelAI();
    suggestionQuery.value = (event.target as HTMLInputElement).value;
}
function toggleSearch() {
    searchOpen.value = !!search.value?.open;
    if (searchOpen.value) {
        try {
            recent.value = recentQueries(JSON.parse(sessionStorage.getItem(historyKey.value) ?? '[]'));
        } catch {
            recent.value = [];
        }
        suggestionQuery.value = searchQuery.value;
        searchInput.value?.focus();
    } else {
        cancelAI();
        suggestionQuery.value = '';
    }
}
watch(searchFilters, (filters) => (searchQuery.value = filters?.q ?? ''), { immediate: true });

const {
    enabled: aiEnabled,
    assistantEnabled,
    pending: aiPending,
    interpreting: aiInterpreting,
    recordSuggestions,
    feedback: aiFeedback,
    original: aiOriginal,
    submit: submitAI,
    cancel: cancelAI,
} = useCatalogAISearch(closeSearch);
const namedSearch = computed(() => aiEnabled.value && !page.props.catalogOperator);
function refineSearch() {
    if (!search.value) return;
    searchQuery.value = aiOriginal.value;
    search.value.open = true;
    searchInput.value?.focus();
}
function closeSearch(restoreFocus = false) {
    if (search.value) search.value.open = false;
    if (restoreFocus) searchButton.value?.focus();
}

function closeMobileMenu(restoreFocus = false) {
    if (mobileMenu.value) mobileMenu.value.open = false;
    if (restoreFocus) mobileMenuButton.value?.focus();
}

const alternates = computed(() => {
    const suffixStart = page.url.search(/[?#]/);
    const pathname = suffixStart < 0 ? page.url : page.url.slice(0, suffixStart);
    const current = withoutLanguage(pathname);
    const orderPage = /^\/(?:checkout\/receipt|account\/orders)\/(?:\d+|ORD-\d{4}-\d+)(?:\/payment)?$/i;
    const ordinaryPage =
        /^(\/|\/(?:products|catalog|brands|search)(?:\/[^/]+)?|\/promotions|\/pages\/[^/]+|\/(?:cart|checkout|login|forgot-password|verify-email|register(?:\/confirmation)?|account(?:\/(?:profile|email|password|billing|orders|addresses(?:\/(?:create|\d+\/edit))?))?))$/;
    if (!ordinaryPage.test(current) && !orderPage.test(current)) return [];
    return enabled.value
        .filter((code) => code !== locale.value && (!page.props.pageEditions || page.props.pageEditions.includes(code)))
        .map((code) => ({ code, href: path(suffixStart < 0 ? current : current + page.url.slice(suffixStart), code) }));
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
    <div
        :lang="locale"
        :dir="page.props.languageRTL ? 'rtl' : 'ltr'"
        :data-theme="style?.theme_id"
        :data-palette="style?.palette"
        :data-typography="style?.typography"
        :data-density="style?.density"
        class="store-shell flex min-h-screen flex-col font-sans text-zinc-700"
    >
        <StorePopups v-if="!page.props.catalogOperator" />
        <CommercialAssistant v-if="page.props.catalogOperator && assistantEnabled" :key="locale" />
        <header class="store-header sticky top-0 z-30 border-b border-zinc-200/80 bg-white/80 backdrop-blur">
            <CatalogOperatorBar v-if="page.props.catalogOperator" :operator="page.props.catalogOperator" />
            <div v-if="page.props.assistance" class="bg-amber-100 text-amber-950 print:hidden">
                <div class="mx-auto flex max-w-storefront items-center justify-between gap-3 px-4 py-2 text-sm sm:px-6">
                    <p class="min-w-0 wrap-anywhere">
                        {{ tr('You are acting on behalf of') }}
                        <strong>{{ page.props.assistance.name }} · {{ page.props.assistance.email }}</strong>
                        <span class="hidden md:inline"> (Admin · {{ page.props.assistance.admin }})</span>
                    </p>
                    <form :action="path('/logout')" method="post" class="shrink-0">
                        <input type="hidden" name="_token" :value="page.props.assistance.csrf" />
                        <button
                            class="cursor-pointer rounded-md bg-amber-950 px-3 py-2 font-semibold text-white hover:bg-amber-800"
                            type="submit"
                        >
                            {{ tr('End assistance') }}
                        </button>
                    </form>
                </div>
            </div>
            <div
                class="mx-auto flex min-h-16 max-w-storefront items-center justify-between gap-2 px-4 py-1 sm:gap-6 sm:px-6"
            >
                <AppLogo header :href="path('/')" />

                <nav
                    v-if="headerPages.length"
                    class="hidden items-center gap-1 md:flex"
                    :aria-label="tr('Main navigation')"
                >
                    <details ref="informationMenu" name="store-header-controls" class="relative">
                        <summary class="cursor-pointer rounded-lg px-3 py-2 text-sm text-zinc-700">
                            {{ tr('Information') }}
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
                        @toggle="toggleSearch"
                        @keydown="navigateSearch"
                        @keydown.esc.stop="closeSearch(true)"
                    >
                        <summary
                            ref="catalogSearchButton"
                            class="relative flex h-11 cursor-pointer list-none items-center justify-center gap-2 rounded-full [&::-webkit-details-marker]:hidden"
                            :class="
                                namedSearch
                                    ? 'w-11 bg-brand-50 text-brand-800 ring-1 ring-brand-200 hover:bg-brand-200 lg:w-auto lg:ps-2 lg:pe-3.5'
                                    : 'w-11 text-zinc-600 hover:bg-zinc-100'
                            "
                            :aria-label="
                                namedSearch
                                    ? searchLabel
                                    : aiEnabled
                                      ? tr('AI catalogue search')
                                      : tr('Search catalogue')
                            "
                        >
                            <template v-if="namedSearch">
                                <span class="hidden lg:block"
                                    ><AssistantAvatar :avatar="assistant" class="h-9 w-7"
                                /></span>
                                <span class="hidden max-w-40 truncate text-sm font-semibold lg:block">{{
                                    searchLabel
                                }}</span>
                            </template>
                            <Icon name="search" />
                            <span
                                v-if="aiEnabled"
                                aria-hidden="true"
                                class="absolute -end-1 top-0 rounded-md bg-indigo-700 px-1 text-[10px] font-bold leading-4 text-white ring-2 ring-white"
                                :class="{ 'lg:static lg:ring-0': namedSearch }"
                                >✦ AI</span
                            >
                        </summary>
                        <div
                            @submit.capture="submitHeader"
                            class="absolute inset-x-0 top-full border-b border-zinc-200 bg-white shadow-sm"
                        >
                            <div
                                v-if="namedSearch"
                                class="mx-auto flex max-w-storefront items-center gap-2 px-4 pt-3 sm:px-6 lg:hidden"
                            >
                                <AssistantAvatar :avatar="assistant" class="h-10 w-8 shrink-0" />
                                <strong class="text-sm break-words text-brand-800">{{ searchLabel }}</strong>
                            </div>
                            <Form
                                role="search"
                                :aria-label="tr('Catalogue search')"
                                :action="path('/search')"
                                method="get"
                                class="mx-auto flex max-w-storefront items-center gap-2 px-4 py-3 sm:px-6"
                                @success="closeSearch()"
                            >
                                <label for="store-catalog-search" class="sr-only">
                                    {{ tr('Search by name or code') }}
                                </label>
                                <input
                                    id="store-catalog-search"
                                    ref="catalogSearchInput"
                                    v-model="searchQuery"
                                    @input="editSearch"
                                    autocomplete="off"
                                    name="q"
                                    type="search"
                                    maxlength="120"
                                    class="form-field min-w-0 flex-1"
                                    :placeholder="
                                        namedSearch ? tr('Describe a product') : tr('Product, code, brand or colour')
                                    "
                                />
                                <input type="hidden" name="header" value="true" />
                                <input v-if="searchPageSize" type="hidden" name="per_page" :value="searchPageSize" />
                                <Button type="submit" :disabled="aiPending">{{ tr('Search') }}</Button>
                            </Form>
                            <p
                                v-if="namedSearch && !aiPending && !suggestionQuery"
                                class="mx-auto max-w-storefront px-4 pb-3 text-sm text-zinc-600 sm:px-6"
                            >
                                {{ tr('Try a description such as “blue water bottles in stock”.') }}
                            </p>
                            <SearchSuggestions
                                v-if="searchOpen && !aiPending"
                                :recent="recent"
                                @clear="rememberSearch('')"
                                @run="runSuggestion"
                                :query="suggestionQuery"
                                @resolved="recordSuggestions"
                                @choose="closeSearch()"
                            />
                            <p
                                v-if="aiInterpreting"
                                role="status"
                                class="mx-auto max-w-storefront px-4 pb-3 text-sm text-indigo-800 sm:px-6"
                            >
                                ✦ {{ tr('Interpreting your search…') }}
                            </p>
                        </div>
                    </details>
                    <Link
                        v-for="other in alternates"
                        :key="other.code"
                        :href="other.href"
                        :hreflang="other.code"
                        :lang="other.code"
                        :aria-label="languageNames[other.code]"
                        class="grid min-h-11 min-w-11 place-items-center rounded-lg text-xs font-semibold text-brand-800 hover:bg-brand-50"
                        >{{ other.code.toUpperCase() }}</Link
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
                            :aria-label="tr('Navigation menu')"
                            aria-controls="mobile-menu"
                        >
                            <Icon name="menu" class="group-open:hidden" />
                            <Icon name="close" class="hidden group-open:block" />
                        </summary>
                        <nav
                            id="mobile-menu"
                            class="absolute inset-x-0 top-full flex max-h-[75dvh] flex-col gap-1 overflow-y-auto border-y border-zinc-200 bg-white px-4 py-3 shadow-sm"
                            :aria-label="tr('Mobile navigation')"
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
        <div
            v-if="aiFeedback"
            role="status"
            class="flex items-center justify-center gap-3 bg-indigo-50 px-4 py-2 text-sm text-indigo-950"
        >
            <div class="min-w-0 wrap-anywhere">
                <span v-if="aiFeedback === 'fallback'">{{
                    tr('AI unavailable. Showing standard search results.')
                }}</span>
                <span v-else-if="aiFeedback === 'partial'">{{
                    tr('AI applied only some criteria. Check the filters.')
                }}</span>
                <span v-else>✦ {{ tr('AI search filters applied') }} · «{{ aiOriginal }}»</span>
                <template v-if="namedSearch && searchResults && aiFeedback !== 'fallback'">
                    <p v-if="!searchResults.total">{{ tr('Try fewer details or remove a filter.') }}</p>
                    <p v-else-if="searchResults.last_page > 1">
                        {{ tr('Narrow the results by adding a colour or brand.') }}
                    </p>
                    <button
                        type="button"
                        class="mt-1 block font-semibold underline underline-offset-2"
                        @click="refineSearch"
                    >
                        {{ tr('Edit search with :name', { name: assistant.name }) }}
                    </button>
                </template>
            </div>
            <button type="button" class="px-2 text-lg" :aria-label="tr('Close')" @click="aiFeedback = undefined">
                ×
            </button>
        </div>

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
                    <AppLogo header :href="path('/')" />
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
                    <h2 class="font-semibold text-zinc-900">{{ tr('Explore') }}</h2>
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
                        {{ tr('Purchases') }}
                    </h2>
                    <Link :href="path('/account')" class="text-zinc-500 hover:text-zinc-900">
                        {{ tr('My account') }}
                    </Link>
                    <Link :href="path('/cart')" class="text-zinc-500 hover:text-zinc-900">
                        {{ tr('Cart') }}
                    </Link>
                </nav>
                <div v-if="footerPages.length" class="flex flex-col gap-2 text-sm">
                    <h2 class="font-semibold text-zinc-900">{{ tr('Information') }}</h2>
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
                    <span>© {{ year }} {{ page.props.name }}. {{ tr('All rights reserved.') }}</span>
                    <span v-if="page.props.storeBuildVersion" class="tabular-nums">
                        {{ tr('Build version') }} {{ page.props.storeBuildVersion }}
                    </span>
                </div>
            </div>
        </footer>
    </div>
</template>
