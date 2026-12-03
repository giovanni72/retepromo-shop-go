<script setup lang="ts">
import { Head, Link, router, setLayoutProps, useForm } from '@inertiajs/vue3';
import { computed, reactive, ref } from 'vue';

import Badge from '../../../components/Badge.vue';
import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import DataTable, { type DataTableColumn } from '../../../components/DataTable.vue';
import FormSelect from '../../../components/FormSelect.vue';
import ImageField from '../../../components/media/ImageField.vue';
import { imageRef, previewUrl } from '../../../types/media';
import CatalogPager from '../../../components/catalog/CatalogPager.vue';
import ModelInput from '../../../components/catalog/ModelInput.vue';
import { money, moneyInput, type CatalogOption, type Page, type Product, type Variant } from '../../../types/catalog';

const props = defineProps<{
    product: Product;
    axes: CatalogOption[];
    variants: Page<Variant>;
    filters: { q: string; status: string };
}>();
setLayoutProps({ title: 'Varianti prodotto' });
const productUrl = `/admin/catalog/products/${props.product.id}`;
const path = `${productUrl}/variants`;
const filters = reactive({ ...props.filters });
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
const editing = ref<number | null>(null);
const showEditor = ref(false);
const canAdd = computed(() => props.axes.length > 0 && props.axes.every((axis) => axis.values?.length));
const blankVariant = () => ({
    sku: '',
    value_ids: props.axes.map(() => 0),
    price: '0,00',
    stock: 0 as number | null,
    active: true,
    image_key: '',
    revision: 0,
});
const form = useForm(blankVariant());
const deletion = useForm({ confirm: false, revision: 0 });

function label(variant: Variant) {
    return props.axes
        .map((axis, i) => axis.values?.find((value) => value.id === variant.value_ids[i])?.name)
        .filter(Boolean)
        .join(' / ');
}

function open(variant?: Variant) {
    form.clearErrors();
    Object.assign(form, blankVariant());
    deletion.confirm = false;
    deletion.clearErrors();
    editing.value = variant?.id ?? null;
    if (variant) {
        Object.assign(form, {
            sku: variant.sku,
            stock: variant.stock,
            active: variant.active,
            revision: variant.revision,
            value_ids: [...variant.value_ids],
            price: moneyInput(variant.price_cents),
            image_key: imageRef(variant.media_id, variant.image_key),
        });
        deletion.revision = variant.revision;
    }
    form.defaults();
    showEditor.value = true;
}

function save() {
    const onSuccess = () => (showEditor.value = false);
    if (editing.value) {
        form.put(`${path}/${editing.value}`, { onSuccess, preserveScroll: true });
    } else {
        form.post(path, { onSuccess, preserveScroll: true });
    }
}

function remove() {
    deletion.delete(`${path}/${editing.value}`, { preserveScroll: true, onSuccess: () => (showEditor.value = false) });
}
</script>

