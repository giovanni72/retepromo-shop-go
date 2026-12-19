<script setup lang="ts">
import Alert from '../../../components/Alert.vue';
import FormSwitch from '../../../components/FormSwitch.vue';
import FormCheckbox from '../../../components/FormCheckbox.vue';
import { Head, Link, router, useForm, usePage } from '@inertiajs/vue3';
import ButtonLink from '../../../components/ButtonLink.vue';
import PageHeader from '../../../components/PageHeader.vue';
import { computed, onMounted, reactive, ref } from 'vue';

import Badge from '../../../components/Badge.vue';
import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import DataTable, { type DataTableColumn } from '../../../components/DataTable.vue';
import FormSelect from '../../../components/FormSelect.vue';
import CatalogPager from '../../../components/catalog/CatalogPager.vue';
import ModelInput from '../../../components/catalog/ModelInput.vue';
import ImageField from '../../../components/media/ImageField.vue';
import NativeImagePicker from '../../../components/media/NativeImagePicker.vue';
import { useAdminPermissions } from '../../../composables/adminPermissions';
import { useStoreMoney } from '../../../composables/storeMoney';
import { moneyInput, type CatalogOption, type Page, type Product, type Variant } from '../../../types/catalog';
import { imageRef, previewUrl } from '../../../types/media';

type VariantInputs = {
    sku: string;
    value_ids: number[];
    price: string;
    special_price: string;
    stock: number | null;
    active: boolean;
    image_key: string | null;
    revision: number | null;
    product_stock_revision: number | null;
    currency: string;
    price_mode: string;
    image_search?: string;
};
type Filters = { q: string; sku: string; combination: string; status: string; per_page: number; page: number };

const { money } = useStoreMoney();
const props = defineProps<{
    product: Product;
    priceMode: string;
    currency: string;
    axes: CatalogOption[];
    variants?: Page<Variant>;
    filters: Filters;
    pageSizes: number[];
    csrfToken: string;
    editor?: boolean;
    variant?: Variant | null;
    draft?: VariantInputs;
    editorIssues?: Record<string, string[]>;
    stale?: boolean;
    imageCandidates?: { id: number; name: string }[];
}>();
const page = usePage();
const title = props.editor ? (props.variant ? 'Modifica variante' : 'Nuova variante') : 'Varianti prodotto';
const productUrl = '/admin/catalog/products/' + props.product.id;
const path = productUrl + '/variants';
const filters = reactive({ ...props.filters });
const enhanced = ref(false);
onMounted(() => {
    enhanced.value = true;
});
const statusOptions = [
    { value: '', label: 'Tutti' },
    { value: 'active', label: 'Attive' },
    { value: 'inactive', label: 'Disattivate' },
];
const columns: DataTableColumn<Variant>[] = [
    { key: 'value_ids', label: 'Combinazione' },
    { key: 'image_key', label: 'Immagine' },
    { key: 'sku', label: 'SKU' },
    { key: 'price_cents', label: 'Prezzo', align: 'right' },
    { key: 'stock', label: 'Giacenza', align: 'right' },
    { key: 'active', label: 'Stato' },
];
const editing = ref<number | null>(props.variant?.id ?? null);
const showEditor = ref(!!props.editor);
const canAdd = computed(() => props.axes.length > 0 && props.axes.every((axis) => axis.values?.length));
const blankVariant = (): VariantInputs => ({
    sku: '',
    value_ids: props.axes.map(() => 0),
    price: moneyInput(props.product.price_cents),
    special_price: '',
    stock: 0,
    active: true,
    image_key: '',
    revision: 0,
    product_stock_revision: props.product.stock_revision,
    currency: props.currency,
    price_mode: props.priceMode,
});
function variantData(variant?: Variant | null): VariantInputs {
    const data = blankVariant();
    if (!variant) return data;
    return {
        ...data,
        sku: variant.sku,
        stock: variant.stock,
        active: variant.active,
        revision: variant.revision,
        value_ids: [...variant.value_ids],
        price: moneyInput(variant.price_cents),
        special_price: variant.special_cents ? moneyInput(variant.special_cents) : '',
        image_key: imageRef(variant.media_id, variant.image_key),
    };
}
const initial = props.draft
    ? { ...props.draft, value_ids: props.axes.map((_, index) => props.draft?.value_ids?.[index] ?? 0) }
    : variantData(props.variant);
