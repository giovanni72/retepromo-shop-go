<script setup lang="ts">
import CatalogPager from '../../../components/catalog/CatalogPager.vue';
import CatalogImage from '../../../components/catalog/CatalogImage.vue';
import { Form, Link, router, usePage } from '@inertiajs/vue3';
import { computed, onMounted, onUnmounted, ref } from 'vue';
import Button from '../../../components/Button.vue';
import ButtonLink from '../../../components/ButtonLink.vue';
import CategoryBrowser from '../../../components/catalog/CategoryBrowser.vue';
import EmptyState from '../../../components/EmptyState.vue';
import FilterList from '../../../components/catalog/FilterList.vue';
import FilterSection from '../../../components/catalog/FilterSection.vue';
import FormCheckbox from '../../../components/FormCheckbox.vue';
import ModelInput from '../../../components/catalog/ModelInput.vue';
import Icon from '../../../components/Icon.vue';
import ProductCards from '../../../components/catalog/ProductCards.vue';
import StorePageHead from '../../../components/catalog/StorePageHead.vue';
import Tooltip from '../../../components/Tooltip.vue';
import { useCatalogFilters } from '../../../composables/catalogFilters';
import { useStoreLanguage } from '../../../composables/storeLanguage';
import type {
    CatalogCard,
    CatalogFilters,
    Page,
    PublicBrand,
    PublicTaxonomy,
    TaxonomyChoice,
} from '../../../types/catalog';
const props = defineProps<{
    products: Page<CatalogCard>;
    filters: CatalogFilters;
    categories: TaxonomyChoice[];
    brands: TaxonomyChoice[];
    colors: string[];
    selectedBrand: PublicBrand | null;
    selectedCategory: PublicTaxonomy | null;
    pageSizes: number[];
    publicOrigin: string;
    basePath: string;
    scope: '' | 'brand' | 'category' | 'search';
}>();
const { path, text, locale } = useStoreLanguage();
const { filters, shortTerm, listingQuery, listingUrl, search, apply, selectColor, clearTimer, pageSizeAction } =
    useCatalogFilters(props, path);
