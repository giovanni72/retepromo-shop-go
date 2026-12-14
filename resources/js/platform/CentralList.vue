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
    status: p.Status || 'published',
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
const selection = ref<number[]>([]);
const action = ref('category'),
    value = ref(''),
    error = ref(''),
    busy = ref(false);
async function publish() {
    if (
        busy.value ||
        !window.confirm('Pubblicare una revisione per ' + selection.value.length + ' prodotti del catalogo centrale?')
    )
        return;
    busy.value = true;
    error.value = '';
    try {
        const res = await fetch('/catalog', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json', 'X-Platform-Confirm': 'publish' },
            body: JSON.stringify({
                Supplier: f.supplier,
                Revision: c.Revision,
                Bulk: { IDs: selection.value, Field: action.value, Value: value.value },
            }),
        });
        if (!res.ok) throw Error();
        router.reload();
    } catch {
        error.value = 'Nessuna modifica confermata. Verifica valore e revisione.';
    } finally {
        busy.value = false;
    }
}
const central = {
    batch: c.Editable
        ? (ids: number[]) => {
              selection.value = [...ids];
              value.value = '';
              window.scrollTo(0, 0);
          }
        : undefined,
    save,
    url,
    detail: (id: number) => url(filters, f.page, id),
    reset: catalogURL({ supplier: f.supplier }),
};
function chooseBrand(value: string) {
    const [supplier, id] = value.split('|');
    router.visit(catalogURL({ supplier, brand: Number(id) }));
}
</script>
<template>
    <div v-if="selection.length" class="surface-frame grid gap-3 p-5">
        <strong>Modifica di {{ selection.length }} prodotti · Revisione {{ c.Revision }}</strong>
        <p class="max-h-28 overflow-auto">
            {{
                data
                    .filter((p) => selection.includes(p.id))
                    .map((p) => p.model)
                    .join(', ')
            }}
        </p>
        <select aria-label="Operazione" class="form-field" v-model="action" @change="value = ''">
            <option value="category">Categoria</option>
            <option value="brand">Marchio</option>
            <option value="attribute">Aggiungi specifica</option>
            <option value="list">Listino base</option>
            <option value="cost">Costo base</option>
            <option value="draft">Ritira dal catalogo</option>
            <option value="published">Pubblica</option>
        </select>
        <select v-if="action === 'brand'" aria-label="Marchio" class="form-field" v-model="value">
            <option v-for="b in c.Brands" :key="b.id" :value="String(b.id)">{{ b.name }}</option>
        </select>
        <input
            v-else-if="!['draft', 'published'].includes(action)"
            class="form-field"
            aria-label="Nuovo valore"
            v-model="value"
        />
        <p v-if="action === 'draft'">I negozi perderanno la disponibilità alla prossima sincronizzazione.</p>
        <p role="alert">{{ error }}</p>
        <div class="flex gap-4">
            <button class="font-semibold text-brand-800" :disabled="busy" @click="publish">Pubblica revisione</button
            ><button @click="selection = []">Annulla</button>
        </div>
    </div>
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
                    >Marchio<select
                        class="form-field"
                        :value="f.supplier + '|' + f.brand"
                        @change="chooseBrand(($event.target as HTMLSelectElement).value)"
                    >
                        <option :value="f.supplier + '|0'">Seleziona marchio</option>
                        <option v-for="b in c.Directory" :key="b.Supplier + b.ID" :value="b.Supplier + '|' + b.ID">
                            {{ b.Name }}
                        </option>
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
