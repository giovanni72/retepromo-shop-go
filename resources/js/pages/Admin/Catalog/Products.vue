<script setup lang="ts">
import { Head, Link, router, setLayoutProps } from '@inertiajs/vue3';
import { reactive, watch } from 'vue';

import Badge from '../../../components/Badge.vue';
import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import DataTable, { type DataTableColumn } from '../../../components/DataTable.vue';
import FormSelect from '../../../components/FormSelect.vue';
import Icon from '../../../components/Icon.vue';
import CatalogPager from '../../../components/catalog/CatalogPager.vue';
import ModelInput from '../../../components/catalog/ModelInput.vue';
import { imageRef, previewUrl } from '../../../types/media';
import { choiceOptions, money, statuses, type CatalogReferences, type Page, type Status } from '../../../types/catalog';

type Row = {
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
    status: string;
    type: string;
    category_id: number;
    brand_id: number;
    sort: string;
    direction: string;
    per_page: number;
};

const props = defineProps<{ products: Page<Row>; filters: Filters; references: CatalogReferences }>();
setLayoutProps({ title: 'Prodotti' });
const path = '/admin/catalog/products';
const filters = reactive({ ...props.filters, id: props.filters.id || null });
watch(
    () => props.filters,
    (next) => Object.assign(filters, next, { id: next.id || null }),
);

const columns: DataTableColumn<Row>[] = [
    { key: 'id', label: 'ID', align: 'right' },
    { key: 'name', label: 'Prodotto' },
    { key: 'has_options', label: 'Tipo' },
    { key: 'category', label: 'Categoria' },
    { key: 'brand', label: 'Marchio' },
    { key: 'display_price', label: 'Prezzo', align: 'right' },
    { key: 'variant_count', label: 'Varianti', align: 'right' },
    { key: 'display_stock', label: 'Giacenza', align: 'right' },
    { key: 'status', label: 'Stato' },
    { key: 'updated_at', label: 'Modificato' },
];
const sorts = [
    { value: 'name', label: 'Nome' },
    { value: 'id', label: 'ID' },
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
const sizes = [25, 50, 100].map((value) => ({ value: String(value), label: String(value) }));
const types = [
    { value: '', label: 'Tutti' },
    { value: 'simple', label: 'Semplice' },
    { value: 'variable', label: 'Con varianti' },
];
const date = new Intl.DateTimeFormat('it-IT', { dateStyle: 'short', timeZone: 'Europe/Rome' });

function search() {
    router.get(path, Object.fromEntries(Object.entries(filters).filter(([, value]) => value)), {
        preserveScroll: true,
    });
}
</script>

<template>
    <Head title="Prodotti" />
    <div class="flex flex-wrap items-center justify-between gap-3">
        <div class="flex flex-wrap gap-4 text-sm font-medium text-brand-800">
            <Link href="/admin/catalog/options" class="hover:underline">Opzioni e valori</Link>
            <Link href="/admin/catalog/references" class="hover:underline">Categorie, marchi e IVA</Link>
        </div>
        <Link
            :href="`${path}/new`"
            class="inline-flex min-h-11 items-center gap-2 rounded-lg bg-mare-700 px-4 font-semibold text-white hover:bg-mare-800"
        >
            <Icon name="plus" /> Nuovo prodotto
        </Link>
    </div>
    <Card title="Filtri catalogo">
        <form class="grid gap-3 sm:grid-cols-2 xl:grid-cols-4" @submit.prevent="search">
            <ModelInput
                v-model="filters.q"
                id="q"
                type="search"
                label="Cerca"
                placeholder="Nome, modello o SKU"
                maxlength="120"
            />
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
            <div class="grid grid-cols-2 gap-3">
                <FormSelect id="direction" v-model="filters.direction" label="Direzione" :options="directions" />
                <FormSelect
                    id="size"
                    label="Per pagina"
                    :model-value="String(filters.per_page)"
                    :options="sizes"
                    @update:model-value="filters.per_page = Number($event ?? 25)"
                />
            </div>
            <div class="flex items-center gap-4 sm:col-span-2 xl:col-span-4">
                <Button type="submit">Applica filtri</Button>
                <Link :href="path" class="text-sm font-semibold text-brand-800 hover:underline">Azzera filtri</Link>
            </div>
        </form>
    </Card>
    <DataTable
        :columns="columns"
        :rows="products.data"
        row-key="id"
        caption="Prodotti del catalogo"
        empty="Nessun prodotto corrisponde ai filtri."
    >
        <template #cell-name="{ row }">
            <div class="flex min-w-48 items-center gap-3">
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
                <div>
                    <Link :href="`${path}/${row.id}`" class="font-semibold text-brand-800 hover:underline">{{
                        row.name
                    }}</Link>
                    <p class="text-xs text-zinc-600">{{ row.model }}</p>
                </div>
            </div>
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
        <template #cell-updated_at="{ row }">{{ date.format(new Date(row.updated_at)) }}</template>
    </DataTable>
    <CatalogPager :page="products" label="Paginazione prodotti" />
</template>
