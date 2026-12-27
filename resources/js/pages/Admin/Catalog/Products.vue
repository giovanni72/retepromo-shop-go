<script setup lang="ts">
import FilterForm from '../../../components/admin/FilterForm.vue';
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import messagesIT from '../../../../translations/ui/adminCatalog.json';

import FilterActions from '../../../components/admin/FilterActions.vue';
import ButtonLink from '../../../components/ButtonLink.vue';
import FormCheckbox from '../../../components/FormCheckbox.vue';
import { useAdminPermissions } from '../../../composables/adminPermissions';
import { Head, Link, useForm, usePage } from '@inertiajs/vue3';
import Alert from '../../../components/Alert.vue';
import PageHeader from '../../../components/PageHeader.vue';
import { computed, inject, onUnmounted, reactive, ref, watch } from 'vue';

import Badge from '../../../components/Badge.vue';
import Button from '../../../components/Button.vue';
import DataTable, { type DataTableColumn } from '../../../components/DataTable.vue';
import FormSelect from '../../../components/FormSelect.vue';
import ProductThumbnail from '../../../components/ProductThumbnail.vue';
import Tooltip from '../../../components/Tooltip.vue';
import CatalogPager from '../../../components/catalog/CatalogPager.vue';
import ProductDescriptionPreview from '../../../components/catalog/ProductDescriptionPreview.vue';
import ModelInput from '../../../components/catalog/ModelInput.vue';
import { imageRef, previewUrl } from '../../../types/media';
import { useRegionalDate } from '../../../composables/regionalDate';
import { useStoreMoney } from '../../../composables/storeMoney';
import {
    choiceOptions,
    statuses,
    type CatalogReferences,
    type Choice,
    type Page,
    type Status,
} from '../../../types/catalog';

const tr = useInterfaceLanguage(messagesIT);
type Row = {
    selection?: boolean;
    revision: number;
    id: number;
    image_key: string | null;
    media_id: number | null;
    name: string;
    description: string;
    model: string;
    category: string | null;
    brand: string | null;
    has_options: boolean;
    variant_count: number;
    print_code?: string;
    print_code_name?: string;
    display_price: number | null;
    display_stock: number | null;
    manage_stock: boolean;
    status: Status;
    updated_at: string | null;
};

type Filters = {
    selection: string;
    missing_category: boolean;
    missing_image: boolean;
    depleted: boolean;
    include_description: boolean;
    id: number | null;
    q: string;
    model: string;
    status: string;
    type: string;
    category_id: number;
    brand_id: number;
    print_code_id: number;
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
    references: CatalogReferences & { printCodes?: Choice[] };
    hiddenColumns: string[];
    pageSizes: number[];
}>();
const path = '/admin/catalog/products';
const filters = reactive({ ...props.filters, id: props.filters.id || null });
watch(
    () => props.filters,
    (next, previous) => {
        if (next.per_page !== previous.per_page) filters.per_page = next.per_page;
        else Object.assign(filters, next, { id: next.id || null });
    },
);