const allowed = useAdminPermissions();
const form = useForm({ ...initial, image_key: initial.image_key ?? '' }).transform(({ special_price, ...data }) => ({
    ...data,
    ...(allowed('products.promotions') && props.product.promotion_mode === 'variant' ? { special_price } : {}),
}));
const deletion = useForm({ confirm: false, revision: props.variant?.revision ?? 0 });
const errors = computed(() => ({
    ...Object.fromEntries(Object.entries(props.editorIssues ?? {}).map(([field, messages]) => [field, messages[0]])),
    ...form.errors,
}));
const deletionIssue = computed(() => deletion.errors.confirm || page.props.errors.confirm);
const revisionIssue = computed(() => errors.value.revision || errors.value.currency || errors.value.price_mode);
const variantURL = computed(() => (editing.value ? path + '/' + editing.value : path));
const editorURL = computed(() => path + '/' + (editing.value ?? 'new'));

function withFilters(url: string) {
    const query = new URLSearchParams();
    const { page: currentPage, ...applied } = props.filters;
    for (const [key, value] of Object.entries(applied)) {
        if (value) query.set(key, String(value));
    }
    if (currentPage > 1) query.set('page', String(currentPage));
    return query.size ? url + '?' + query : url;
}
function applyFilters() {
    router.get(path, { ...filters, page: undefined }, { preserveScroll: true });
}

function label(variant: Variant) {
    return props.axes
        .map((axis, i) => axis.values?.find((value) => value.id === variant.value_ids[i])?.name)
        .filter(Boolean)
        .join(' / ');
}
function rowImage(variant: Variant) {
    return imageRef(variant.media_id, variant.image_key) || imageRef(props.product.media_id, props.product.image_key);
}
function open(variant?: Variant) {
    form.clearErrors();
    Object.assign(form, variantData(variant));
    deletion.confirm = false;
    deletion.clearErrors();
    editing.value = variant?.id ?? null;
    deletion.revision = variant?.revision ?? 0;
    form.defaults();
    showEditor.value = true;
}

function save() {
    if (props.stale) return;
    const options = { onSuccess: () => (showEditor.value = false), preserveScroll: true };
    if (editing.value) form.put(withFilters(variantURL.value), options);
    else form.post(withFilters(path), options);
}
function remove() {
    if (props.stale) return;
    deletion.delete(withFilters(variantURL.value), {
        preserveScroll: true,
        onSuccess: () => (showEditor.value = false),
    });
}

const canWrite = () => allowed('products.write');
</script>

