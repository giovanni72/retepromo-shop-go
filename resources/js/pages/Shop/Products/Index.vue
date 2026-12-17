<script setup lang="ts">
import CatalogPager from '../../../components/catalog/CatalogPager.vue';
import CatalogImage from '../../../components/catalog/CatalogImage.vue';
import { Form, Link, router } from '@inertiajs/vue3';
import { computed, onMounted, onUnmounted, ref } from 'vue';
import Button from '../../../components/Button.vue';
import FormSelect from '../../../components/FormSelect.vue';
import ModelInput from '../../../components/catalog/ModelInput.vue';
import Icon from '../../../components/Icon.vue';
import ProductCards from '../../../components/catalog/ProductCards.vue';
import StorePageHead from '../../../components/catalog/StorePageHead.vue';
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
const children = computed(() =>
    props.categories.filter((item) =>
        props.scope === 'category' ? item.parent_slug === props.selectedCategory?.slug : item.depth === 0,
    ),
);
const hasFilters = computed(() =>
    Boolean(
        (props.scope !== 'search' && props.filters.q) ||
        (props.scope !== 'category' && props.filters.category) ||
        (props.scope !== 'brand' && props.filters.brand) ||
        props.filters.available ||
        props.filters.color,
    ),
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
const taxonomyOptions = (items: TaxonomyChoice[], empty: string, selected: string) => [
    { value: '', label: empty },
    ...(selected && !items.some((item) => item.slug === selected)
        ? [{ value: selected, label: text('Selezione non disponibile', 'Unavailable selection') }]
        : []),
    ...items.map((item) => ({ value: item.slug, label: '— '.repeat(item.depth) + item.name })),
];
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
            class="h-12 w-20 object-scale-down"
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
    <details
        v-if="children.length && (scope === '' || scope === 'category')"
        class="rounded-xl border border-zinc-200 bg-white px-4 py-3"
    >
        <summary class="cursor-pointer text-sm font-semibold text-zinc-900">
            {{
                scope === 'category'
                    ? text('Sottocategorie', 'Subcategories')
                    : text('Sfoglia le categorie', 'Browse categories')
            }}
        </summary>
        <ul class="mt-3 flex flex-wrap gap-x-6 gap-y-3">
            <li v-for="item in children" :key="item.slug">
                <Link
                    :href="path('/catalog/' + item.slug)"
                    class="text-sm font-medium text-brand-800 hover:underline"
                    >{{ item.name }}</Link
                >
            </li>
        </ul>
    </details>
    <div class="grid items-start gap-6 lg:grid-cols-[16rem_minmax(0,1fr)]">
        <form
            class="grid grid-cols-2 items-end gap-3 rounded-xl border border-zinc-200 bg-white p-4 sm:grid-cols-4 lg:grid-cols-1 lg:items-stretch"
            :aria-label="text('Filtri del catalogo', 'Catalogue filters')"
            method="get"
            :action="path('/search')"
            @submit.prevent="apply(true)"
        >
            <h2 class="col-span-full text-sm font-semibold tracking-wide text-zinc-900 uppercase">
                {{ text('Filtra', 'Filter') }}
            </h2>
            <input v-if="filters.view === 'list'" name="view" type="hidden" value="list" />
            <input v-if="filters.color" name="color" type="hidden" :value="filters.color" />
            <input v-if="scope === 'category'" name="category" type="hidden" :value="filters.category" />
            <template v-if="scope === 'brand'">
                <input name="brand" type="hidden" :value="filters.brand" />
                <input name="scope" type="hidden" value="brand" />
            </template>
            <div class="col-span-2 lg:col-span-1">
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
                    name="q"
                    type="search"
                    maxlength="120"
                />
            </div>
            <FormSelect
                v-if="scope !== 'category'"
                id="catalog-category"
                v-model="filters.category"
                @update:model-value="apply()"
                name="category"
                :label="text('Categoria', 'Category')"
                :options="taxonomyOptions(categories, text('Tutte', 'All'), filters.category)"
            />
            <FormSelect
                v-if="scope !== 'brand'"
                id="catalog-brand"
                v-model="filters.brand"
                @update:model-value="apply()"
                name="brand"
                :label="text('Marchio', 'Brand')"
                :options="taxonomyOptions(brands, text('Tutti', 'All'), filters.brand)"
            />
            <input type="hidden" name="per_page" :value="products.per_page" />
            <Button v-if="!enhanced" type="submit">{{ text('Filtra', 'Filter') }}</Button>
            <label class="flex items-center gap-2 text-sm"
                ><input
                    v-model="filters.available"
                    @change="apply()"
                    type="checkbox"
                    name="available"
                    value="true"
                    class="accent-brand-800"
                />
                {{ text('Solo disponibili', 'In stock only') }}</label
            >
            <Link
                v-if="hasFilters"
                :href="path(basePath)"
                class="w-fit text-sm font-medium text-brand-800 hover:underline"
                >{{ text('Azzera filtri', 'Clear filters') }}</Link
            >
            <section
                v-if="colors.length"
                class="col-span-full grid gap-2 border-t border-zinc-100 pt-3"
                :aria-labelledby="'catalog-colors'"
            >
                <h3 id="catalog-colors" class="text-sm font-semibold text-zinc-900">{{ text('Colore', 'Colour') }}</h3>
                <ul class="flex flex-wrap gap-1.5">
                    <li v-for="family in colors" :key="family">
                        <a
                            :href="listingUrl({ color: filters.color === family ? '' : family })"
                            @click.exact.prevent="selectColor(filters.color === family ? '' : family)"
                            :title="familyName(family)"
                            :aria-label="familyName(family)"
                            :aria-current="filters.color === family ? 'true' : undefined"
                            class="grid size-9 place-items-center rounded-full border-2 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand-800"
                            :class="
                                filters.color === family
                                    ? 'border-zinc-900'
                                    : 'border-transparent hover:border-zinc-300'
                            "
                        >
                            <span
                                aria-hidden="true"
                                class="size-6 rounded-full ring-1 ring-zinc-900/15 ring-inset"
                                :style="{ background: families[family]?.background }"
                            />
                        </a>
                    </li>
                </ul>
                <p v-if="filters.color" class="text-sm text-zinc-700">
                    {{ familyName(filters.color) }} ·
                    <a
                        :href="listingUrl({ color: '' })"
                        @click.exact.prevent="selectColor('')"
                        class="font-medium text-brand-800 hover:underline"
                        >{{ text('Tutti i colori', 'All colours') }}</a
                    >
                </p>
            </section>
        </form>
        <div class="grid min-w-0 content-start gap-4">
            <div v-if="products.total" class="flex flex-wrap items-center justify-between gap-3">
                <p class="text-sm text-zinc-600" role="status">
                    {{ products.from }}–{{ products.to }} {{ text('di', 'of') }} {{ products.total }}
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
                                    ? 'bg-zinc-900 text-white'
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
                            class="h-10 rounded-lg border border-zinc-200 bg-white px-2"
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
                        <noscript><button type="submit">{{ text('Applica', 'Apply') }}</button></noscript>
                    </Form>
                </div>
            </div>
            <ProductCards v-if="products.data.length" :cards="products.data" :view="filters.view" :columns="3" />
            <p v-else>
                {{
                    scope === 'search'
                        ? text('Nessun prodotto corrisponde alla ricerca.', 'No products match your search.')
                        : text('Nessun prodotto disponibile.', 'No products available.')
                }}
            </p>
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