const columns: (DataTableColumn<Row> & { sortKey?: string })[] = [
    { key: 'selection', label: tr('Select') },
    { key: 'id', label: 'ID', align: 'right', sortKey: 'id' },
    { key: 'image_key', label: tr('Image'), sortKey: 'image' },
    { key: 'name', label: tr('Product'), sortKey: 'name' },
    { key: 'model', label: tr('Model'), sortKey: 'model' },
    { key: 'has_options', label: tr('Type'), sortKey: 'type' },
    { key: 'category', label: tr('Categorie', 'Categories'), sortKey: 'category' },
    { key: 'brand', label: tr('Brand'), sortKey: 'brand' },
    { key: 'display_price', label: tr('Price'), align: 'right', sortKey: 'price' },
    { key: 'variant_count', label: tr('Variants'), align: 'right', sortKey: 'variants' },
    { key: 'print_code', label: tr('Print code'), align: 'center' },
    { key: 'display_stock', label: tr('Stock'), align: 'right', sortKey: 'stock' },
    { key: 'status', label: tr('Status'), sortKey: 'status' },
    { key: 'updated_at', label: tr('Modified'), sortKey: 'updated_at' },
];
const allowed = useAdminPermissions();
const remoAvailable = inject('remoAvailable', ref(false));
const canWrite = () => allowed('products.bulk');
const availableColumns = computed(() =>
    columns.filter(({ key }) => {
        if (key === 'selection') return canWrite() || remoAvailable.value;
        if (key === 'print_code') return !!props.references.printCodes;
        return true;
    }),
);
const tableColumns = computed<DataTableColumn<Row>[]>(() =>
    availableColumns.value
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
const columnsDialog = ref<HTMLDialogElement | null>(null);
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
    columnPreferences.put(path + '/columns', {
        preserveScroll: true,
        onSuccess: () => columnsDialog.value?.close(),
    });
}
const sorts = [
    { value: 'name', label: tr('Name') },
    { value: 'id', label: 'ID' },
    { value: 'image', label: tr('Image') },
    { value: 'model', label: tr('Model code') },
    { value: 'type', label: tr('Type') },
    { value: 'category', label: tr('Category') },
    { value: 'brand', label: tr('Brand') },
    { value: 'price', label: tr('Price') },
    { value: 'stock', label: tr('Stock') },
    { value: 'variants', label: tr('Variants') },
    { value: 'status', label: tr('Status') },
    { value: 'updated_at', label: tr('Last modified') },
];
const directions = [
    { value: 'asc', label: tr('Ascending') },
    { value: 'desc', label: tr('Descending') },
];
const sizes = props.pageSizes.map((value) => ({ value: String(value), label: String(value) }));
const comparisons = [
    { value: 'gte', label: '≥' },
    { value: 'lte', label: '≤' },
    { value: '', label: tr('Equal') },
    { value: 'gt', label: tr('Major') },
    { value: 'lt', label: tr('Minor') },
];
const types = [
    { value: '', label: tr('All') },
    { value: 'simple', label: tr('Simple') },
    { value: 'variable', label: tr('With variants') },
];
const regionalDate = useRegionalDate();

const selected = inject('remoSelection', ref<number[]>([]));
onUnmounted(() => {
    selected.value = [];
});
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
        batch.clearErrors();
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
const advancedCount = computed(
    () =>
        [filters.model, filters.print_code_id, filters.modified_date, filters.price, filters.stock].filter(Boolean)
            .length,
);
const advancedOpen = ref(advancedCount.value > 0);

const listProps = ['products', 'filters', 'hiddenColumns'];
</script>

