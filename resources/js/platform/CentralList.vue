<script setup lang="ts">
import { ref } from 'vue';
import { Link, router } from '@inertiajs/vue3';
import ProductList from '../components/catalog/ProductList.vue';
import type { Filters, Row } from '../components/catalog/productList';
import { catalogURL, imageURL, money, type Catalog } from './types';
const { catalog: c } = defineProps<{ catalog: Catalog }>();
const f = c.Filters;
const a = new URLSearchParams(location.search);
const get = (key: string) => a.get(key) || '';
const filters: Filters = {
    q: f.q,
    id: Number(get('product')) || null,
    brand_id: f.brand,
    category_id: c.Categories.indexOf(f.category) + 1,
    model: get('model'),
    price: get('price'),
    stock: get('stock'),
    price_op: get('price_op'),
    stock_op: get('stock_op'),
    modified_date: get('modified_date'),
    status: get('status'),
    type: get('type'),
    sort: get('sort') || 'id',
    direction: get('direction') || 'asc',
    per_page: Number(get('per_page')) || 25,
};
const url = ({ id, brand_id, category_id, ...rest }: Filters, page = 1, detail = 0) =>
    catalogURL({
        ...rest,
        supplier: f.supplier,
        product: id || 0,
        brand: brand_id,
        category: c.Categories[category_id - 1] || '',
        page,
        id: detail,
    });
const references = {
    brands: c.Brands.map((b) => ({ ...b, active: true })),
    categories: c.Categories.map((name, i) => ({ id: i + 1, name, active: true })),
    taxClasses: [],
};
const data: Row[] = c.Products.map((p) => ({
    id: p.ID,
    revision: c.Revision,
    name: p.Name,
    model: p.Model,
    category: p.Category,
    brand: p.Brand,
    image_key: p.Thumbnail ? imageURL(c.Revision, p.ID, p.Thumbnail) : '',
    media_id: null,
    has_options: !!p.VariantCount,
    variant_count: p.VariantCount,
    display_price: null,
    costLabel: money(p.Cost, p.Currency),
    listLabel: money(p.List, p.Currency),
    shops: p.Shops.length,
    display_stock: p.Stock,
    manage_stock: true,
    status: 'published',
    updated_at: p.Modified,
}));
const size = filters.per_page;
const products = {
    data,
    current_page: f.page,
    last_page: Math.ceil(c.Total / size),
    per_page: size,
    total: c.Total,
    from: (f.page - 1) * size + 1,
    to: Math.min(f.page * size, c.Total),
    prev_page_url: f.page > 1 ? url(filters, f.page - 1) : null,
    next_page_url: c.More ? url(filters, f.page + 1) : null,
};
const key = 'platform.product.columns';
const hidden = ref<string[]>([]);
try {
    const saved = JSON.parse(localStorage.getItem(key) || '[]');
    if (Array.isArray(saved)) hidden.value = saved;
} catch {}
function save(value: string[]) {
    hidden.value = value;
    localStorage.setItem(key, JSON.stringify(value));
}
const central = {
    save,
    url,
    detail: (id: number) => url(filters, f.page, id),
    reset: catalogURL({ supplier: f.supplier }),
};
</script>
<template>
    <ProductList
        :central="central"
        :filters="filters"
        :products="products"
        :references="references"
        :hidden-columns="hidden"
        :page-sizes="[25, 50, 100, 500]"
    >
        <template #toolbar
            ><div class="flex flex-wrap items-center justify-between gap-3">
                <label class="grid gap-1 font-medium"
                    >Fornitore<select
                        class="form-field"
                        :value="f.supplier"
                        @change="router.visit(catalogURL({ supplier: ($event.target as HTMLSelectElement).value }))"
                    >
                        <option v-for="pub in c.Publications" :key="pub.Supplier">{{ pub.Supplier }}</option>
                    </select></label
                >
                <Link
                    v-if="c.Editable"
                    class="rounded-lg bg-brand-800 px-4 py-2 font-semibold text-white"
                    :href="catalogURL({ supplier: f.supplier, view: 'new' })"
                    >Nuovo prodotto</Link
                ><span>{{ c.Total }} prodotti · Revisione {{ c.Revision }}</span>
            </div>
            <p v-if="c.Unavailable.length">Associazioni incomplete per {{ c.Unavailable.join(', ') }}</p></template
        >
    </ProductList>
</template>
