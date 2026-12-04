<script setup lang="ts">
import { useAdminPermissions } from '../../../composables/adminPermissions';
import { Head, Link, router, setLayoutProps, useForm, usePage } from '@inertiajs/vue3';
import { computed, reactive, ref, watch } from 'vue';

import Badge from '../../../components/Badge.vue';
import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import DataTable, { type DataTableColumn } from '../../../components/DataTable.vue';
import FormSelect from '../../../components/FormSelect.vue';
import Icon from '../../../components/Icon.vue';
import CatalogPager from '../../../components/catalog/CatalogPager.vue';
import ModelInput from '../../../components/catalog/ModelInput.vue';
import { imageRef, previewUrl } from '../../../types/media';
import { useRegionalDate } from '../../../composables/regionalDate';
import { useStoreMoney } from '../../../composables/storeMoney';
import { choiceOptions, statuses, type CatalogReferences, type Page, type Status } from '../../../types/catalog';

type Row = {
    selection?: boolean;
    revision: number;
    id: number;
    image_key: string | null;
    media_id: number | null;
    name: string;
    model: string;
    category: string | null;
    brand: string | null;
    has_options: boolean;
    variant_count: number;
    display_price: number | null;
    display_stock: number | null;
    manage_stock: boolean;
    status: Status;
    updated_at: string;
};

type Filters = {
    id: number | null;
    q: string;
    model: string;
    status: string;
    type: string;
    category_id: number;
    brand_id: number;
    price: string;
    price_op: string;
    stock: string;
    stock_op: string;
    modified_date: string;
    sort: string;
    direction: string;
    per_page: number;
};

const { money } = useStoreMoney();
const page = usePage();

const props = defineProps<{
    products: Page<Row>;
    filters: Filters;
    references: CatalogReferences;
    hiddenColumns: string[];
    pageSizes: number[];
}>();
setLayoutProps({ title: 'Prodotti' });
const path = '/admin/catalog/products';
const filters = reactive({ ...props.filters, id: props.filters.id || null });
watch(
    () => props.filters,
    (next) => Object.assign(filters, next, { id: next.id || null }),
);

const columns: (DataTableColumn<Row> & { sortKey?: string })[] = [
    { key: 'selection', label: 'Seleziona' },
    { key: 'id', label: 'ID', align: 'right', sortKey: 'id' },
    { key: 'image_key', label: 'Immagine', sortKey: 'image' },
    { key: 'name', label: 'Prodotto', sortKey: 'name' },
    { key: 'model', label: 'Modello', sortKey: 'model' },
    { key: 'has_options', label: 'Tipo', sortKey: 'type' },
    { key: 'category', label: 'Categoria', sortKey: 'category' },
    { key: 'brand', label: 'Marchio', sortKey: 'brand' },
    { key: 'display_price', label: 'Prezzo', align: 'right', sortKey: 'price' },
    { key: 'variant_count', label: 'Varianti', align: 'right', sortKey: 'variants' },
    { key: 'display_stock', label: 'Giacenza', align: 'right', sortKey: 'stock' },
    { key: 'status', label: 'Stato', sortKey: 'status' },
    { key: 'updated_at', label: 'Modificato', sortKey: 'updated_at' },
];
const tableColumns = computed<DataTableColumn<Row>[]>(() =>
    columns
        .filter((column) => !props.hiddenColumns.includes(column.key))
        .map((column) => {
            if (!column.sortKey) return column;
            const active = props.filters.sort === column.sortKey;
            const ascending = props.filters.direction === 'asc';
            const query = filterParams({
                ...props.filters,
                sort: column.sortKey,
                direction: active && ascending ? 'desc' : 'asc',
            });
            return {
                ...column,
                sort: {
                    href: path + '?' + query,
                    direction: active ? (ascending ? 'ascending' : 'descending') : undefined,
                },
            };
        }),
);
const columnPreferences = useForm({ hidden: [...props.hiddenColumns] });
watch(
    () => props.hiddenColumns,
    (hidden) => {
        columnPreferences.defaults('hidden', [...hidden]).reset();
    },
);
function toggleColumn(column: string) {
    const hidden = columnPreferences.hidden;
    columnPreferences.hidden = hidden.includes(column) ? hidden.filter((key) => key !== column) : [...hidden, column];
    columnPreferences.clearErrors();
}
function saveColumns() {
    columnPreferences.put(path + '/columns', { preserveScroll: true });
}
const sorts = [
    { value: 'name', label: 'Nome' },
    { value: 'id', label: 'ID' },
    { value: 'image', label: 'Immagine' },
    { value: 'model', label: 'Codice modello' },
    { value: 'type', label: 'Tipo' },
    { value: 'category', label: 'Categoria' },
    { value: 'brand', label: 'Marchio' },
    { value: 'price', label: 'Prezzo' },
    { value: 'stock', label: 'Giacenza' },
    { value: 'variants', label: 'Varianti' },
    { value: 'status', label: 'Stato' },
    { value: 'updated_at', label: 'Ultima modifica' },
];
const directions = [
    { value: 'asc', label: 'Crescente' },
    { value: 'desc', label: 'Decrescente' },
];
const sizes = props.pageSizes.map((value) => ({ value: String(value), label: String(value) }));
const comparisons = [
    { value: '', label: 'Uguale' },
    { value: 'gt', label: 'Maggiore' },
    { value: 'lt', label: 'Minore' },
];
const types = [
    { value: '', label: 'Tutti' },
    { value: 'simple', label: 'Semplice' },
    { value: 'variable', label: 'Con varianti' },
];
const regionalDate = useRegionalDate();

