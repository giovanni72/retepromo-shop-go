<script setup lang="ts">
import { Head, Link, router, setLayoutProps, useForm } from '@inertiajs/vue3';
import { computed, ref } from 'vue';
import { useAdminPermissions } from '../../../composables/adminPermissions';
import SupplierPrices, { type PriceRule, type Proposal } from '../../../components/SupplierPrices.vue';
import Card from '../../../components/Card.vue';
import { useAdminLanguage } from '../../../composables/adminLanguage';

type Product = {
    id: number;
    model: string;
    name: string;
    brand: string;
    cost: string;
    currency: string;
    variants: { id: number; sku: string; color: string; size: string }[];
};
const props = defineProps<{
    priceVersion: number;
    priceRules: PriceRule[];
    proposals: Proposal[] | null;
    supplier: { auto_prices: boolean; automatic: boolean; version: number };
    offers:
        | {
              original_id: number;
              product_version: number;
              product_id: number | null;
              enabled: boolean;
              excluded: number[];
          }[]
        | null;
    filters: { supplier: string; brand: number; category: string; q: string; page: number };
    catalog: {
        suppliers: string[];
        brands: { id: number; name: string }[];
        categories: string[];
        revision: number;
        items: Product[];
        more: boolean;
    };
}>();
const { t } = useAdminLanguage();
const can = useAdminPermissions();
const action = useForm({
    supplier: props.filters.supplier,
    version: props.supplier.version,
    original: 0,
    product: 0,
    product_version: 0,
    field: '',
    confirm: false,
});
const fields = computed(() => [
    ['name', t('Nome', 'Name')],
    ['description', t('Descrizione', 'Description')],
    ['seo_title', 'SEO · ' + t('Titolo', 'Title')],
    ['seo_description', 'SEO · ' + t('Descrizione', 'Description')],
    ['category_id', t('Categoria', 'Category')],
    ['brand_id', t('Marchio', 'Brand')],
    ...(can('media.write') ? [['image', t('Immagine', 'Image')]] : []),
]);
function offer(id: number) {
    return props.offers?.find((o) => o.original_id === id);
}
function editLink(id: number, field: string) {
    const row = offer(id);
    if (!row?.product_id) return;
    const message =
        field === 'detach'
            ? t(
                  'Copiare i contenuti nel negozio e scollegare il prodotto? Tornerà in bozza con codici locali.',
                  'Copy content into the store and detach this product? It will become a draft with local codes.',
              )
            : t(
                  'Ripristinare il campo selezionato? La personalizzazione verrà rimossa.',
                  'Reset this field? The local override will be removed.',
              );
    if (!window.confirm(message)) return;
    action.product = row.product_id;
    action.product_version = row.product_version;
    action.original = id;
    action.field = field;
    action.confirm = true;
    action.put(url, { preserveState: 'errors' });
}
const title = t('Catalogo fornitori', 'Supplier catalog');
setLayoutProps({ title });
const url = '/admin/catalog/suppliers';
const filters = useForm({ ...props.filters });
const selection = useForm({
    supplier: props.filters.supplier,
    revision: props.catalog.revision,
    version: props.supplier.version,
    automatic: props.supplier.automatic,
    confirm: false,
    changes: props.catalog.items.map((item) => {
        const offer = props.offers?.find((row) => row.original_id === item.id);
        return {
            id: item.id,
            enabled: offer?.enabled ?? props.supplier.automatic,
            excluded: offer?.excluded ?? ([] as number[]),
        };
    }),
});
const preview = ref(false);
const enabled = computed(() => selection.changes.filter((row) => row.enabled).length);
function save() {
    selection.confirm = true;
    selection.put(url, {
        preserveState: 'errors',
        onError: () => {
            preview.value = false;
            selection.confirm = false;
        },
    });
}
function search() {
    filters.page = 1;
    filters.get(url, { preserveState: false });
}
function changeSupplier() {
    filters.brand = 0;
    filters.category = '';
    filters.q = '';
    search();
}
function changeMode() {
    preview.value = false;
    for (const row of selection.changes) {
        if (!props.offers?.some((offer) => offer.original_id === row.id)) row.enabled = selection.automatic;
    }
}
function toggle(index: number, id: number) {
    const row = selection.changes[index];
    row.excluded = row.excluded.includes(id) ? row.excluded.filter((x) => x !== id) : [...row.excluded, id];
}
function move(step: number) {
    router.get(url, { ...props.filters, page: props.filters.page + step });
}
</script>
<template>
    <Head :title="title" />
    <div class="grid gap-5">
        <div class="flex flex-wrap items-center justify-between gap-3">
            <p class="text-sm text-zinc-600">
                {{
                    t(
                        'I costi netti del fornitore sono riservati al negozio.',
                        'Net supplier costs are private to the store.',
                    )
                }}
            </p>
            <Link href="/admin/catalog/products/new" class="text-sm font-semibold text-brand-800 hover:underline">{{
                t('Crea un prodotto proprio', 'Create your own product')
            }}</Link>
        </div>
        <Card :title="t('Assortimento disponibile', 'Available range')">
            <form class="grid gap-3 text-sm sm:grid-cols-2 xl:grid-cols-5" @submit.prevent="search">
                <label class="grid gap-1"
                    >{{ t('Fornitore', 'Supplier') }}
                    <select
                        v-model="filters.supplier"
                        class="rounded-lg border border-zinc-300 p-2"
                        @change="changeSupplier"
                    >
                        <option v-for="name in catalog.suppliers" :key="name" :value="name">{{ name }}</option>
                    </select>
                </label>
                <label class="grid gap-1"
                    >{{ t('Marchio', 'Brand') }}
                    <select v-model="filters.brand" class="rounded-lg border border-zinc-300 p-2">
                        <option :value="0">{{ t('Tutti', 'All') }}</option>
                        <option v-for="brand in catalog.brands" :key="brand.id" :value="brand.id">
                            {{ brand.name }}
                        </option>
                    </select>
                </label>
                <label class="grid gap-1"
                    >{{ t('Categoria', 'Category') }}
                    <select v-model="filters.category" class="rounded-lg border border-zinc-300 p-2">
                        <option value="">{{ t('Tutte', 'All') }}</option>
                        <option v-for="name in catalog.categories" :key="name" :value="name">{{ name }}</option>
                    </select>
                </label>
                <label class="grid gap-1"
                    >{{ t('Nome o modello', 'Name or model') }}
                    <input
                        v-model="filters.q"
                        type="search"
                        maxlength="100"
                        class="min-w-0 rounded-lg border border-zinc-300 p-2"
                    />
                </label>
                <button
                    :disabled="filters.processing"
                    class="self-end rounded-lg bg-brand-800 px-4 py-2 font-semibold text-white"
                >
                    {{ t('Cerca', 'Search') }}
                </button>
            </form>
            <div
                v-if="catalog.revision"
                class="mt-5 flex flex-wrap items-center gap-4 rounded-lg bg-zinc-50 p-4 text-sm"
            >
                <label class="flex items-center gap-2"
                    ><input v-model="selection.automatic" type="checkbox" @change="changeMode" />{{
                        t('Catalogo completo con novità automatiche', 'Full catalog including new arrivals')
                    }}</label
                >
                <button
                    type="button"
                    class="font-semibold text-brand-800"
                    @click="
                        selection.changes.forEach((item) => (item.enabled = true));
                        preview = false;
                    "
                >
                    {{ t('Seleziona pagina', 'Select page') }}
                </button>
                <button
                    type="button"
                    class="font-semibold text-brand-800"
                    @click="
                        selection.changes.forEach((item) => (item.enabled = false));
                        preview = false;
                    "
                >
                    {{ t('Escludi pagina', 'Exclude page') }}
                </button>
            </div>
            <ul class="mt-5 divide-y divide-zinc-200" @change="preview = false">
                <li v-for="(product, index) in catalog.items" :key="product.id" class="py-4 text-sm">
                    <div class="flex flex-wrap items-start justify-between gap-3">
                        <div>
                            <label class="flex items-center gap-2 font-semibold"
                                ><input type="checkbox" v-model="selection.changes[index].enabled" />{{
                                    product.name
                                }}</label
                            >
                            <p class="text-zinc-500">{{ product.brand }} · {{ product.model }}</p>
                        </div>
                        <p class="font-medium tabular-nums">{{ product.cost }} {{ product.currency }}</p>
                    </div>
                    <details v-if="offer(product.id)?.product_id" class="mt-2 text-sm">
                        <summary class="cursor-pointer text-brand-800">
                            {{ t('Scheda del negozio', 'Store details') }}
                        </summary>
                        <div class="mt-2 flex flex-wrap items-center gap-3">
                            <Link
                                :href="'/admin/catalog/products/' + offer(product.id)?.product_id"
                                class="font-semibold text-brand-800"
                                >{{ t('Personalizza', 'Customize') }}</Link
                            >
                            <span>{{ t('Ripristina', 'Reset') }}</span>
                            <button
                                v-for="[field, label] in fields"
                                :key="field"
                                class="underline"
                                :disabled="action.processing"
                                @click="editLink(product.id, field)"
                            >
                                {{ label }}
                            </button>
                            <button
                                v-if="can('media.write')"
                                class="text-red-700"
                                :disabled="action.processing"
                                @click="editLink(product.id, 'detach')"
                            >
                                {{ t('Scollega e copia', 'Detach and copy') }}
                            </button>
                        </div>
                    </details>
                    <details v-if="product.variants.length" class="mt-2">
                        <summary class="cursor-pointer text-brand-800">
                            {{ t('Varianti', 'Variants') }} ({{ product.variants.length }})
                        </summary>
                        <ul class="mt-2 grid gap-2 sm:grid-cols-2">
                            <li v-for="variant in product.variants" :key="variant.id">
                                <label class="flex items-center gap-2"
                                    ><input
                                        type="checkbox"
                                        :checked="!selection.changes[index].excluded.includes(variant.id)"
                                        :disabled="!selection.changes[index].enabled"
                                        @change="toggle(index, variant.id)"
                                    />{{ variant.sku }} · {{ variant.color }} {{ variant.size }}</label
                                >
                            </li>
                        </ul>
                    </details>
                </li>
            </ul>
            <p v-if="!catalog.items.length" class="py-5 text-sm text-zinc-500">
                {{ t('Nessun prodotto disponibile con questi filtri.', 'No products match these filters.') }}
            </p>
            <div class="flex items-center justify-between gap-3 text-sm">
                <button class="text-brand-800 disabled:text-zinc-400" :disabled="filters.page <= 1" @click="move(-1)">
                    {{ t('Precedente', 'Previous') }}
                </button>
                <span>{{ t('Pagina', 'Page') }} {{ filters.page }}</span>
                <button class="text-brand-800 disabled:text-zinc-400" :disabled="!catalog.more" @click="move(1)">
                    {{ t('Successiva', 'Next') }}
                </button>
            </div>
        </Card>
        <SupplierPrices
            v-if="catalog.revision"
            :supplier="props.filters.supplier"
            :version="priceVersion"
            :rules="priceRules"
            :automatic="supplier.auto_prices"
            :proposals="proposals ?? []"
        />
        <Card v-if="catalog.revision" :title="t('Assortimento del negozio', 'Store selection')">
            <p v-for="error in action.errors" :key="error" class="text-sm text-red-700">{{ error }}</p>
            <p v-for="error in selection.errors" :key="error" class="text-sm text-red-700">{{ error }}</p>
            <div v-if="preview" class="mb-4 grid gap-2 text-sm">
                <strong
                    >{{ filters.supplier }} · {{ enabled }} / {{ catalog.items.length }}
                    {{ t('prodotti selezionati su questa pagina', 'products selected on this page') }}</strong
                >
                <p>
                    {{
                        selection.automatic
                            ? t(
                                  'Le novità del fornitore verranno aggiunte automaticamente. Restano valide le esclusioni.',
                                  'New products will be added automatically. Exclusions remain in effect.',
                              )
                            : t(
                                  'Le novità restano escluse finché non le selezioni.',
                                  'New products remain excluded until selected.',
                              )
                    }}
                </p>
                <p>
                    {{
                        t(
                            'I nuovi articoli entrano in bozza. Quelli esclusi vengono tolti dalla vendita.',
                            'New items start as drafts. Excluded products are removed from sale.',
                        )
                    }}
                </p>
                <ul>
                    <li v-for="(row, index) in selection.changes" :key="row.id">
                        {{ catalog.items[index].name }} ·
                        {{ row.enabled ? t('Selezionato', 'Selected') : t('Escluso', 'Excluded') }}
                        <span v-if="row.enabled && row.excluded.length"
                            >· {{ t('Varianti escluse', 'Excluded variants') }} {{ row.excluded.length }}</span
                        >
                    </li>
                </ul>
            </div>
            <button
                v-if="!preview"
                class="rounded-lg bg-brand-800 px-4 py-2 text-sm font-semibold text-white"
                @click="preview = true"
            >
                {{ t('Anteprima modifiche', 'Preview changes') }}
            </button>
            <div v-else class="flex items-center gap-4 text-sm">
                <button
                    :disabled="selection.processing"
                    class="rounded-lg bg-brand-800 px-4 py-2 font-semibold text-white"
                    @click="save"
                >
                    {{ t('Conferma e salva', 'Confirm and save') }}</button
                ><button @click="preview = false">{{ t('Annulla', 'Cancel') }}</button>
            </div>
        </Card>
    </div>
</template>