<template>
    <Head :title="tr('Products')" />
    <PageHeader
        :title="tr('Products')"
        :description="tr('Shop catalog: search, filter and change products and their variants.')"
    >
        <template #actions>
            <Button variant="secondary" icon="columns" aria-haspopup="dialog" @click="columnsDialog?.showModal()">{{
                tr('Columns')
            }}</Button>
            <Button
                v-if="canWrite()"
                variant="secondary"
                icon="checklist"
                :disabled="batch.processing || !selected.length"
                @click="reviewBatch"
            >
                <span aria-live="polite"
                    >{{ tr('Multiple Actions') }}{{ selected.length ? ` (${selected.length})` : '' }}</span
                >
            </Button>
            <ButtonLink v-if="allowed('products.create')" :href="`${path}/new`" icon="plus">
                {{ tr('New product') }}
            </ButtonLink>
        </template>
    </PageHeader>
    <Alert v-if="batch.errors.products" tone="error">{{ batch.errors.products }}</Alert>
    <FilterForm
        :aria-label="tr('Filters catalogue')"
        class="admin-filters"
        :action="path"
        :only="listProps"
        v-slot="actions"
    >
        <input v-if="filters.depleted" type="hidden" name="depleted" value="true" />
        <input v-if="filters.include_description && filters.q" type="hidden" name="include_description" value="true" />
        <input v-if="filters.missing_image" type="hidden" name="missing_image" :value="filters.missing_image" />
        <input
            v-if="filters.missing_category"
            type="hidden"
            name="missing_category"
            :value="filters.missing_category"
        />
        <input v-if="filters.selection" type="hidden" name="selection" :value="filters.selection" />
        <div
            v-if="
                filters.selection ||
                filters.missing_category ||
                filters.missing_image ||
                filters.depleted ||
                (filters.include_description && filters.q)
            "
            class="flex flex-wrap gap-2"
        >
            <Link
                v-if="filters.depleted"
                :href="path + '?' + filterParams({ ...props.filters, depleted: false })"
                :only="listProps"
                preserve-scroll
                class="rounded-full bg-mare-50 px-3 py-1 text-sm"
                >{{ tr('Esauriti', 'Out of stock') }} ×</Link
            >
            <Link
                v-if="filters.include_description && filters.q"
                :href="path + '?' + filterParams({ ...props.filters, include_description: false })"
                :only="listProps"
                preserve-scroll
                class="rounded-full bg-mare-50 px-3 py-1 text-sm"
                >{{ tr('Includi descrizione', 'Include description') }} ×</Link
            >
            <Link
                v-if="filters.selection"
                :href="path + '?' + filterParams({ ...props.filters, selection: '' })"
                :only="listProps"
                preserve-scroll
                class="rounded-full bg-mare-50 px-3 py-1 text-sm"
            >
                Selezione · {{ filters.selection.split(',').length }} ×
            </Link>
            <Link
                v-if="filters.missing_category"
                :href="path + '?' + filterParams({ ...props.filters, missing_category: false })"
                :only="listProps"
                preserve-scroll
                class="rounded-full bg-mare-50 px-3 py-1 text-sm"
            >
                Senza categoria ×
            </Link>
            <Link
                v-if="filters.missing_image"
                :href="path + '?' + filterParams({ ...props.filters, missing_image: false })"
                :only="listProps"
                preserve-scroll
                class="rounded-full bg-mare-50 px-3 py-1 text-sm"
            >
                Senza immagine ×
            </Link>
        </div>
        <div class="grid grid-cols-2 gap-3 @min-[54rem]:grid-cols-[3fr_6rem_1.2fr_1.5fr_2.7fr] [&>*]:min-w-0">
            <div class="col-span-2 @min-[54rem]:col-span-1">
                <ModelInput
                    v-model="filters.q"
                    id="q"
                    name="q"
                    type="search"
                    :label="tr('Search')"
                    :placeholder="tr('Name, model, SKU or slug')"
                    maxlength="120"
                />
            </div>
            <ModelInput v-model="filters.id" id="id" name="id" type="number" :label="tr('Product ID')" min="1" />
            <FormSelect
                id="status"
                name="status"
                v-model="filters.status"
                :label="tr('Status')"
                :options="[{ value: '', label: tr('Tutti', 'All items') }, ...statuses]"
            />
            <FormSelect id="type" name="type" v-model="filters.type" :label="tr('Type')" :options="types" />
            <FormSelect
                id="category"
                name="category_id"
                :label="tr('Category')"
                :model-value="String(filters.category_id || '')"
                :options="choiceOptions(references.categories, tr('Tutte', 'All'))"
                @update:model-value="filters.category_id = Number($event ?? 0)"
            />
        </div>
        <div
            class="grid grid-cols-2 items-end gap-3 @min-[54rem]:grid-cols-[1.3fr_1fr_8.75rem_6rem_auto] [&>*]:min-w-0"
        >
            <FormSelect
                id="brand"
                name="brand_id"
                :label="tr('Brand')"
                :model-value="String(filters.brand_id || '')"
                :options="choiceOptions(references.brands, tr('Tutti', 'All items'))"
                @update:model-value="filters.brand_id = Number($event ?? 0)"
            />
            <FormSelect id="sort" name="sort" v-model="filters.sort" :label="tr('Sort by')" :options="sorts" />
            <FormSelect
                id="direction"
                name="direction"
                v-model="filters.direction"
                :label="tr('Direction')"
                :options="directions"
            />
            <FormSelect
                id="size"
                name="per_page"
                :label="tr('Per page')"
                :model-value="String(filters.per_page)"
                :options="sizes"
                @update:model-value="filters.per_page = Number($event ?? 20)"
            />
            <FilterActions v-bind="actions" v-model="advancedOpen" :count="advancedCount" />
        </div>
        <div
            v-show="advancedOpen"
            id="advanced-filters"
            class="grid gap-3 border-t border-zinc-200 pt-2.5 @md:grid-cols-2 [@media(scripting:none)]:grid! [&>*]:min-w-0"
            :class="
                references.printCodes
                    ? '@min-[60rem]:grid-cols-[1fr_1.2fr_1fr_1.5fr_1.5fr]'
                    : '@min-[60rem]:grid-cols-[1fr_1fr_1.5fr_1.5fr]'
            "
            @invalid.capture="advancedOpen = true"
        >
            <ModelInput
                v-model="filters.model"
                id="model-filter"
                name="model"
                type="search"
                :label="tr('Only model')"
                maxlength="120"
            />
            <FormSelect
                v-if="references.printCodes"
                id="print-code-filter"
                name="print_code_id"
                :label="tr('Print code')"
                :model-value="String(filters.print_code_id || '')"
                :options="[
                    ...choiceOptions(references.printCodes, tr('Tutti', 'All items')),
                    { value: '-1', label: tr('Senza codice', 'No code') },
                ]"
                @update:model-value="filters.print_code_id = Number($event ?? 0)"
            />
            <ModelInput
                v-model="filters.modified_date"
                id="modified-date"
                name="modified_date"
                type="date"
                :label="tr('Modified the')"
                min="0001-01-01"
                max="9999-12-31"
            />
            <div class="grid grid-cols-2 gap-2">
                <FormSelect
                    id="price-op"
                    name="price_op"
                    v-model="filters.price_op"
                    :label="tr('Price comparison')"
                    :options="comparisons"
                />
                <ModelInput
                    v-model="filters.price"
                    id="price-filter"
                    name="price"
                    :label="tr('Price')"
                    inputmode="decimal"
                    maxlength="13"
                    pattern="[0-9]{1,10}([.,][0-9]{1,2})?"
                    :title="tr('Enter up to 10 full digits and 2 decimals.')"
                />
            </div>
            <div class="grid grid-cols-2 gap-2">
                <FormSelect
                    id="stock-op"
                    name="stock_op"
                    v-model="filters.stock_op"
                    :label="tr('Comparison of lies')"
                    :options="comparisons"
                />
                <ModelInput
                    v-model="filters.stock"
                    id="stock-filter"
                    name="stock"
                    :label="tr('Stock')"
                    inputmode="numeric"
                    maxlength="19"
                    pattern="[0-9]+"
                />
            </div>
        </div>
    </FilterForm>
    <dialog
        ref="columnsDialog"
        aria-labelledby="columns-title"
        class="m-auto max-h-[92dvh] w-[min(94vw,34rem)] overflow-auto rounded-2xl bg-white p-6 shadow-2xl backdrop:bg-zinc-950/50 backdrop:backdrop-blur-sm"
        @cancel.prevent="!columnPreferences.processing && columnsDialog?.close()"
        @close="columnPreferences.resetAndClearErrors()"
    >
        <form class="grid gap-5" @submit.prevent="saveColumns">
            <h2 id="columns-title" class="text-lg font-semibold text-zinc-900">{{ tr('Visible columns') }}</h2>
            <div class="grid grid-cols-2 gap-3 text-sm sm:grid-cols-3">
                <label v-for="column in availableColumns" :key="column.key" class="flex items-center gap-2">
                    <FormCheckbox
                        :checked="!columnPreferences.hidden.includes(column.key)"
                        :disabled="columnPreferences.processing"
                        class="shrink-0"
                        @change="toggleColumn(column.key)"
                    />
                    {{ column.label }}
                </label>
            </div>
            <Alert v-if="columnPreferences.errors.hidden" tone="error">
                {{ columnPreferences.errors.hidden }}
            </Alert>
            <div class="flex justify-end gap-2">
                <Button variant="secondary" :disabled="columnPreferences.processing" @click="columnsDialog?.close()">{{
                    tr('Cancel')
                }}</Button>
                <Button type="submit" :disabled="!columnPreferences.isDirty || columnPreferences.processing">
                    {{ tr('Save columns') }}
                </Button>
            </div>
        </form>
    </dialog>
    <CatalogPager :only="listProps" compact :page="products" :label="tr('Page produced above table')" />
    <DataTable
        :sort-only="listProps"
        :columns="tableColumns"
        :rows="products.data"
        row-key="id"
        :caption="tr('Prodotti del catalogo', 'Catalogue products')"
        :empty="tr('No product matches the filters.')"
    >
        <template #header-selection>
            <FormCheckbox
                :checked="allSelected"
                :indeterminate="selected.length > 0 && !allSelected"
                :disabled="!products.data.length"
                :aria-label="tr('Select all products of this page')"
                :title="tr('Select all products of this page')"
                @change="toggleAll"
            />
        </template>
        <template #cell-selection="{ row }">
            <FormCheckbox v-model="selected" :value="row.id" :aria-label="tr('Seleziona', 'Select') + ' ' + row.name" />
        </template>
        <template #cell-image_key="{ row }">
            <ProductThumbnail large :src="previewUrl(imageRef(row.media_id, row.image_key))" :name="row.name" />
        </template>
        <template #cell-name="{ row }">
            <Link :href="`${path}/${row.id}`" class="font-semibold text-mare-800 hover:underline">{{ row.name }}</Link>
            <ProductDescriptionPreview v-if="row.description" :description="row.description" :name="row.name" />
        </template>
        <template #cell-has_options="{ row }">{{ row.has_options ? tr('With variants') : tr('Simple') }}</template>
        <template #cell-category="{ row }">{{ row.category ?? '—' }}</template>
        <template #cell-brand="{ row }">{{ row.brand ?? '—' }}</template>
        <template #cell-display_price="{ row }"
            ><span class="whitespace-nowrap">{{
                row.display_price == null ? '—' : `${row.has_options ? tr('From ') : ''}${money(row.display_price)}`
            }}</span></template
        >
        <template #cell-variant_count="{ row }">
            <Link
                v-if="row.has_options"
                :href="`${path}/${row.id}?section=variants`"
                :aria-label="tr('Varianti di :a', 'Variants of :a', { a: row.name })"
                class="font-semibold text-mare-800 hover:underline"
                >{{ row.variant_count }}</Link
            >
            <span v-else>—</span>
        </template>
        <template #header-print_code>{{ tr('Print code [2]') }}</template>
        <template #cell-print_code="{ row }">
            <Tooltip
                v-if="row.print_code && row.print_code_name"
                v-slot="{ describedBy }"
                :text="row.print_code_name"
                floating
            >
                <span
                    tabindex="0"
                    :aria-describedby="describedBy"
                    class="cursor-help rounded-sm underline decoration-zinc-400 decoration-dotted underline-offset-4 focus-visible:outline-2 focus-visible:outline-mare-600"
                    >{{ row.print_code }}</span
                >
            </Tooltip>
            <span v-else>{{ row.print_code ?? '—' }}</span>
        </template>
        <template #cell-display_stock="{ row }">{{
            row.manage_stock ? (row.display_stock ?? '—') : tr('Not managed')
        }}</template>
        <template #cell-status="{ row }"
            ><Badge :variant="row.status === 'published' ? 'cielo' : 'sabbia'">{{
                row.status === 'published' ? tr('Published') : tr('Draft')
            }}</Badge></template
        >
        <template #cell-updated_at="{ row }">
            <time v-if="row.updated_at" :datetime="row.updated_at" class="whitespace-pre tabular-nums">{{
                regionalDate(row.updated_at).replace(' ', '\n')
            }}</time>
            <span v-else>—</span>
        </template>
        <template #actions="{ row }">
            <Link
                :href="`${path}/${row.id}`"
                :aria-label="tr('Apri :a', 'Open :a', { a: row.name })"
                class="font-semibold text-mare-800 hover:underline"
            >
                {{ tr('Open') }}
            </Link>
        </template>
    </DataTable>
    <CatalogPager :only="listProps" compact :page="products" :label="tr('Product page')" />
</template>