const selected = ref<number[]>([]);
const batch = useForm({
    products: [] as { id: number; revision: number }[],
    return_to: '',
});
const allSelected = computed(
    () => props.products.data.length > 0 && selected.value.length === props.products.data.length,
);
watch(
    () => props.products,
    () => {
        selected.value = [];
    },
);
function toggleAll() {
    selected.value = allSelected.value ? [] : props.products.data.map((row) => row.id);
}
function reviewBatch() {
    batch.products = props.products.data
        .filter((row) => selected.value.includes(row.id))
        .map(({ id, revision }) => ({ id, revision }));
    batch.return_to = page.url;
    batch.post(path + '/bulk');
}

function filterParams(values: Filters) {
    return new URLSearchParams(
        Object.entries(values)
            .filter(([, value]) => value)
            .map(([key, value]) => [key, String(value)]),
    );
}
function search() {
    router.get(path + '?' + filterParams(filters), {}, { preserveScroll: true });
}
const advancedOpen = ref(Boolean(filters.model || filters.price || filters.stock || filters.modified_date));
const allowed = useAdminPermissions();
const canWrite = () => allowed('products.write');
</script>

<template>
    <Head title="Prodotti" />
    <div class="flex flex-wrap items-center justify-between gap-3">
        <div class="flex flex-wrap gap-4 text-sm font-medium text-brand-800">
            <Link v-if="canWrite()" href="/admin/catalog/products/import" class="hover:underline"
                >Importa prodotti</Link
            >
            <Link href="/admin/catalog/options" class="hover:underline">Opzioni e valori</Link>
            <Link v-if="allowed('categories.read')" href="/admin/catalog/categories" class="hover:underline"
                >Categorie</Link
            >
            <Link v-if="allowed('brands.read')" href="/admin/catalog/brands" class="hover:underline">Marchi</Link>
        </div>
        <Link
            v-if="canWrite()"
            :href="`${path}/new`"
            class="inline-flex min-h-11 items-center gap-2 rounded-lg bg-mare-600 px-4 font-semibold text-white hover:bg-mare-800"
        >
            <Icon name="plus" /> Nuovo prodotto
        </Link>
    </div>
    <Card title="Filtri catalogo">
        <form class="grid grid-cols-2 gap-3 xl:grid-cols-4" @submit.prevent="search">
            <div class="col-span-2 xl:col-span-1">
                <ModelInput
                    v-model="filters.q"
                    id="q"
                    type="search"
                    label="Cerca"
                    placeholder="Nome, modello, SKU o slug"
                    maxlength="120"
                />
            </div>
            <ModelInput v-model="filters.id" id="id" type="number" label="ID prodotto" min="1" />
            <FormSelect
                id="status"
                v-model="filters.status"
                label="Stato"
                :options="[{ value: '', label: 'Tutti' }, ...statuses]"
            />
            <FormSelect id="type" v-model="filters.type" label="Tipo" :options="types" />
            <FormSelect
                id="category"
                label="Categoria"
                :model-value="String(filters.category_id || '')"
                :options="choiceOptions(references.categories, 'Tutte')"
                @update:model-value="filters.category_id = Number($event ?? 0)"
            />
            <FormSelect
                id="brand"
                label="Marchio"
                :model-value="String(filters.brand_id || '')"
                :options="choiceOptions(references.brands, 'Tutti')"
                @update:model-value="filters.brand_id = Number($event ?? 0)"
            />
            <FormSelect id="sort" v-model="filters.sort" label="Ordina per" :options="sorts" />
            <div class="col-span-2 grid grid-cols-[minmax(0,1.3fr)_minmax(0,1fr)] gap-3 xl:col-span-1">
                <FormSelect id="direction" v-model="filters.direction" label="Direzione" :options="directions" />
                <FormSelect
                    id="size"
                    label="Per pagina"
                    :model-value="String(filters.per_page)"
                    :options="sizes"
                    @update:model-value="filters.per_page = Number($event ?? 20)"
                />
            </div>
            <details class="col-span-2 rounded-lg border border-zinc-200 p-3 xl:col-span-4" :open="advancedOpen">
                <summary class="cursor-pointer text-sm font-semibold text-zinc-800">Altri filtri</summary>
                <div class="mt-4 grid gap-3 md:grid-cols-2 2xl:grid-cols-4">
                    <ModelInput
                        v-model="filters.model"
                        id="model-filter"
                        type="search"
                        label="Solo modello"
                        maxlength="120"
                    />
                    <ModelInput
                        v-model="filters.modified_date"
                        id="modified-date"
                        type="date"
                        label="Modificato il"
                        min="0001-01-01"
                        max="9999-12-31"
                    />
                    <div class="grid grid-cols-2 gap-2">
                        <FormSelect
                            id="price-op"
                            v-model="filters.price_op"
                            label="Confronto prezzo"
                            :options="comparisons"
                        />
                        <ModelInput
                            v-model="filters.price"
                            id="price-filter"
                            label="Prezzo"
                            inputmode="decimal"
                            maxlength="13"
                            pattern="[0-9]+([.,][0-9]{1,2})?"
                        />
                    </div>
                    <div class="grid grid-cols-2 gap-2">
                        <FormSelect
                            id="stock-op"
                            v-model="filters.stock_op"
                            label="Confronto giacenza"
                            :options="comparisons"
                        />
                        <ModelInput
                            v-model="filters.stock"
                            id="stock-filter"
                            label="Giacenza"
                            inputmode="numeric"
                            maxlength="19"
                            pattern="[0-9]+"
                        />
                    </div>
                </div>
            </details>
            <div class="col-span-2 flex items-center gap-4 xl:col-span-4">
                <Button type="submit">Applica filtri</Button>
                <Link :href="path" class="text-sm font-semibold text-brand-800 hover:underline">Azzera filtri</Link>
            </div>
        </form>
    </Card>
    <Card v-if="canWrite() && products.data.length" title="Azioni sulla selezione">
        <form class="flex flex-wrap items-center justify-between gap-3" @submit.prevent="reviewBatch">
            <div class="flex flex-wrap items-center gap-3">
                <label class="flex items-center gap-2 text-sm"
                    ><input type="checkbox" class="accent-brand-800" :checked="allSelected" @change="toggleAll" />
                    Seleziona questa pagina</label
                >
                <span class="text-sm" aria-live="polite">{{ selected.length }} selezionati</span>
            </div>
            <Button type="submit" :disabled="batch.processing || !selected.length">Azioni multiple</Button>
            <p v-if="batch.errors.products" role="alert" class="w-full text-sm text-red-700">
                {{ batch.errors.products }}
            </p>
        </form>
    </Card>
    <details class="rounded-xl border border-zinc-200 bg-white px-4 py-3">
        <summary class="cursor-pointer text-sm font-semibold text-zinc-800">Colonne della tabella</summary>
        <form class="mt-4 grid gap-3" @submit.prevent="saveColumns">
            <div class="grid grid-cols-2 gap-3 text-sm sm:grid-cols-3 lg:grid-cols-5">
                <label v-for="column in columns" :key="column.key" class="flex items-center gap-2">
                    <input
                        type="checkbox"
                        :checked="!columnPreferences.hidden.includes(column.key)"
                        :disabled="columnPreferences.processing"
                        class="shrink-0 accent-brand-800"
                        @change="toggleColumn(column.key)"
                    />
                    {{ column.label }}
                </label>
            </div>
            <p v-if="columnPreferences.errors.hidden" role="alert" class="text-sm text-red-700">
                {{ columnPreferences.errors.hidden }}
            </p>
            <Button
                type="submit"
                class="justify-self-start"
                :disabled="!columnPreferences.isDirty || columnPreferences.processing"
            >
                Salva colonne
            </Button>
        </form>
    </details>
    <DataTable
        :columns="tableColumns"
        :rows="products.data"
        row-key="id"
        caption="Prodotti del catalogo"
        empty="Nessun prodotto corrisponde ai filtri."
    >
        <template #cell-selection="{ row }">
            <input
                v-model="selected"
                type="checkbox"
                :value="row.id"
                :aria-label="'Seleziona ' + row.name"
                class="size-4 accent-brand-800"
            />
        </template>
        <template #cell-image_key="{ row }">
            <div
                class="grid size-10 shrink-0 place-items-center overflow-hidden rounded-md border border-zinc-200 bg-zinc-50 text-zinc-400"
            >
                <img
                    v-if="row.media_id || row.image_key"
                    :src="previewUrl(imageRef(row.media_id, row.image_key))"
                    alt=""
                    loading="lazy"
                    class="size-full object-cover"
                />
                <Icon v-else name="box" />
            </div>
        </template>
        <template #cell-name="{ row }">
            <Link :href="`${path}/${row.id}`" class="font-semibold text-brand-800 hover:underline">{{ row.name }}</Link>
        </template>
        <template #cell-has_options="{ row }">{{ row.has_options ? 'Con varianti' : 'Semplice' }}</template>
        <template #cell-category="{ row }">{{ row.category ?? '—' }}</template>
        <template #cell-brand="{ row }">{{ row.brand ?? '—' }}</template>
        <template #cell-display_price="{ row }"
            ><span class="whitespace-nowrap">{{
                row.display_price == null ? '—' : `${row.has_options ? 'Da ' : ''}${money(row.display_price)}`
            }}</span></template
        >
        <template #cell-variant_count="{ row }">
            <Link
                v-if="row.has_options"
                :href="`${path}/${row.id}/variants`"
                :aria-label="`Varianti di ${row.name}`"
                class="font-semibold text-brand-800 hover:underline"
                >{{ row.variant_count }}</Link
            >
            <span v-else>—</span>
        </template>
        <template #cell-display_stock="{ row }">{{
            row.manage_stock ? (row.display_stock ?? '—') : 'Non gestita'
        }}</template>
        <template #cell-status="{ row }"
            ><Badge :variant="row.status === 'published' ? 'cielo' : 'sabbia'">{{
                row.status === 'published' ? 'Pubblicato' : 'Bozza'
            }}</Badge></template
        >
        <template #cell-updated_at="{ row }">{{ regionalDate(row.updated_at) }}</template>
        <template #actions="{ row }">
            <Link
                :href="`${path}/${row.id}`"
                :aria-label="`Apri ${row.name}`"
                class="font-semibold text-brand-800 hover:underline"
            >
                Apri
            </Link>
        </template>
    </DataTable>
    <CatalogPager :page="products" label="Paginazione prodotti" />
</template>
