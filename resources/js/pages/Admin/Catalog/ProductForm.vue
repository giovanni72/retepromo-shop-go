<script setup lang="ts">
import { Head, Link, setLayoutProps, useForm } from '@inertiajs/vue3';
import { computed, nextTick, onBeforeUnmount, onMounted, ref, useTemplateRef, watch } from 'vue';

import Badge from '../../../components/Badge.vue';
import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import FormSelect from '../../../components/FormSelect.vue';
import Tabs, { type TabItem } from '../../../components/Tabs.vue';
import ModelInput from '../../../components/catalog/ModelInput.vue';
import ProductCopy from '../../../components/catalog/ProductCopy.vue';
import ImageField from '../../../components/media/ImageField.vue';
import MediaPicker from '../../../components/media/MediaPicker.vue';
import { imageRef, previewUrl } from '../../../types/media';
import {
    choiceOptions,
    moneyInput,
    statuses,
    type CatalogOption,
    type CatalogReferences,
    type Product,
    type Translation,
} from '../../../types/catalog';

const props = defineProps<{
    product: Product;
    references: CatalogReferences;
    options: CatalogOption[];
    optionIds: number[];
    variantCount: number;
    gallery: string[];
    english: Translation;
}>();
const path = '/admin/catalog/products';
const editing = props.product.id !== 0;
const productUrl = `${path}/${props.product.id}`;
const title = editing ? 'Modifica prodotto' : 'Nuovo prodotto';
setLayoutProps({ title });

const productEditor = useTemplateRef<HTMLFormElement>('productEditor');
const saveError = useTemplateRef<HTMLElement>('saveError');
const activeTab = ref('general');
const galleryPicker = ref(false);
const sections: (TabItem & { fields: string[] })[] = [
    {
        id: 'general',
        label: 'Generale',
        icon: 'box',
        fields: ['name', 'description', 'model', 'slug', 'seo_title', 'seo_description'],
    },
    {
        id: 'commerce',
        label: 'Prezzo e disponibilità',
        icon: 'tag',
        fields: ['price', 'stock', 'manage_stock', 'minimum_quantity', 'packs', 'tax_class_id'],
    },
    { id: 'organization', label: 'Organizzazione', icon: 'settings', fields: ['status', 'category_id', 'brand_id'] },
    { id: 'image', label: 'Immagini', icon: 'image', fields: ['image_key', 'gallery'] },
    { id: 'variants', label: 'Opzioni e varianti', icon: 'cart', fields: ['option_ids'] },
    { id: 'english', label: 'Traduzione inglese', icon: 'pencil', fields: ['english'] },
    { id: 'delete', label: 'Eliminazione', fields: [] },
];

const productData = () => ({
    copy: {
        name: props.product.name,
        description: props.product.description,
        seo_title: props.product.seo_title,
        seo_description: props.product.seo_description,
    },
    english: { ...props.english },
    model: props.product.model,
    slug: props.product.slug,
    status: String(props.product.status),
    price: moneyInput(props.product.price_cents),
    stock: props.product.stock as number | null,
    manage_stock: props.product.manage_stock,
    minimum_quantity: props.product.minimum_quantity as number | null,
    packs: props.product.packs as number | null,
    category_id: props.product.category_id,
    brand_id: props.product.brand_id,
    tax_class_id: props.product.tax_class_id,
    image_key: imageRef(props.product.media_id, props.product.image_key),
    gallery: [...(props.gallery ?? [])],
    option_ids: Array.from({ length: 3 }, (_, i) => props.optionIds?.[i] ?? 0),
    revision: props.product.revision,
});
const form = useForm(productData()).transform(({ copy, ...data }) => ({
    ...data,
    ...copy,
    option_ids: data.option_ids.filter(Boolean),
}));
const deletion = useForm({ confirm: false, revision: props.product.revision });
const errors = computed<Record<string, string | undefined>>(() => form.errors);
const optionError = computed(
    () => Object.entries(errors.value).find(([field]) => fieldBelongsTo(field, 'option_ids'))?.[1],
);
const hasOptions = computed(() => form.option_ids.some(Boolean));
const persistedOptions = computed(() => Boolean(props.optionIds?.length));
const optionChoices = computed(() => [
    { value: '', label: 'Nessuna' },
    ...props.options.map((option) => ({ value: String(option.id), label: option.name })),
]);