<template>
    <Head :title="title + ' · ' + product.name" />
    <PageHeader
        :title="product.name"
        :back-href="editor ? withFilters(path) : productUrl + '?section=variants'"
        :back-label="editor ? 'Varianti' : 'Scheda prodotto'"
        :description="`${title} · ${product.model}`"
    >
        <template #badges>
            <Badge :variant="product.status === 'published' ? 'cielo' : 'sabbia'" dot>
                {{ product.status === 'published' ? 'Pubblicato' : 'Bozza' }}
            </Badge>
        </template>
        <template v-if="!editor && canWrite() && allowed('variants.create') && canAdd" #actions>
            <Button v-if="enhanced" icon="plus" @click="open()">Nuova variante</Button>
            <ButtonLink v-else :href="withFilters(path + '/new')" icon="plus">Nuova variante</ButtonLink>
        </template>
    </PageHeader>
    <p v-if="!axes.length" class="text-sm text-zinc-700">
        Assegna almeno un’opzione nella scheda prodotto per creare delle varianti.
    </p>
    <p v-else-if="!canAdd" class="text-sm text-zinc-700">
        Aggiungi almeno un valore a ogni opzione assegnata.
        <Link href="/admin/catalog/options" class="font-semibold text-mare-800 hover:underline">Vai alle opzioni</Link>
    </p>
    <Card
        v-if="showEditor && (canAdd || editing || draft)"
        :title="editing ? 'Modifica variante' : 'Nuova variante'"
        icon="box"
    >
        <form :action="withFilters(variantURL)" method="post" class="flex flex-col gap-4" @submit.prevent="save">
            <input v-if="editing" type="hidden" name="_method" value="PUT" />
            <input type="hidden" name="_token" :value="csrfToken" />
            <input type="hidden" name="native" value="true" />
            <input type="hidden" name="revision" :value="form.revision" />
            <input type="hidden" name="product_stock_revision" :value="form.product_stock_revision" />
            <input type="hidden" name="currency" :value="form.currency" />
            <input type="hidden" name="price_mode" :value="form.price_mode" />
            <input type="hidden" name="image_key" :value="form.image_key" />
            <button v-if="!enhanced && canWrite()" type="submit" class="hidden" :disabled="stale">
                Salva variante
            </button>
            <Alert v-if="revisionIssue" tone="error">
                {{ revisionIssue }}
                <Link v-if="stale" :href="withFilters(editorURL)" class="w-fit font-semibold text-mare-800 underline">
                    Riapri la scheda variante
                </Link>
            </Alert>
            <fieldset :disabled="stale || !canWrite()" class="grid gap-4">
                <div class="grid gap-3 lg:grid-cols-3">
                    <FormSelect
                        v-for="(axis, index) in axes"
                        :id="'value-' + index"
                        :name="'value_ids[' + index + ']'"
                        :key="axis.id"
                        :label="axis.name"
                        :model-value="String(form.value_ids[index] || '')"
                        :options="[
                            { value: '', label: 'Seleziona' },
                            ...(axis.values ?? []).map((value) => ({ value: String(value.id), label: value.name })),
                        ]"
                        required
                        @update:model-value="form.value_ids[index] = Number($event ?? 0)"
                    />
                </div>
                <Alert v-if="errors.value_ids" tone="error">{{ errors.value_ids }}</Alert>
                <div class="grid gap-3 md:grid-cols-3">
                    <ModelInput
                        v-model="form.sku"
                        id="sku"
                        name="sku"
                        label="SKU"
                        maxlength="64"
                        :error="errors.sku"
                        required
                    />
                    <ModelInput
                        v-model="form.price"
                        id="price"
                        name="price"
                        :label="
                            (form.price_mode === 'inclusive'
                                ? 'Prezzo unitario IVA inclusa'
                                : 'Prezzo unitario IVA esclusa') +
                            ' (' +
                            form.currency +
                            ')'
                        "
                        inputmode="decimal"
                        :error="errors.price"
                        required
                    />
                    <ModelInput
                        v-if="allowed('products.promotions') && product.promotion_mode === 'variant'"
                        v-model="form.special_price"
                        name="special_price"
                        id="special_price"
                        label="Prezzo speciale"
                        inputmode="decimal"
                        :error="errors.special_price"
                    />
                    <ModelInput
                        v-if="product.manage_stock"
                        v-model="form.stock"
                        id="stock"
                        name="stock"
                        label="Giacenza"
                        type="number"
                        min="0"
                        max="999999"
                        :error="errors.stock"
                        required
                    />
                    <p v-else class="self-end text-sm text-zinc-700">Giacenza non gestita</p>
                </div>
                <ImageField
                    v-model="form.image_key"
                    label="Immagine variante"
                    :preview-only="!enhanced || !canWrite()"
                    :error="errors.image_key"
                />
                <p v-if="!form.image_key" class="text-sm text-zinc-600">
                    La variante usa l’immagine principale del prodotto in vetrina.
                </p>
                <Button
                    v-if="!enhanced && form.image_key && canWrite()"
                    class="justify-self-start"
                    variant="secondary"
                    type="submit"
                    name="editor_action"
                    value="image-clear"
                    formnovalidate
                >
                    Rimuovi immagine variante
                </Button>
                <NativeImagePicker
                    v-if="!enhanced && canWrite() && allowed('media.read')"
                    :search="draft?.image_search"
                    :candidates="imageCandidates"
                    :primary="form.image_key"
                />
                <FormSwitch v-model="form.active" name="active" value="true" label="Variante attiva" />
            </fieldset>
            <div class="flex items-center gap-4">
                <Button
                    v-if="canWrite()"
                    type="submit"
                    :disabled="stale || (!editing && !canAdd) || form.processing || deletion.processing"
                >
                    Salva variante
                </Button>
                <Button v-if="!editor" variant="text" @click="showEditor = false">Chiudi</Button>
            </div>
        </form>
        <form
            v-if="editing && canWrite() && allowed('variants.delete')"
            :action="withFilters(variantURL)"
            method="post"
            class="mt-3 flex flex-wrap items-center gap-4 border-t border-zinc-200 pt-4"
            @submit.prevent="remove"
        >
            <input type="hidden" name="_method" value="DELETE" />
            <input type="hidden" name="_token" :value="csrfToken" />
            <input type="hidden" name="revision" :value="stale ? '' : deletion.revision" />
            <label class="flex w-fit items-center gap-2 text-sm">
                <FormCheckbox v-model="deletion.confirm" name="confirm" value="true" required danger />
                Confermo l’eliminazione della variante
            </label>
            <Button
                type="submit"
                variant="secondary"
                :disabled="stale || (enhanced && !deletion.confirm) || form.processing || deletion.processing"
            >
                Elimina variante
            </Button>
            <Alert v-if="deletionIssue" tone="error">{{ deletionIssue }}</Alert>
        </form>
    </Card>
    <template v-if="variants && !editor">
        <form
            v-if="axes.length"
            :action="path"
            method="get"
            role="search"
            aria-label="Filtra varianti"
            class="flex flex-wrap items-end gap-3"
            @submit.prevent="applyFilters"
        >
            <ModelInput
                v-if="filters.q"
                v-model="filters.q"
                id="q"
                name="q"
                type="search"
                label="Cerca SKU o valore"
                maxlength="120"
            />
            <ModelInput
                v-model="filters.sku"
                id="variant-sku"
                name="sku"
                type="search"
                label="Cerca SKU"
                maxlength="120"
            />
            <ModelInput
                v-model="filters.combination"
                id="combination"
                name="combination"
                type="search"
                label="Cerca combinazione"
                maxlength="120"
            />
            <FormSelect id="status" v-model="filters.status" name="status" label="Stato" :options="statusOptions" />
            <FormSelect
                id="per-page"
                name="per_page"
                label="Varianti per pagina"
                :model-value="String(filters.per_page)"
                :options="pageSizes.map((size) => ({ value: String(size), label: String(size) }))"
                @update:model-value="filters.per_page = Number($event)"
            />
            <Button type="submit">Filtra</Button>
            <Link
                v-if="filters.sku || filters.combination || filters.status || filters.q"
                :href="path"
                class="text-sm font-semibold text-mare-800 hover:underline"
                >Azzera filtri</Link
            >
        </form>
        <DataTable
            :columns="columns"
            :rows="variants.data"
            row-key="id"
            caption="Varianti del prodotto"
            empty="Nessuna variante da mostrare."
        >
            <template #cell-image_key="{ row }">
                <img
                    v-if="rowImage(row)"
                    :src="previewUrl(rowImage(row))"
                    alt=""
                    loading="lazy"
                    class="size-10 rounded border border-zinc-200 object-contain"
                />
                <span v-else class="text-zinc-500">—</span>
            </template>
            <template #cell-value_ids="{ row }"><span class="font-medium">{{ label(row) }}</span></template>
            <template #cell-price_cents="{ row }">{{ money(row.price_cents) }}</template>
            <template #cell-stock="{ row }">{{ product.manage_stock ? row.stock : 'Non gestita' }}</template>
            <template #cell-active="{ row }">
                <Badge :variant="row.active ? 'cielo' : 'sabbia'">{{ row.active ? 'Attiva' : 'Disattivata' }}</Badge>
            </template>
            <template #actions="{ row }">
                <Button
                    v-if="enhanced && canWrite()"
                    size="sm"
                    variant="secondary"
                    :aria-label="'Modifica variante ' + row.sku"
                    @click="open(row)"
                    >Modifica</Button
                >
                <Link
                    v-else
                    :href="withFilters(path + '/' + row.id)"
                    :aria-label="(canWrite() ? 'Modifica variante ' : 'Apri variante ') + row.sku"
                    class="text-sm font-semibold text-mare-800 hover:underline"
                >
                    {{ canWrite() ? 'Modifica' : 'Apri' }}
                </Link>
            </template>
        </DataTable>
        <CatalogPager :page="variants" label="Paginazione varianti" />
    </template>
</template>