const enhanced = ref(false);
let unsubscribe: (() => void) | undefined;
onMounted(() => {
    enhanced.value = true;
    unsubscribe = router.on('start', clearTimer);
});
onUnmounted(() => unsubscribe?.());
const heading = computed(() => props.selectedCategory ?? props.selectedBrand);
const title = computed(() =>
    props.scope === 'search'
        ? text(`Risultati per «${props.filters.q}»`, `Results for “${props.filters.q}”`)
        : heading.value?.name || text('Prodotti', 'Products'),
);
const shared = usePage();
const navigation = computed(() => shared.props.catalogNavigation);
const subcategories = computed(() =>
    props.scope === 'category'
        ? props.categories.filter((item) => item.parent_slug === props.selectedCategory?.slug)
        : [],
);
const brandChoices = computed(() => {
    const current = props.selectedBrand;
    if (props.scope !== 'brand' || !current) return props.brands;
    const listed = navigation.value?.brands ?? [];
    // The menu lists a limited number of brands, so the current one may be missing.
    const brands = listed.some((item) => item.slug === current.slug) ? listed : [current, ...listed];
    return brands.map(({ name, slug }) => ({ name, slug, depth: 0 }));
});
const bySlug = computed(() => new Map(props.categories.map((item) => [item.slug, item])));
// The chosen category and everything above it, from the top level down.
const categoryTrail = computed(() => {
    const trail: TaxonomyChoice[] = [];
    let item = bySlug.value.get(filters.value.category);
    while (item && !trail.includes(item)) {
        trail.unshift(item);
        item = item.parent_slug ? bySlug.value.get(item.parent_slug) : undefined;
    }
    return trail;
});
// Open the tree only along the chosen category: the whole catalogue would be too long to scan.
const visibleCategories = computed(() => {
    const open = new Set(categoryTrail.value.map((item) => item.slug));
    return props.categories.filter((item) => !item.depth || open.has(item.parent_slug ?? ''));
});
function categoryUrl(slug: string) {
    if (props.scope !== 'category') return listingUrl({ category: slug });
    const query = listingQuery().toString();
    return path(slug ? '/catalog/' + encodeURIComponent(slug) : '/products') + (query && '?' + query);
}
function brandUrl(slug: string) {
    if (props.scope !== 'brand') return listingUrl({ brand: slug });
    const query = listingQuery().toString();
    return path(slug ? '/brands/' + encodeURIComponent(slug) : '/products') + (query && '?' + query);
}
function choose(changes: Partial<CatalogFilters>) {
    Object.assign(filters.value, changes);
    apply();
}
function choiceName(items: TaxonomyChoice[], slug: string) {
    if (!slug) return '';
    return items.find((item) => item.slug === slug)?.name ?? text('Selezione non disponibile', 'Unavailable selection');
}
const chosenCategory = computed(() => choiceName(props.categories, props.filters.category));
const chosenBrand = computed(() => choiceName(brandChoices.value, props.filters.brand));
const activeFilters = computed(() => {
    const { q, category, brand, available, color } = props.filters;
    const active: { label: string; clear: Partial<CatalogFilters> }[] = [];
    if (props.scope !== 'search' && q) active.push({ label: `«${q}»`, clear: { q: '' } });
    if (props.scope !== 'category' && category) {
        active.push({ label: chosenCategory.value, clear: { category: '' } });
    }
    if (props.scope !== 'brand' && brand) active.push({ label: chosenBrand.value, clear: { brand: '' } });
    if (color) active.push({ label: familyName(color), clear: { color: '' } });
    if (available) active.push({ label: text('Solo disponibili', 'In stock only'), clear: { available: false } });
    return active;
});
const productCount = computed(
    () =>
        `${props.products.total} ${props.products.total === 1 ? text('prodotto', 'product') : text('prodotti', 'products')}`,
);
const families: Record<string, { label: [string, string]; background: string }> = {
    white: { label: ['Bianco', 'White'], background: '#ffffff' },
    black: { label: ['Nero', 'Black'], background: '#111111' },
    grey: { label: ['Grigio', 'Grey'], background: '#9ca3af' },
    beige: { label: ['Beige', 'Beige'], background: '#e8d8b8' },
    brown: { label: ['Marrone', 'Brown'], background: '#7b4a2d' },
    red: { label: ['Rosso', 'Red'], background: '#c8102e' },
    pink: { label: ['Rosa', 'Pink'], background: '#f4a6c0' },
    orange: { label: ['Arancione', 'Orange'], background: '#f28c28' },
    yellow: { label: ['Giallo', 'Yellow'], background: '#f5d000' },
    green: { label: ['Verde', 'Green'], background: '#2e8b57' },
    'light-blue': { label: ['Azzurro', 'Light blue'], background: '#87ceeb' },
    blue: { label: ['Blu', 'Blue'], background: '#1e3a8a' },
    purple: { label: ['Viola', 'Purple'], background: '#6a3d9a' },
    multi: {
        label: ['Multicolore', 'Multicolour'],
        background: 'conic-gradient(#c8102e, #f5d000, #2e8b57, #1e3a8a, #6a3d9a, #c8102e)',
    },
};
function familyName(family: string) {
    const label = families[family]?.label ?? [family, family];
    return text(label[0], label[1]);
}
const views = [
    { value: 'grid', icon: 'dashboard', label: ['Griglia', 'Grid'] },
    { value: 'list', icon: 'list', label: ['Elenco', 'List'] },
] as const;
</script>
<template>
    <StorePageHead :title="title" :description="heading?.description" :origin="publicOrigin" :local="basePath" />
    <nav
        v-if="scope"
        :aria-label="text('Percorso di navigazione', 'Breadcrumb')"
        class="flex flex-wrap gap-2 text-sm text-zinc-600"
    >
        <Link :href="path('/products')" class="font-medium text-brand-800 hover:underline">{{
            text('Prodotti', 'Products')
        }}</Link>
        <template v-if="scope === 'brand'">
            <span aria-hidden="true">/</span>
            <Link :href="path('/brands')" class="font-medium text-brand-800 hover:underline">{{
                text('Marchi', 'Brands')
            }}</Link>
        </template>
        <template v-if="scope === 'category'">
            <template v-for="item in categoryTrail.slice(0, -1)" :key="item.slug">
                <span aria-hidden="true">/</span>
                <Link
                    :href="path('/catalog/' + encodeURIComponent(item.slug))"
                    class="font-medium text-brand-800 hover:underline"
                    >{{ item.name }}</Link
                >
            </template>
        </template>
        <span aria-hidden="true">/</span>
        <span aria-current="page">{{ scope === 'search' ? text('Ricerca', 'Search') : heading?.name }}</span>
    </nav>
    <header class="flex flex-wrap items-center gap-4">
        <CatalogImage
            v-if="selectedBrand?.logo && scope !== 'category'"
            :url="selectedBrand.logo"
            :photo="selectedBrand.logo_photo"
            slot-size="brand"
            alt=""
            class="surface-frame h-16 w-24 object-scale-down p-2"
        />
        <div class="min-w-0">
            <h1 class="store-display text-3xl font-semibold tracking-tight text-zinc-900 [overflow-wrap:anywhere]">
                {{ title }}
            </h1>
            <p v-if="heading?.description" class="mt-1 max-w-prose whitespace-pre-line text-sm text-zinc-700">
                {{ heading.description }}
            </p>
        </div>
    </header>
    <CategoryBrowser
        v-if="subcategories.length"
        :title="text('Sottocategorie', 'Subcategories')"
        :items="subcategories"
        :categories="categories"
    />
    <div class="grid items-start gap-6 lg:grid-cols-[17rem_minmax(0,1fr)]">
        <!-- top-32 clears the sticky store header and its category bar. -->
        <form
            class="surface-frame min-w-0 lg:sticky lg:top-32 lg:max-h-[calc(100dvh-9rem)] lg:overflow-x-hidden lg:overflow-y-auto lg:[scrollbar-width:thin]"
            :aria-label="text('Filtri del catalogo', 'Catalogue filters')"
            method="get"
            :action="path('/search')"
            @submit.prevent="apply(true)"
        >
            <!-- A checkbox folds the filters on small screens even before scripts load. -->
            <input id="catalog-filters-toggle" type="checkbox" class="peer sr-only lg:hidden" />
            <header
                class="flex items-center gap-2.5 rounded-xl bg-white px-5 py-4 lg:sticky lg:top-0 lg:z-10 lg:rounded-b-none lg:border-b lg:border-zinc-100 peer-focus-visible:outline-2 peer-focus-visible:outline-brand-600 max-lg:[&_.chevron]:transition-transform peer-checked:[&_.chevron]:rotate-180"
            >
                <label
                    for="catalog-filters-toggle"
                    class="flex grow items-center gap-2.5 max-lg:cursor-pointer lg:pointer-events-none"
                >
                    <Icon name="sliders" size="md" class="text-brand-800" />
                    <span class="text-sm font-semibold text-zinc-900">{{ text('Filtri', 'Filters') }}</span>
                    <span
                        v-if="activeFilters.length"
                        class="grid h-5 min-w-5 place-items-center rounded-full bg-brand-600 px-1.5 text-xs font-semibold text-white tabular-nums"
                        >{{ activeFilters.length }}</span
                    >
                    <Icon name="chevron-down" size="sm" class="chevron ml-auto text-zinc-500 lg:hidden" />
                </label>
                <Link
                    v-if="activeFilters.length"
                    :href="path(basePath)"
                    class="text-sm font-medium text-brand-800 hover:underline"
                    >{{ text('Azzera', 'Clear') }}</Link
                >
            </header>
            <div class="hidden peer-checked:block lg:block">
                <input v-if="filters.view === 'list'" name="view" type="hidden" value="list" />
                <input v-if="filters.color" name="color" type="hidden" :value="filters.color" />
                <input v-if="filters.category" name="category" type="hidden" :value="filters.category" />
                <input v-if="filters.brand" name="brand" type="hidden" :value="filters.brand" />
                <input v-if="scope === 'brand'" name="scope" type="hidden" value="brand" />
                <input type="hidden" name="per_page" :value="products.per_page" />
                <div class="grid gap-4 border-t border-zinc-100 px-5 py-4 lg:border-t-0">
                    <ModelInput
                        id="catalog-search"
                        v-model="filters.q"
                        :hint="
                            enhanced && shortTerm
                                ? text(
                                      'Premi Invio per cercare con meno di 3 caratteri.',
                                      'Press Enter to search with fewer than 3 characters.',
                                  )
                                : undefined
                        "
                        @update:model-value="search"
                        :label="text('Cerca prodotti', 'Search products')"
                        :placeholder="text('Nome o codice', 'Name or code')"
                        name="q"
                        type="search"
                        maxlength="120"
                    />
                    <label class="flex cursor-pointer items-center gap-2.5 text-sm text-zinc-800">
                        <FormCheckbox v-model="filters.available" name="available" value="true" @change="apply()" />
                        {{ text('Solo disponibili', 'In stock only') }}
                    </label>
                    <Button v-if="!enhanced" type="submit">{{ text('Filtra', 'Filter') }}</Button>
                </div>
                <FilterSection v-if="categories.length" :title="text('Categoria', 'Category')" :value="chosenCategory">
                    <FilterList
                        :items="visibleCategories"
                        :selected="filters.category"
                        :empty-label="text('Tutte le categorie', 'All categories')"
                        :href="categoryUrl"
                        :navigate="scope === 'category'"
                        @select="choose({ category: $event })"
                    />
                </FilterSection>
                <FilterSection v-if="brandChoices.length" :title="text('Marchio', 'Brand')" :value="chosenBrand">
                    <FilterList
                        :items="brandChoices"
                        :selected="filters.brand"
                        :empty-label="text('Tutti i marchi', 'All brands')"
                        :search-label="brandChoices.length > 10 ? text('Trova un marchio', 'Find a brand') : undefined"
                        :href="brandUrl"
                        :navigate="scope === 'brand'"
                        @select="choose({ brand: $event })"
                    />
                </FilterSection>
                <FilterSection
                    v-if="colors.length"
                    :title="text('Colore', 'Colour')"
                    :value="props.filters.color && familyName(props.filters.color)"
                    open
                >
                    <ul class="-mx-1 grid grid-cols-[repeat(auto-fill,minmax(2.5rem,1fr))] gap-1">
                        <li v-for="family in colors" :key="family">
                            <Tooltip :text="familyName(family)">
                                <a
                                    :href="listingUrl({ color: filters.color === family ? '' : family })"
                                    @click.exact.prevent="selectColor(filters.color === family ? '' : family)"
                                    :aria-label="familyName(family)"
                                    :aria-current="filters.color === family ? 'true' : undefined"
                                    class="grid size-10 place-items-center rounded-full border-2 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand-800"
                                    :class="
                                        filters.color === family
                                            ? 'border-brand-600'
                                            : 'border-transparent hover:border-zinc-300'
                                    "
                                >
                                    <span
                                        aria-hidden="true"
                                        class="size-7 rounded-full ring-1 ring-zinc-900/15 ring-inset"
                                        :style="{ background: families[family]?.background }"
                                    />
                                </a>
                            </Tooltip>
                        </li>
                    </ul>
                </FilterSection>
                <div class="border-t border-zinc-100 p-4 lg:hidden">
                    <label
                        for="catalog-filters-toggle"
                        class="flex min-h-11 cursor-pointer items-center justify-center rounded-lg bg-mare-600 px-4 text-sm font-medium text-white"
                        >{{ text('Mostra', 'Show') }} {{ productCount }}</label
                    >
                </div>
            </div>
        </form>
        <div class="grid min-w-0 content-start gap-4">
            <div v-if="products.total" class="flex flex-wrap items-center justify-between gap-3">
                <p class="text-sm text-zinc-600" role="status">
                    <strong class="font-semibold text-zinc-900">{{ productCount }}</strong>
                    <template v-if="products.last_page > 1"> · {{ products.from }}–{{ products.to }}</template>
                </p>
                <div class="flex items-center gap-3">
                    <nav
                        class="flex rounded-lg border border-zinc-200 bg-white p-0.5"
                        :aria-label="text('Visualizzazione dei prodotti', 'Product view')"
                    >
                        <Link
                            v-for="option in views"
                            :key="option.value"
                            :href="listingUrl({ view: option.value })"
                            preserve-scroll
                            class="grid size-9 place-items-center rounded-md"
                            :class="
                                filters.view === option.value
                                    ? 'bg-brand-50 text-brand-800'
                                    : 'text-zinc-700 hover:bg-zinc-100'
                            "
                            :title="text(option.label[0], option.label[1])"
                            :aria-label="text(option.label[0], option.label[1])"
                            :aria-current="filters.view === option.value ? 'true' : undefined"
                        >
                            <Icon :name="option.icon" size="sm" />
                        </Link>
                    </nav>
                    <Form
                        :action="pageSizeAction"
                        method="get"
                        :options="{ preserveScroll: true }"
                        class="flex items-center gap-2 text-sm text-zinc-700"
                    >
                        <input
                            v-for="[key, value] in Array.from(listingQuery())"
                            :key="key"
                            type="hidden"
                            :name="key"
                            :value="value"
                        />
                        <label for="catalog-page-size">{{ text('Per pagina', 'Per page') }}</label>
                        <select
                            id="catalog-page-size"
                            name="per_page"
                            class="form-field w-auto"
                            @change="($event.target as HTMLSelectElement).form?.requestSubmit()"
                        >
                            <option
                                v-for="size in pageSizes"
                                :key="size"
                                :value="size"
                                :selected="size === products.per_page"
                            >
                                {{ size }}
                            </option>
                        </select>
                        <Button v-if="!enhanced" type="submit" variant="secondary">{{
                            text('Applica', 'Apply')
                        }}</Button>
                    </Form>
                </div>
            </div>
            <ul
                v-if="activeFilters.length"
                class="flex flex-wrap items-center gap-2"
                :aria-label="text('Filtri attivi', 'Active filters')"
            >
                <li v-for="filter in activeFilters" :key="filter.label">
                    <a
                        :href="listingUrl(filter.clear)"
                        :aria-label="text(`Rimuovi il filtro ${filter.label}`, `Remove the ${filter.label} filter`)"
                        class="flex min-h-9 items-center gap-1.5 rounded-full border border-brand-600/20 bg-brand-50 py-1 pr-2.5 pl-3.5 text-sm font-medium wrap-anywhere text-brand-800 hover:border-brand-600 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand-600"
                        @click.exact.prevent="choose(filter.clear)"
                    >
                        {{ filter.label }}
                        <Icon name="close" size="sm" />
                    </a>
                </li>
                <li v-if="activeFilters.length > 1">
                    <Link :href="path(basePath)" class="px-1 text-sm font-medium text-brand-800 hover:underline">{{
                        text('Azzera tutti', 'Clear all')
                    }}</Link>
                </li>
            </ul>
            <ProductCards v-if="products.data.length" :cards="products.data" :view="filters.view" :columns="3" />
            <EmptyState
                v-else
                icon="search"
                :title="
                    scope === 'search'
                        ? text('Nessun prodotto corrisponde alla ricerca.', 'No products match your search.')
                        : text('Nessun prodotto disponibile.', 'No products available.')
                "
                :description="
                    activeFilters.length
                        ? text('Prova a togliere qualche filtro.', 'Try removing some filters.')
                        : undefined
                "
            >
                <ButtonLink
                    v-if="activeFilters.length || scope"
                    :href="path(activeFilters.length ? basePath : '/products')"
                    variant="secondary"
                    >{{
                        activeFilters.length
                            ? text('Azzera filtri', 'Clear filters')
                            : text('Vedi tutti i prodotti', 'See all products')
                    }}</ButtonLink
                >
            </EmptyState>
            <CatalogPager
                v-if="products.last_page > 1"
                :page="products"
                :label="text('Pagine del catalogo', 'Catalogue pages')"
                :locale="locale"
                :preserve-scroll="false"
            />
        </div>
    </div>
</template>