const tabs = computed<TabItem[]>(() =>
    sections
        .filter(({ id }) => editing || id !== 'delete')
        .map((section) => ({
            ...section,
            count: section.id === 'variants' && persistedOptions.value ? props.variantCount : undefined,
            indicator:
                sectionHasErrors(section.fields, errors.value) || (section.id === 'delete' && deletion.hasErrors)
                    ? 'error'
                    : undefined,
        })),
);

const unmappedError = computed(
    () =>
        Object.entries(errors.value).find(
            ([field]) => !sections.some((section) => section.fields.some((name) => fieldBelongsTo(field, name))),
        )?.[1],
);

function fieldBelongsTo(field: string, name: string) {
    return field === name || field.startsWith(`${name}.`);
}

function sectionHasErrors(fields: string[], validation: Record<string, string | undefined>) {
    return Object.entries(validation).some(
        ([field, message]) => message && fields.some((name) => fieldBelongsTo(field, name)),
    );
}

function openTabFromHash() {
    const section = tabs.value.find(({ id }) => window.location.hash === `#panel-${id}`);
    if (section) activeTab.value = section.id;
}

function rememberTab() {
    const editorPath = editing ? productUrl : `${path}/new`;
    const hash = `#panel-${activeTab.value}`;
    if (window.location.pathname === editorPath && window.location.hash !== hash) {
        window.history.replaceState(window.history.state, '', hash);
    }
}

onMounted(() => {
    openTabFromHash();
    window.addEventListener('hashchange', openTabFromHash);
});
onBeforeUnmount(() => window.removeEventListener('hashchange', openTabFromHash));
watch(activeTab, rememberTab, { flush: 'post' });

async function showSaveError(validation: Record<string, string | undefined>) {
    const section = sections.find(({ fields }) => sectionHasErrors(fields, validation));
    if (section) {
        activeTab.value = section.id;
        await nextTick();
        const panel = productEditor.value?.querySelector('[role="tabpanel"]:not([hidden])');
        panel?.querySelector<HTMLElement>('[aria-invalid="true"], [data-panel-error]')?.focus();
    } else {
        if (activeTab.value === 'delete') activeTab.value = 'general';
        await nextTick();
        saveError.value?.focus();
    }
}

function generateSlug() {
    form.slug = form.copy.name
        .normalize('NFD')
        .replace(/\p{Diacritic}/gu, '')
        .toLowerCase()
        .replace(/[^a-z0-9]+/g, '-')
        .replace(/^-|-$/g, '');
}

function moveImage(index: number, direction: number) {
    const [image] = form.gallery.splice(index, 1);
    if (image !== undefined) form.gallery.splice(index + direction, 0, image);
}

function save() {
    if (editing) {
        form.put(productUrl, {
            preserveScroll: true,
            onError: showSaveError,
            onSuccess: () => {
                form.defaults(productData()).reset();
                deletion.revision = props.product.revision;
                rememberTab();
            },
        });
    } else {
        form.post(path, { preserveState: 'errors', onError: showSaveError });
    }
}

async function showDeleteError() {
    activeTab.value = 'delete';
    await nextTick();
    productEditor.value?.querySelector<HTMLElement>('#product-delete-error')?.focus();
}
</script>

