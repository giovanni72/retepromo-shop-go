<script setup lang="ts">
import CatalogImage from '../../../components/catalog/CatalogImage.vue';
import { Form, Link } from '@inertiajs/vue3';
import { computed, ref, watch } from 'vue';
import Button from '../../../components/Button.vue';
import FormSelect from '../../../components/FormSelect.vue';
import ModelInput from '../../../components/catalog/ModelInput.vue';
import Icon from '../../../components/Icon.vue';
import ProductCards from '../../../components/catalog/ProductCards.vue';
import StorePageHead from '../../../components/catalog/StorePageHead.vue';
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
    selectedBrand: PublicBrand | null;
    selectedCategory: PublicTaxonomy | null;
    pageSizes: number[];
    publicOrigin: string;
    basePath: string;
    scope: '' | 'brand' | 'category' | 'search';
}>();
const filters = ref({ ...props.filters });
const perPage = ref(String(props.products.per_page));
watch(
    () => props.filters,
    (value) => {
        filters.value = { ...value };
        perPage.value = String(props.products.per_page);
    },
);
const { path, text } = useStoreLanguage();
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
        props.filters.available,
    ),
);
function viewUrl(view: 'grid' | 'list') {
    const query = new URLSearchParams();
    if (props.scope !== 'search' && props.filters.q) query.set('q', props.filters.q);
    if (props.scope !== 'category' && props.filters.category) query.set('category', props.filters.category);
    if (props.scope !== 'brand' && props.filters.brand) query.set('brand', props.filters.brand);
    if (props.filters.available) query.set('available', 'true');
    query.set('view', view);
    return path(props.basePath) + '?' + query;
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
    <Form
        class="grid grid-cols-2 items-end gap-3 rounded-xl border border-zinc-200 bg-white p-4"
        :class="
            scope === 'category' || scope === 'brand'
                ? 'lg:grid-cols-[1.4fr_1fr_9rem_auto]'
                : 'lg:grid-cols-[1.4fr_1fr_1fr_9rem_auto]'
        "
        method="get"
        :action="path('/search')"
        :options="{ preserveScroll: true }"
    >
        <input v-if="filters.view === 'list'" name="view" type="hidden" value="list" />
        <input v-if="scope === 'category'" name="category" type="hidden" :value="filters.category" />
        <template v-if="scope === 'brand'">
            <input name="brand" type="hidden" :value="filters.brand" />
            <input name="scope" type="hidden" value="brand" />
        </template>
        <div class="col-span-2 lg:col-span-1">
            <ModelInput
                id="catalog-search"
                v-model="filters.q"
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
            name="category"
            :label="text('Categoria', 'Category')"
            :options="taxonomyOptions(categories, text('Tutte', 'All'), filters.category)"
        />
        <FormSelect
            v-if="scope !== 'brand'"
            id="catalog-brand"
            v-model="filters.brand"
            name="brand"
            :label="text('Marchio', 'Brand')"
            :options="taxonomyOptions(brands, text('Tutti', 'All'), filters.brand)"
        />
        <FormSelect
            id="catalog-page-size"
            v-model="perPage"
            name="per_page"
            :label="text('Per pagina', 'Per page')"
            :options="pageSizes.map((size) => ({ value: String(size), label: String(size) }))"
        />
        <Button type="submit">{{ text('Filtra', 'Filter') }}</Button>
        <label class="flex items-center gap-2 text-sm"
            ><input
                v-model="filters.available"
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
    </Form>
    <div v-if="products.total" class="flex flex-wrap items-center justify-between gap-3">
        <p class="text-sm text-zinc-600" role="status">
            {{ products.from }}–{{ products.to }} {{ text('di', 'of') }} {{ products.total }}
        </p>
        <nav
            class="flex rounded-lg border border-zinc-200 bg-white p-0.5"
            :aria-label="text('Visualizzazione dei prodotti', 'Product view')"
        >
            <Link
                v-for="option in views"
                :key="option.value"
                :href="viewUrl(option.value)"
                preserve-scroll
                class="flex min-h-9 items-center gap-1.5 rounded-md px-3 text-sm font-semibold"
                :class="filters.view === option.value ? 'bg-zinc-900 text-white' : 'text-zinc-700 hover:bg-zinc-100'"
                :aria-current="filters.view === option.value ? 'true' : undefined"
            >
                <Icon :name="option.icon" size="sm" />{{ text(option.label[0], option.label[1]) }}
            </Link>
        </nav>
    </div>
    <ProductCards v-if="products.data.length" :cards="products.data" :view="filters.view" :columns="3" />
    <p v-else>
        {{
            scope === 'search'
                ? text('Nessun prodotto corrisponde alla ricerca.', 'No products match your search.')
                : text('Nessun prodotto disponibile.', 'No products available.')
        }}
    </p>
    <nav
        v-if="products.last_page > 1"
        :aria-label="text('Pagine del catalogo', 'Catalogue pages')"
        class="flex items-center gap-4"
    >
        <Link v-if="products.prev_page_url" :href="products.prev_page_url">{{ text('Precedente', 'Previous') }}</Link>
        {{ text('Pagina', 'Page') }} {{ products.current_page }} {{ text('di', 'of') }} {{ products.last_page }}
        <Link v-if="products.next_page_url" :href="products.next_page_url">{{ text('Successiva', 'Next') }}</Link>
    </nav>
</template>