<template>
    <Head :title="`Varianti · ${product.name}`" />
    <Link :href="productUrl" class="w-fit text-sm font-semibold text-brand-800 hover:underline"
        >Torna alla scheda prodotto</Link
    >
    <div class="flex flex-wrap items-center justify-between gap-3">
        <div>
            <h2 class="text-xl font-semibold text-zinc-900">{{ product.name }}</h2>
            <p class="text-sm text-zinc-600">
                {{ product.model }} · {{ product.status === 'published' ? 'Pubblicato' : 'Bozza' }}
            </p>
        </div>
        <Button v-if="canAdd" icon="plus" @click="open()">Nuova variante</Button>
    </div>
    <p v-if="!axes.length" class="text-sm text-zinc-700">
        Assegna almeno un’opzione nella scheda prodotto per creare delle varianti.
    </p>
    <p v-else-if="!canAdd" class="text-sm text-zinc-700">
        Aggiungi almeno un valore a ogni opzione assegnata.
        <Link href="/admin/catalog/options" class="font-semibold text-brand-800 hover:underline">Vai alle opzioni</Link>
    </p>
    <Card v-if="showEditor" :title="editing ? 'Modifica variante' : 'Nuova variante'">
        <form class="flex flex-col gap-4" @submit.prevent="save">
            <div class="grid gap-3 lg:grid-cols-3">
                <FormSelect
                    v-for="(axis, index) in axes"
                    :id="`value-${index}`"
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
            <p v-if="form.errors.value_ids || form.errors.revision" role="alert" class="text-sm text-red-700">
                {{ form.errors.value_ids || form.errors.revision }}
            </p>
            <div class="grid gap-3 md:grid-cols-3">
                <ModelInput v-model="form.sku" id="sku" label="SKU" maxlength="64" :error="form.errors.sku" required />
                <ModelInput
                    v-model="form.price"
                    id="price"
                    label="Prezzo unitario (€)"
                    inputmode="decimal"
                    :error="form.errors.price"
                    required
                />
                <ModelInput
                    v-if="product.manage_stock"
                    v-model="form.stock"
                    id="stock"
                    label="Giacenza"
                    type="number"
                    min="0"
                    max="999999"
                    :error="form.errors.stock"
                    required
                />
            </div>
            <ImageField v-model="form.image_key" label="Immagine variante" :error="form.errors.image_key" />
            <label class="flex w-fit items-center gap-2 text-sm"
                ><input v-model="form.active" type="checkbox" class="size-4 accent-brand-800" /> Variante attiva</label
            >
            <div class="flex items-center gap-4">
                <Button type="submit" :disabled="form.processing || deletion.processing">Salva variante</Button>
                <button
                    type="button"
                    class="text-sm font-semibold text-brand-800 hover:underline"
                    @click="showEditor = false"
                >
                    Chiudi
                </button>
            </div>
        </form>
        <form
            v-if="editing"
            class="mt-3 flex flex-wrap items-center gap-4 border-t border-zinc-200 pt-4"
            @submit.prevent="remove"
        >
            <label class="flex items-center gap-2 text-sm"
                ><input v-model="deletion.confirm" type="checkbox" required class="size-4 accent-red-700" /> Confermo
                l’eliminazione della variante</label
            >
            <button
                type="submit"
                :disabled="!deletion.confirm || form.processing || deletion.processing"
                class="text-sm font-semibold text-red-700 enabled:hover:underline disabled:opacity-50"
            >
                Elimina variante
            </button>
            <p v-if="deletion.errors.confirm" role="alert" class="text-sm text-red-700">
                {{ deletion.errors.confirm }}
            </p>
        </form>
    </Card>
    <form
        v-if="axes.length"
        class="flex flex-wrap items-end gap-3"
        @submit.prevent="router.get(path, { ...filters }, { preserveScroll: true })"
    >
        <ModelInput v-model="filters.q" id="q" type="search" label="Cerca SKU o valore" maxlength="120" />
        <FormSelect id="status" v-model="filters.status" label="Stato" :options="statusOptions" />
        <Button type="submit">Filtra</Button>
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
                v-if="row.media_id || row.image_key"
                :src="previewUrl(imageRef(row.media_id, row.image_key))"
                alt=""
                loading="lazy"
                class="size-10 rounded border border-zinc-200 object-contain"
            />
            <span v-else class="text-zinc-500">—</span>
        </template>
        <template #cell-value_ids="{ row }"><span class="font-medium">{{ label(row) }}</span></template>
        <template #cell-price_cents="{ row }">{{ money(row.price_cents) }}</template>
        <template #cell-stock="{ row }">{{ product.manage_stock ? row.stock : 'Non gestita' }}</template>
        <template #cell-active="{ row }"
            ><Badge :variant="row.active ? 'cielo' : 'sabbia'">{{
                row.active ? 'Attiva' : 'Disattivata'
            }}</Badge></template
        >
        <template #actions="{ row }"
            ><Button size="sm" variant="cielo" :aria-label="`Modifica variante ${row.sku}`" @click="open(row)"
                >Modifica</Button
            ></template
        >
    </DataTable>
    <CatalogPager :page="variants" label="Paginazione varianti" />
</template>