<template>
    <Head :title="title" />
    <div class="flex w-full min-w-0 max-w-6xl flex-col gap-5">
        <div class="flex flex-col items-start gap-3">
            <Link :href="path" class="text-sm font-semibold text-brand-800 hover:underline">Torna ai prodotti</Link>
            <div v-if="editing" class="flex w-full flex-wrap items-end justify-between gap-3">
                <div class="min-w-0">
                    <h2 class="text-2xl font-semibold break-words text-zinc-900">{{ product.name }}</h2>
                    <p class="mt-1 font-mono text-xs break-words text-zinc-600">{{ product.model }}</p>
                </div>
                <div class="flex flex-wrap gap-2">
                    <Badge :variant="persistedOptions ? 'cielo' : 'sabbia'">{{
                        persistedOptions ? 'Con varianti' : 'Semplice'
                    }}</Badge>
                    <Badge :variant="product.status === 'published' ? 'cielo' : 'sabbia'">{{
                        product.status === 'published' ? 'Pubblicato' : 'Bozza'
                    }}</Badge>
                </div>
            </div>
        </div>
        <form
            id="product-editor-form"
            ref="productEditor"
            class="min-w-0"
            :aria-busy="form.processing"
            @submit.prevent="save"
        >
            <Tabs v-model="activeTab" label="Sezioni prodotto" :items="tabs">
                <template #panel-general>
                    <Card title="Dati generali">
                        <ProductCopy v-model="form.copy" prefix="" :errors="errors" required>
                            <template #identity>
                                <div class="grid gap-3 md:grid-cols-2">
                                    <ModelInput
                                        v-model="form.model"
                                        id="model"
                                        label="Codice modello"
                                        maxlength="64"
                                        :error="errors.model"
                                        required
                                    />
                                    <ModelInput
                                        v-model="form.slug"
                                        id="slug"
                                        label="Slug"
                                        maxlength="160"
                                        :error="errors.slug"
                                        required
                                    />
                                </div>
                                <button
                                    type="button"
                                    class="self-end text-sm font-medium text-brand-800 hover:underline"
                                    @click="generateSlug"
                                >
                                    Genera slug dal nome
                                </button>
                            </template>
                        </ProductCopy>
                    </Card>
                </template>
                <template #panel-commerce>
                    <Card title="Prezzo e disponibilità">
                        <p v-if="hasOptions" class="text-sm text-zinc-600">
                            Imposta il prezzo e la giacenza nelle singole varianti.
                        </p>
                        <p v-else-if="persistedOptions" class="text-sm text-zinc-600">
                            Salvando senza opzioni, il prodotto torna in bozza. Potrai quindi impostare prezzo e
                            giacenza del prodotto semplice.
                        </p>
                        <div v-else class="grid gap-3 md:grid-cols-2">
                            <ModelInput
                                v-model="form.price"
                                id="price"
                                label="Prezzo unitario (€)"
                                inputmode="decimal"
                                :error="errors.price"
                                required
                            />
                            <ModelInput
                                v-if="form.manage_stock"
                                v-model="form.stock"
                                id="stock"
                                label="Giacenza"
                                type="number"
                                min="0"
                                max="999999"
                                :error="errors.stock"
                                required
                            />
                        </div>
                        <label class="flex w-fit items-center gap-2 text-sm"
                            ><input v-model="form.manage_stock" type="checkbox" class="size-4 accent-brand-800" />
                            Gestisci giacenza</label
                        >
                        <div class="grid gap-3 md:grid-cols-2">
                            <ModelInput
                                v-model="form.minimum_quantity"
                                id="minimum_quantity"
                                label="Quantità minima"
                                type="number"
                                min="1"
                                max="999999"
                                :error="errors.minimum_quantity"
                                required
                            />
                            <ModelInput
                                v-model="form.packs"
                                id="packs"
                                label="Multiplo di acquisto"
                                type="number"
                                min="1"
                                max="999999"
                                :error="errors.packs"
                                required
                            />
                        </div>
                        <FormSelect
                            id="tax_class_id"
                            label="Classe fiscale"
                            :model-value="String(form.tax_class_id ?? '')"
                            :options="choiceOptions(references.taxClasses, 'Nessuna')"
                            :error="errors.tax_class_id"
                            @update:model-value="form.tax_class_id = Number($event ?? 0) || null"
                        />
                    </Card>
                </template>
                <template #panel-organization>
                    <Card title="Organizzazione">
                        <div class="grid gap-3 md:grid-cols-3">
                            <FormSelect
                                id="status"
                                v-model="form.status"
                                label="Stato"
                                :options="statuses"
                                :error="errors.status"
                            />
                            <FormSelect
                                id="category_id"
                                label="Categoria"
                                :model-value="String(form.category_id ?? '')"
                                :options="choiceOptions(references.categories, 'Nessuna')"
                                :error="errors.category_id"
                                @update:model-value="form.category_id = Number($event ?? 0) || null"
                            />
                            <FormSelect
                                id="brand_id"
                                label="Marchio"
                                :model-value="String(form.brand_id ?? '')"
                                :options="choiceOptions(references.brands)"
                                :error="errors.brand_id"
                                @update:model-value="form.brand_id = Number($event ?? 0) || null"
                            />
                        </div>
                    </Card>
                </template>
                <template #panel-image>
                    <Card title="Immagini">
                        <ImageField
                            v-model="form.image_key"
                            label="Immagine principale"
                            :error="errors.image_key"
                            :excluded="form.gallery"
                        />
                        <div
                            class="flex flex-wrap items-center justify-between gap-3 border-t border-sabbia-400/60 pt-3"
                        >
                            <h3 class="font-semibold text-zinc-900">Galleria</h3>
                            <span class="text-sm text-zinc-600">{{ form.gallery.length }} / 12</span>
                        </div>
                        <p
                            v-if="errors.gallery"
                            role="alert"
                            tabindex="-1"
                            data-panel-error
                            class="text-sm text-red-700"
                        >
                            {{ errors.gallery }}
                        </p>
                        <ul
                            v-if="form.gallery.length"
                            class="grid grid-cols-2 gap-3 sm:grid-cols-[repeat(auto-fill,minmax(9rem,1fr))]"
                        >
                            <li
                                v-for="(image, index) in form.gallery"
                                :key="image"
                                class="min-w-0 overflow-hidden rounded-lg border border-sabbia-500/60 bg-white"
                            >
                                <img
                                    :src="previewUrl(image)"
                                    :alt="`Immagine galleria ${index + 1}`"
                                    class="aspect-[4/3] w-full bg-sabbia-100 object-contain"
                                />
                                <div class="flex flex-wrap items-center gap-x-3 gap-y-1 px-2 py-2 text-sm">
                                    <button
                                        type="button"
                                        class="font-medium text-mare-800 enabled:hover:underline disabled:opacity-40"
                                        :aria-label="`Sposta prima l’immagine ${index + 1}`"
                                        :disabled="index === 0"
                                        @click="moveImage(index, -1)"
                                    >
                                        Prima
                                    </button>
                                    <button
                                        type="button"
                                        class="font-medium text-mare-800 enabled:hover:underline disabled:opacity-40"
                                        :aria-label="`Sposta dopo l’immagine ${index + 1}`"
                                        :disabled="index === form.gallery.length - 1"
                                        @click="moveImage(index, 1)"
                                    >
                                        Dopo
                                    </button>
                                    <button
                                        type="button"
                                        class="font-medium text-red-700 hover:underline"
                                        :aria-label="`Rimuovi l’immagine ${index + 1}`"
                                        @click="form.gallery.splice(index, 1)"
                                    >
                                        Rimuovi
                                    </button>
                                </div>
                                <p
                                    v-if="errors[`gallery.${index}`]"
                                    role="alert"
                                    tabindex="-1"
                                    data-panel-error
                                    class="px-2 pb-2 text-sm text-red-700"
                                >
                                    {{ errors[`gallery.${index}`] }}
                                </p>
                            </li>
                        </ul>
                        <Button
                            v-if="form.gallery.length < 12"
                            class="self-start"
                            variant="cielo"
                            icon="plus"
                            @click="galleryPicker = true"
                            >Aggiungi dalla libreria</Button
                        >
                        <MediaPicker
                            v-if="galleryPicker"
                            :limit="12 - form.gallery.length"
                            :excluded="[form.image_key, ...form.gallery]"
                            @close="galleryPicker = false"
                            @select="
                                form.gallery.push(...$event);
                                galleryPicker = false;
                            "
                        />
                    </Card>
                </template>
                <template #panel-variants>
                    <Card title="Opzioni e varianti">
                        <div>
                            <Badge :variant="hasOptions ? 'cielo' : 'sabbia'">{{
                                hasOptions ? 'Con varianti' : 'Semplice'
                            }}</Badge>
                        </div>
                        <div class="grid gap-3 md:grid-cols-3">
                            <FormSelect
                                v-for="(selected, index) in form.option_ids"
                                :id="`option-${index}`"
                                :key="index"
                                :label="`Opzione ${index + 1}`"
                                :model-value="String(selected || '')"
                                :options="optionChoices"
                                :disabled="variantCount > 0"
                                @update:model-value="form.option_ids[index] = Number($event ?? 0)"
                            />
                        </div>
                        <p v-if="optionError" role="alert" tabindex="-1" data-panel-error class="text-sm text-red-700">
                            {{ optionError }}
                        </p>
                        <div class="flex flex-wrap gap-4">
                            <Link
                                v-if="persistedOptions"
                                :href="`${productUrl}/variants`"
                                class="text-sm font-semibold text-brand-800 hover:underline"
                                >Gestisci varianti</Link
                            >
                            <Link
                                href="/admin/catalog/options"
                                class="w-fit text-sm font-semibold text-brand-800 hover:underline"
                                >Gestisci le opzioni del catalogo</Link
                            >
                        </div>
                        <p v-if="variantCount > 0" class="text-sm text-zinc-600">
                            Le opzioni sono bloccate mentre il prodotto ha varianti.
                        </p>
                    </Card>
                </template>
                <template #panel-english>
                    <Card title="Traduzione inglese">
                        <ProductCopy v-model="form.english" prefix="english." :errors="errors" />
                    </Card>
                </template>
                <template #panel-delete>
                    <Card title="Elimina prodotto">
                        <p class="text-sm text-zinc-700">
                            L’eliminazione è definitiva e rimuove anche le varianti del prodotto.
                        </p>
                        <label class="flex w-fit items-center gap-2 text-sm text-zinc-900">
                            <input
                                v-model="deletion.confirm"
                                form="product-delete-form"
                                type="checkbox"
                                required
                                class="size-4 accent-red-700"
                            />
                            Confermo l’eliminazione
                        </label>
                        <Button
                            form="product-delete-form"
                            type="submit"
                            variant="secondary"
                            class="self-start"
                            :disabled="!deletion.confirm || deletion.processing || form.processing"
                            >{{ deletion.processing ? 'Eliminazione in corso…' : 'Elimina definitivamente' }}</Button
                        >
                        <p
                            v-if="deletion.errors.confirm"
                            id="product-delete-error"
                            role="alert"
                            tabindex="-1"
                            class="text-sm text-red-700"
                        >
                            {{ deletion.errors.confirm }}
                        </p>
                    </Card>
                </template>
            </Tabs>
        </form>
        <div
            v-if="activeTab !== 'delete'"
            class="flex flex-wrap items-center justify-between gap-3 border-t border-zinc-200 pt-4"
        >
            <div>
                <p v-if="unmappedError" ref="saveError" role="alert" tabindex="-1" class="text-sm text-red-700">
                    {{ unmappedError }}
                </p>
                <p v-else-if="form.isDirty" class="text-sm text-zinc-600">Modifiche da salvare</p>
            </div>
            <Button
                form="product-editor-form"
                type="submit"
                :icon="editing ? 'check' : 'plus'"
                :disabled="form.processing || deletion.processing"
                >{{ form.processing ? 'Salvataggio in corso…' : editing ? 'Salva prodotto' : 'Crea prodotto' }}</Button
            >
        </div>
        <form
            v-if="editing"
            id="product-delete-form"
            @submit.prevent="deletion.delete(productUrl, { onError: showDeleteError })"
        />
    </div>
</template>
