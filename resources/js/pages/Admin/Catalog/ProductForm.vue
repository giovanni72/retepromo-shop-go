<script setup lang="ts">
import { productIdentity, productIdentityError } from '../../../composables/formValidation';
import { useProductTabs, sections, fieldBelongsTo, sectionHasErrors } from '../../../composables/productTabs';
import ModuleView from '../../../components/ModuleView.vue';
import type { PrintAssignment, PrintCatalog } from '../../../types/printAssignment';
import FormSwitch from '../../../components/FormSwitch.vue';
import FormCheckbox from '../../../components/FormCheckbox.vue';
import { useAdminPermissions } from '../../../composables/adminPermissions';
import { useAdminLanguage } from '../../../composables/adminLanguage';
import { Head, Link, setLayoutProps, useForm, usePage } from '@inertiajs/vue3';
import { computed, nextTick, ref, useTemplateRef } from 'vue';

import Badge from '../../../components/Badge.vue';
import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import FormMultiSelect from '../../../components/FormMultiSelect.vue';
import FormSelect from '../../../components/FormSelect.vue';
import Tabs, { type TabItem } from '../../../components/Tabs.vue';
import VariantFields from '../../../components/catalog/VariantFields.vue';
import { variantRow, changedVariant, variantChanges } from '../../../components/catalog/variantRows';
import AttributeFields from '../../../components/catalog/AttributeFields.vue';
import RelatedFields from '../../../components/catalog/RelatedFields.vue';
import ModelInput from '../../../components/catalog/ModelInput.vue';
import ProductCopy from '../../../components/catalog/ProductCopy.vue';
import ImageField from '../../../components/media/ImageField.vue';
import MediaPicker from '../../../components/media/MediaPicker.vue';
import NativeImagePicker from '../../../components/media/NativeImagePicker.vue';
import { imageRef, previewUrl } from '../../../types/media';
import {
    choiceOptions,
    minorMoney,
    moneyInput,
    statuses,
    type AttributeDefinition,
    type AttributeGroup,
    type AttributeValue,
    type ProductChoice,
    type CatalogOption,
    type CatalogReferences,
    type Product,
    type Variant,
    type Translation,
} from '../../../types/catalog';

type EditorInput = Translation & {
    promotion?: {
        enabled: boolean;
        mode: string;
        value: string;
        from: string;
        to: string;
        stack: boolean;
        badge: boolean;
    };
    ean: string;
    location: string;
    weight: string | null;
    sort_order: number;
    best_seller: boolean;
    promo: boolean;
    english?: Translation | null;
    model: string;
    slug: string;
    status: string;
    price: string;
    price_mode: string;
    currency: string;
    stock: number;
    manage_stock: boolean;
    minimum_quantity: number;
    packs: number;
    category_id: number | null;
    category_ids: number[];
    brand_id: number | null;
    tax_class_id: number | null;
    image_key: string | null;
    gallery: string[];
    option_ids: number[] | null;
    attributes: AttributeValue[];
    related_mode: string | null;
    revision: number | null;
};
const props = defineProps<{
    product: Product;
    printCatalog?: PrintCatalog;
    attributeDefinitions: AttributeDefinition[];
    attributeGroups: AttributeGroup[];
    attributes: AttributeValue[];
    related: ProductChoice[];
    priceMode: string;
    currency: string;
    references: CatalogReferences;
    options: CatalogOption[];
    optionIds: number[];
    categoryIds: number[];
    variantCount: number;
    variants: Variant[];
    variantCommerce: { minimum_price: number | null; maximum_price: number | null; stock: number } | null;
    publicUrl: string;
    gallery: string[];
    english: Translation;
    csrfToken: string;
    section: string;
    stale?: boolean;
    editorInput?: EditorInput;
    editorIssues?: Record<string, string[]>;
    editorRelated?: ProductChoice[];
    relatedCandidates?: ProductChoice[];
    relatedSearch?: string;
    imageCandidates?: { id: number; name: string }[];
    imageSearch?: string;
}>();
const path = '/admin/catalog/products';
const editing = props.product.id !== 0;
const productUrl = `${path}/${props.product.id}`;
const title = editing ? 'Modifica prodotto' : 'Nuovo prodotto';
setLayoutProps({ title });
const { locale, t } = useAdminLanguage();
const numberLocale = computed(() => (locale.value === 'en' ? 'en-GB' : 'it-IT'));
const commerce = computed(() => {
    if (!enhanced.value) return props.variantCommerce;
    if (!form.variants.length && !props.variantCommerce) return null;
    let minimum_price: number | null = null;
    let maximum_price: number | null = null;
    let stock = 0;
    for (const row of form.variants) {
        if (row.remove || !row.active) continue;
        stock += row.stock ?? 0;
        if (!/^[0-9]{1,10}([.,][0-9]{1,2})?$/.test(row.price)) continue;
        const cents = Math.round(Number(row.price.replace(',', '.')) * 100);
        minimum_price = Math.min(minimum_price ?? cents, cents);
        maximum_price = Math.max(maximum_price ?? cents, cents);
    }
    return { minimum_price, maximum_price, stock };
});
const variantPrice = computed(() => {
    const min = commerce.value?.minimum_price;
    const max = commerce.value?.maximum_price;
    if (min == null || max == null) return '';
    const money = (value: number) => minorMoney(value, props.currency, numberLocale.value);
    return min === max ? money(min) : `${money(min)} – ${money(max)}`;
});

const productEditor = useTemplateRef<HTMLFormElement>('productEditor');
const saveError = useTemplateRef<HTMLElement>('saveError');
const primaryImageField = useTemplateRef<HTMLElement>('primaryImageField');
const activeTab = ref(props.section || 'general');
const enhanced = ref(false);
const galleryPicker = ref(false);
function productData() {
    const saved = {
        promotion: {
            enabled: props.product.promotion_enabled,
            mode: props.product.promotion_mode || 'fixed',
            value: props.product.promotion_value ? moneyInput(props.product.promotion_value) : '',
            from: props.product.promotion_from,
            to: props.product.promotion_to,
            stack: props.product.promotion_stack,
            badge: props.product.promotion_badge,
        },
        printing: null as PrintAssignment | null,
        variants: props.variants.map((row) =>
            variantRow({
                ...row,
                price: moneyInput(row.price_cents),
                special_price: row.special_cents ? moneyInput(row.special_cents) : '',
                image_key: imageRef(row.media_id, row.image_key),
            }),
        ),
        copy: {
            name: props.product.name,
            description: props.product.description,
            description_rich: props.product.description_rich ?? false,
            seo_title: props.product.seo_title,
            seo_description: props.product.seo_description,
        },
        english: { ...props.english },
        attributes: (props.attributes ?? []).map((row) => ({ ...row })),
        related: [...(props.related ?? [])],
        related_mode: props.product.related_mode || 'none',
        ean: props.product.ean ?? '',
        weight: props.product.weight?.replace('.', ',') ?? '',
        location: props.product.location ?? '',
        sort_order: props.product.sort_order as number | null,
        best_seller: props.product.best_seller ?? false,
        promo: props.product.promo ?? false,
        model: props.product.model,
        slug: props.product.slug,
        status: String(props.product.status),
        price: moneyInput(props.product.price_cents),
        price_mode: props.priceMode,
        currency: props.currency,
        stock: props.product.stock as number | null,
        manage_stock: props.product.manage_stock,
        minimum_quantity: props.product.minimum_quantity as number | null,
        packs: props.product.packs as number | null,
        category_id: props.product.category_id,
        category_ids: [...(props.categoryIds ?? [])],
        brand_id: props.product.brand_id,
        tax_class_id: props.product.tax_class_id,
        image_key: imageRef(props.product.media_id, props.product.image_key),
        gallery: [...(props.gallery ?? [])],
        option_ids: Array.from({ length: 3 }, (_, i) => props.optionIds?.[i] ?? 0),
        revision: props.product.revision as number | null,
    };
    const draft = props.editorInput;
    if (!draft) return saved;
    return {
        ...saved,
        promotion: draft.promotion ?? saved.promotion,
        copy: {
            name: draft.name,
            description: draft.description,
            description_rich: draft.description_rich ?? false,
            seo_title: draft.seo_title,
            seo_description: draft.seo_description,
        },
        english: draft.english ?? saved.english,
        attributes: draft.attributes ?? [],
        related: props.editorRelated ?? [],
        related_mode: draft.related_mode ?? saved.related_mode,
        ean: draft.ean ?? '',
        weight: draft.weight?.replace('.', ',') ?? '',
        location: draft.location ?? '',
        sort_order: draft.sort_order as number | null,
        best_seller: draft.best_seller ?? false,
        promo: draft.promo ?? false,
        model: draft.model,
        slug: draft.slug,
        status: draft.status,
        price: draft.price,
        price_mode: draft.price_mode,
        currency: draft.currency,
        stock: draft.stock,
        manage_stock: draft.manage_stock,
        minimum_quantity: draft.minimum_quantity,
        packs: draft.packs,
        category_id: draft.category_id,
        category_ids: draft.category_ids ?? [],
        brand_id: draft.brand_id,
        tax_class_id: draft.tax_class_id,
        image_key: draft.image_key ?? '',
        gallery: draft.gallery ?? [],
        option_ids: Array.from({ length: 3 }, (_, i) => (draft.option_ids ?? props.optionIds)?.[i] ?? 0),
        revision: draft.revision,
    };
}
const form = useForm(productData()).transform(({ copy, related, price, stock, printing, ...data }) => {
    const optionIds = data.option_ids.filter(Boolean);
    const usesParentPrice = !props.optionIds.length && !optionIds.length;
    return {
        ...data,
        ...(optionIds.length
            ? printing && {
                  printing: { ...printing, minimum: Number.isInteger(printing.minimum) ? printing.minimum : 0 },
              }
            : props.optionIds.length &&
              props.printCatalog?.assignment.code_id && { printing: { code_id: 0, minimum: 1, excluded: [] } }),
        variants: variantChanges(data.variants, data.manage_stock),
        ...copy,
        ...(usesParentPrice ? { price } : {}),
        ...(usesParentPrice && data.manage_stock ? { stock } : {}),
        related_ids: related.map((item) => item.id),
        option_ids: optionIds,
        category_ids: data.category_ids.filter((id) => id && id !== data.category_id),
    };
});
const method = editing ? 'put' : 'post';
const target = editing ? productUrl : path;
const modelCheck = useForm(method, target, { model: '' }).setValidationTimeout(0);
const slugCheck = useForm(method, target, { slug: '' }).setValidationTimeout(0);
const rejected = ref({ model: '', slug: '' });
type IdentityField = 'model' | 'slug';
const edited = ref({ model: false, slug: false });
function editIdentity(field: IdentityField) {
    edited.value[field] = true;
    form.clearErrors(field);
}
function checkAvailability(field: IdentityField) {
    if (!edited.value[field] || form.processing) return;
    const value = productIdentity(field, form[field]);
    if (productIdentityError(field, value) || (editing && value === productIdentity(field, props.product[field])))
        return;
    const options = {
        fingerprint: `product:${field}`,
        onValidationError: () => {
            rejected.value[field] = value;
        },
        onPrecognitionSuccess: () => {
            rejected.value[field] = '';
        },
    };
    if (field === 'model') {
        modelCheck.model = value;
        modelCheck.validate('model', options);
    } else {
        slugCheck.slug = value;
        slugCheck.validate('slug', options);
    }
}
function identityError(field: IdentityField) {
    const local = productIdentityError(field, form[field]);
    if (local) return local;
    if (productIdentity(field, form[field]) !== rejected.value[field]) return;
    return field === 'model' ? modelCheck.errors.model : slugCheck.errors.slug;
}
const deletion = useForm({ confirm: false, revision: props.product.revision });
const page = usePage();
const digest = page.props.configuratorViews?.digest;
const headers: Record<string, string> = digest ? { 'X-Configurator-Version': digest } : {};
function updatePrinting(value: PrintAssignment) {
    form.printing = value;
}
const deletionIssue = computed(() => deletion.errors.confirm || page.props.errors.confirm);
const errors = computed<Record<string, string | undefined>>(() => ({
    ...Object.fromEntries(Object.entries(props.editorIssues ?? {}).map(([field, messages]) => [field, messages[0]])),
    ...(edited.value.model ? { model: identityError('model') } : {}),
    ...(edited.value.slug ? { slug: identityError('slug') } : {}),
    ...form.errors,
}));
const optionError = computed(
    () => Object.entries(errors.value).find(([field]) => fieldBelongsTo(field, 'option_ids'))?.[1],
);
const submittedVariants = ref<number[]>([]);
const axes = computed(() => form.option_ids.flatMap((id) => props.options.filter((o) => o.id === id)));
const hasOptions = computed(() => form.option_ids.some(Boolean));
const persistedOptions = computed(() => Boolean(props.optionIds?.length));
const optionChoices = computed(() => [
    { value: '0', label: 'Nessuna' },
    ...props.options.map((option) => ({ value: String(option.id), label: option.name })),
]);

const tabs = computed<TabItem[]>(() =>
    sections
        .filter(({ id }) => id !== 'delete' || (canWrite() && editing))
        .map((section) => ({
            ...section,
            count:
                section.id === 'variants' && hasOptions.value
                    ? form.variants.filter((row) => !row.remove).length
                    : undefined,
            indicator:
                sectionHasErrors(section.fields, errors.value) || (section.id === 'delete' && deletionIssue.value)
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

const rememberTab = useProductTabs(tabs, activeTab, enhanced, editing ? productUrl : path + '/new');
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
    editIdentity('slug');
    checkAvailability('slug');
}

function moveImage(index: number, direction: number) {
    const [image] = form.gallery.splice(index, 1);
    if (image !== undefined) form.gallery.splice(index + direction, 0, image);
}

async function makePrimaryImage(index: number) {
    const image = form.gallery[index];
    if (!image) return;
    if (form.image_key) form.gallery.splice(index, 1, form.image_key);
    else form.gallery.splice(index, 1);
    form.image_key = image;
    await nextTick();
    primaryImageField.value?.querySelector('button')?.focus();
}

function changePrimaryCategory(value: string | undefined) {
    form.category_id = Number(value) || null;
    form.category_ids = form.category_ids.filter((id) => id !== form.category_id);
}
function save() {
    if (props.stale || form.processing) return;
    if (
        persistedOptions.value &&
        !hasOptions.value &&
        props.printCatalog?.assignment.code_id &&
        !window.confirm('Rimuovendo tutte le opzioni perderai il codice stampa e le sue esclusioni. Continuare?')
    )
        return;
    const removals = form.variants.filter((row) => row.remove).length;
    if (removals && !window.confirm(`Confermi il salvataggio del prodotto e l’eliminazione di ${removals} varianti?`))
        return;
    form.clearErrors();
    submittedVariants.value = form.variants
        .filter((row) => changedVariant(row, form.manage_stock))
        .map((row) => row.key);
    if (editing) {
        form.put(productUrl, {
            headers,
            preserveScroll: true,
            onError: showSaveError,
            onSuccess: () => {
                form.defaults(productData()).reset();
                deletion.revision = props.product.revision;
                rememberTab();
            },
        });
    } else {
        form.post(path, { headers, preserveState: 'errors', onError: showSaveError });
    }
}

async function showDeleteError() {
    activeTab.value = 'delete';
    await nextTick();
    productEditor.value?.querySelector<HTMLElement>('#product-delete-error')?.focus();
}
const allowed = useAdminPermissions();
const canWrite = () => allowed('products.write');
const canChooseMedia = () => canWrite() && allowed('media.read');
</script>

<template>
    <Head :title="title" />
    <div class="flex w-full min-w-0 flex-col gap-6">
        <div class="flex flex-col items-start gap-3">
            <Link :href="path" class="text-sm font-semibold text-brand-800 hover:underline">Torna ai prodotti</Link>
            <div v-if="editing" class="flex w-full flex-wrap items-end justify-between gap-3">
                <div class="min-w-0">
                    <h2 class="text-2xl font-semibold break-words text-zinc-900">{{ product.name }}</h2>
                    <p class="mt-1 font-mono text-xs break-words text-zinc-600">{{ product.model }}</p>
                </div>
                <div class="flex flex-wrap items-center gap-2">
                    <Badge :variant="persistedOptions ? 'cielo' : 'sabbia'">{{
                        persistedOptions ? 'Con varianti' : 'Semplice'
                    }}</Badge>
                    <Badge :variant="product.status === 'published' ? 'cielo' : 'sabbia'">{{
                        product.status === 'published' ? 'Pubblicato' : 'Bozza'
                    }}</Badge>
                    <a
                        v-if="publicUrl"
                        :href="publicUrl"
                        target="_blank"
                        rel="noopener"
                        class="text-sm font-semibold text-brand-800 hover:underline"
                        >{{ t('Apri in vetrina', 'View in store') }}</a
                    >
                </div>
            </div>
        </div>
        <form
            id="product-editor-form"
            ref="productEditor"
            :action="editing ? productUrl : path"
            method="post"
            class="min-w-0"
            :aria-busy="form.processing"
            @submit.prevent="save"
        >
            <input v-if="editing" type="hidden" name="_method" value="PUT" />
            <input type="hidden" name="_token" :value="csrfToken" />
            <input type="hidden" name="native" value="true" />
            <input type="hidden" name="section" :value="activeTab" />
            <input type="hidden" name="currency" :value="form.currency" />
            <input type="hidden" name="price_mode" :value="form.price_mode" />
            <input type="hidden" name="revision" :value="form.revision" />
            <input type="hidden" name="image_key" :value="form.image_key" />
            <button v-if="!enhanced && canWrite()" type="submit" class="hidden" :disabled="stale">
                {{ editing ? 'Salva prodotto' : 'Crea prodotto' }}
            </button>
            <p v-if="stale" role="alert" class="mb-4 grid gap-2 text-sm text-red-700">
                {{ errors.revision ?? errors.currency ?? errors.price_mode }}
                <Link :href="editing ? productUrl : path + '/new'" class="w-fit font-semibold text-brand-800 underline">
                    Riapri la scheda prodotto
                </Link>
            </p>
            <fieldset :disabled="stale || form.processing || (!enhanced && !canWrite())" class="min-w-0">
                <Tabs v-model="activeTab" label="Sezioni prodotto" :items="tabs" :expanded="!enhanced">
                    <template #panel-general>
                        <Card title="Dati generali">
                            <ProductCopy v-model="form.copy" prefix="" :errors="errors" required>
                                <template #identity>
                                    <div class="grid gap-3 md:grid-cols-2">
                                        <ModelInput
                                            v-model="form.model"
                                            id="model"
                                            name="model"
                                            @input="editIdentity('model')"
                                            @blur="checkAvailability('model')"
                                            label="Codice modello"
                                            maxlength="64"
                                            :error="errors.model"
                                            required
                                        />
                                        <ModelInput
                                            v-model="form.slug"
                                            id="slug"
                                            name="slug"
                                            @input="editIdentity('slug')"
                                            @blur="checkAvailability('slug')"
                                            label="Slug"
                                            maxlength="160"
                                            :error="errors.slug"
                                            required
                                        />
                                    </div>
                                    <Button
                                        v-if="enhanced"
                                        type="button"
                                        class="self-end"
                                        variant="text"
                                        @click="generateSlug"
                                    >
                                        Genera slug dal nome
                                    </Button>
                                </template>
                            </ProductCopy>
                            <div class="grid gap-3 md:grid-cols-3">
                                <ModelInput
                                    v-model="form.ean"
                                    id="ean"
                                    name="ean"
                                    label="Codice EAN/UPC"
                                    maxlength="20"
                                    :error="errors.ean"
                                />
                                <ModelInput
                                    v-model="form.weight"
                                    id="weight"
                                    name="weight"
                                    label="Peso (kg)"
                                    inputmode="decimal"
                                    pattern="[0-9]{1,6}([.,][0-9]{1,4})?"
                                    placeholder="0,0000"
                                    :error="errors.weight"
                                />
                                <ModelInput
                                    v-model="form.location"
                                    id="location"
                                    name="location"
                                    label="Posizione in magazzino"
                                    maxlength="100"
                                    :error="errors.location"
                                />
                            </div>
                        </Card>
                    </template>
                    <template #panel-commerce>
                        <Card title="Prezzo e disponibilità">
                            <details
                                class="rounded-xl border border-zinc-200 p-4"
                                :open="
                                    form.promotion.enabled ||
                                    Object.keys(errors).some((k) => k.startsWith('promotion.'))
                                "
                            >
                                <summary class="cursor-pointer font-semibold">
                                    Promozione sulla merce
                                    <span class="ml-2 text-sm font-normal text-zinc-600">{{
                                        form.promotion.enabled ? 'Abilitata' : 'Disattivata'
                                    }}</span>
                                </summary>
                                <div class="mt-3 grid gap-3">
                                    <FormSwitch
                                        v-model="form.promotion.enabled"
                                        name="promotion[enabled]"
                                        value="true"
                                        label="Attiva promozione"
                                    />
                                    <div class="grid gap-3 md:grid-cols-2">
                                        <FormSelect
                                            id="promotion_mode"
                                            name="promotion[mode]"
                                            :model-value="form.promotion.mode"
                                            @update:model-value="
                                                form.promotion.mode = String($event);
                                                form.promotion.value = '';
                                            "
                                            label="Tipo di promozione"
                                            :error="errors['promotion.mode']"
                                            :options="[
                                                { value: 'fixed', label: 'Prezzo speciale fisso' },
                                                { value: 'percent', label: 'Sconto percentuale' },
                                                ...(hasOptions || form.promotion.mode === 'variant'
                                                    ? [{ value: 'variant', label: 'Prezzo per singola variante' }]
                                                    : []),
                                            ]"
                                        />
                                        <ModelInput
                                            v-if="!enhanced || form.promotion.mode !== 'variant'"
                                            v-model="form.promotion.value"
                                            id="promotion_value"
                                            name="promotion[value]"
                                            :label="
                                                !enhanced
                                                    ? 'Prezzo fisso o percentuale'
                                                    : form.promotion.mode === 'percent'
                                                      ? 'Sconto (%)'
                                                      : 'Prezzo speciale (' + currency + ')'
                                            "
                                            inputmode="decimal"
                                            :error="errors['promotion.value']"
                                        />
                                        <p v-if="form.promotion.mode === 'variant'" class="text-sm text-zinc-600">
                                            Imposta i prezzi nella scheda Varianti. Lascia vuoti quelli che mantengono
                                            il prezzo ordinario.
                                        </p>
                                        <ModelInput
                                            v-model="form.promotion.from"
                                            id="promotion_from"
                                            name="promotion[from]"
                                            type="date"
                                            label="Data inizio"
                                            :error="errors['promotion.from']"
                                        />
                                        <ModelInput
                                            v-model="form.promotion.to"
                                            id="promotion_to"
                                            name="promotion[to]"
                                            type="date"
                                            label="Data fine inclusa"
                                            :error="errors['promotion.to']"
                                        />
                                    </div>
                                    <p class="text-sm text-zinc-600">
                                        Le date sono facoltative e seguono il fuso orario del negozio. Lo sconto
                                        riguarda solo la merce, esclusi stampa e impianto. Il prezzo fisso si applica
                                        solo se più basso del prezzo ordinario.
                                    </p>
                                    <FormSwitch
                                        v-model="form.promotion.stack"
                                        name="promotion[stack]"
                                        value="true"
                                        label="Cumula con sconti quantità e coupon"
                                    />
                                    <p v-if="!form.promotion.stack" class="text-sm text-zinc-600">
                                        Si applica il prezzo migliore tra promozione e scaglione. Il coupon non si
                                        applica alla merce già scontata dalla promozione.
                                    </p>
                                    <FormSwitch
                                        v-model="form.promotion.badge"
                                        name="promotion[badge]"
                                        value="true"
                                        label="Mostra badge automatico durante la promozione"
                                    />
                                </div>
                            </details>
                            <FormSwitch
                                v-model="form.manage_stock"
                                name="manage_stock"
                                value="true"
                                label="Gestisci giacenza"
                            />
                            <div class="grid gap-3 md:grid-cols-2">
                                <ModelInput
                                    v-model="form.minimum_quantity"
                                    id="minimum_quantity"
                                    name="minimum_quantity"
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
                                    name="packs"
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
                                name="tax_class_id"
                                label="Classe fiscale"
                                :model-value="String(form.tax_class_id ?? '')"
                                :options="choiceOptions(references.taxClasses, 'Nessuna')"
                                :error="errors.tax_class_id"
                                @update:model-value="form.tax_class_id = Number($event ?? 0) || null"
                            />
                            <div v-if="hasOptions && commerce" class="grid gap-3 rounded-lg bg-zinc-50 p-4">
                                <dl v-if="variantPrice" class="grid gap-3 text-sm sm:grid-cols-2">
                                    <div>
                                        <dt class="text-zinc-600">
                                            {{
                                                priceMode === 'inclusive'
                                                    ? t(
                                                          'Prezzo delle varianti attive IVA inclusa',
                                                          'Active variant prices including VAT',
                                                      )
                                                    : t(
                                                          'Prezzo delle varianti attive IVA esclusa',
                                                          'Active variant prices excluding VAT',
                                                      )
                                            }}
                                        </dt>
                                        <dd class="mt-1 font-semibold tabular-nums text-zinc-900">
                                            {{ variantPrice }}
                                        </dd>
                                    </div>
                                    <div>
                                        <dt class="text-zinc-600">
                                            {{
                                                t(
                                                    'Giacenza totale delle varianti attive',
                                                    'Total stock across active variants',
                                                )
                                            }}
                                        </dt>
                                        <dd class="mt-1 font-semibold tabular-nums text-zinc-900">
                                            {{
                                                form.manage_stock
                                                    ? new Intl.NumberFormat(numberLocale).format(commerce.stock)
                                                    : t('Giacenza non gestita', 'Stock not managed')
                                            }}
                                        </dd>
                                    </div>
                                </dl>
                                <p v-else class="text-sm text-zinc-600">
                                    {{ t('Nessuna variante attiva.', 'There are no active variants.') }}
                                </p>
                                <p v-if="variantPrice && form.manage_stock" class="text-sm text-zinc-600">
                                    {{
                                        t(
                                            'La disponibilità si verifica per singola combinazione.',
                                            'Availability is checked for each combination.',
                                        )
                                    }}
                                </p>
                                <Button v-if="enhanced" class="w-fit" variant="text" @click="activeTab = 'variants'"
                                    >Vai a Varianti</Button
                                >
                            </div>
                            <p v-else-if="hasOptions" class="text-sm text-zinc-600">
                                {{
                                    t(
                                        'Aggiungi le combinazioni nella scheda Varianti e salva il prodotto.',
                                        'Add combinations in the Variants tab and save the product.',
                                    )
                                }}
                            </p>
                            <p v-else-if="persistedOptions" class="text-sm text-zinc-600">
                                Salvando senza opzioni, il prodotto torna in bozza. Potrai quindi impostare prezzo e
                                giacenza del prodotto semplice.
                            </p>
                            <div v-else class="grid gap-3 md:grid-cols-2">
                                <ModelInput
                                    v-model="form.price"
                                    id="price"
                                    name="price"
                                    :label="
                                        priceMode === 'inclusive'
                                            ? `Prezzo unitario IVA inclusa (${currency})`
                                            : `Prezzo unitario IVA esclusa (${currency})`
                                    "
                                    inputmode="decimal"
                                    :error="errors.price"
                                    required
                                />
                                <ModelInput
                                    v-if="form.manage_stock || !enhanced"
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
                            </div>
                            <p
                                v-if="errors.currency || errors.price_mode"
                                tabindex="-1"
                                data-panel-error
                                role="alert"
                                class="text-sm text-red-700"
                            >
                                {{ errors.currency || errors.price_mode }}
                            </p>
                            <template v-if="hasOptions && printCatalog && page.props.configuratorViews">
                                <ModuleView
                                    v-if="enhanced"
                                    :extension="page.props.configuratorViews"
                                    view="printFields"
                                    admin
                                    :data="{
                                        catalog: printCatalog,
                                        selection: form.printing,
                                        disabled: !canWrite() || stale || form.processing,
                                        onChange: updatePrinting,
                                    }"
                                >
                                    <template #fallback>
                                        <Link
                                            v-if="persistedOptions"
                                            :href="`${productUrl}/customizations`"
                                            class="font-semibold text-brand-800 underline"
                                            >Personalizzazioni di stampa</Link
                                        >
                                        <p v-else>
                                            Aggiorna il modulo configuratore per assegnare il codice stampa durante la
                                            creazione.
                                        </p>
                                    </template>
                                </ModuleView>
                                <Link
                                    v-else-if="persistedOptions"
                                    :href="`${productUrl}/customizations`"
                                    class="font-semibold text-brand-800 underline"
                                    >Personalizzazioni di stampa</Link
                                >
                            </template>
                            <p
                                v-if="errors.printing"
                                role="alert"
                                tabindex="-1"
                                data-panel-error
                                class="text-sm text-red-700"
                            >
                                {{ errors.printing }}
                            </p>
                        </Card>
                    </template>
                    <template #panel-organization>
                        <Card title="Organizzazione">
                            <div class="grid items-end gap-3 md:grid-cols-3">
                                <ModelInput
                                    v-model="form.sort_order"
                                    type="number"
                                    id="sort_order"
                                    name="sort_order"
                                    label="Ordinamento in vetrina"
                                    min="0"
                                    max="2147483647"
                                    required
                                    :error="errors.sort_order"
                                />
                                <FormSwitch
                                    v-model="form.best_seller"
                                    name="best_seller"
                                    value="true"
                                    label="Best seller"
                                />
                                <FormSwitch v-model="form.promo" name="promo" value="true" label="In promozione" />
                            </div>
                            <p class="text-sm text-zinc-600">
                                I numeri più bassi vengono prima. Questi badge manuali restano visibili anche fuori
                                dalle date della promozione e non modificano il prezzo.
                            </p>
                            <p v-if="product.status === 'published' && !publicUrl" class="text-sm text-zinc-600">
                                {{
                                    t(
                                        'Il prodotto è pubblicato, ma al momento è nascosto in vetrina. Controlla categoria, marchio, classe fiscale e varianti.',
                                        'The product is published and currently hidden in the store. Check its category, brand, tax class and variants.',
                                    )
                                }}
                            </p>
                            <div class="grid gap-3 md:grid-cols-3">
                                <FormSelect
                                    id="status"
                                    name="status"
                                    v-model="form.status"
                                    label="Stato"
                                    :options="statuses"
                                    :error="errors.status"
                                />
                                <FormSelect
                                    id="category_id"
                                    name="category_id"
                                    label="Categoria primaria"
                                    :model-value="String(form.category_id ?? '')"
                                    :options="choiceOptions(references.categories, 'Nessuna')"
                                    :error="errors.category_id"
                                    @update:model-value="changePrimaryCategory"
                                />
                                <FormSelect
                                    id="brand_id"
                                    name="brand_id"
                                    label="Marchio"
                                    :model-value="String(form.brand_id ?? '')"
                                    :options="choiceOptions(references.brands)"
                                    :error="errors.brand_id"
                                    @update:model-value="form.brand_id = Number($event ?? 0) || null"
                                />
                            </div>
                            <div class="grid gap-3 border-t border-zinc-100 pt-3">
                                <div v-if="enhanced" class="flex flex-wrap items-center justify-between gap-2">
                                    <h3 class="font-semibold text-zinc-900">Categorie aggiuntive</h3>
                                    <Button
                                        size="sm"
                                        variant="sabbia"
                                        :disabled="
                                            form.category_ids.length >=
                                                references.categories.filter((c) => c.id !== form.category_id).length ||
                                            form.category_ids.length >= 50
                                        "
                                        @click="form.category_ids.push(0)"
                                        >Aggiungi categoria</Button
                                    >
                                </div>
                                <p
                                    v-if="errors.category_ids"
                                    role="alert"
                                    tabindex="-1"
                                    data-panel-error
                                    class="text-sm text-red-700"
                                >
                                    {{ errors.category_ids }}
                                </p>
                                <FormMultiSelect
                                    v-if="!enhanced"
                                    id="additional-categories"
                                    name="category_ids[]"
                                    label="Categorie aggiuntive"
                                    size="5"
                                    v-model="form.category_ids"
                                    :options="references.categories.map((c) => ({ value: c.id, label: c.name }))"
                                />
                                <template v-else>
                                    <div
                                        v-for="(id, index) in form.category_ids"
                                        :key="index"
                                        class="flex flex-wrap items-end gap-2"
                                    >
                                        <FormSelect
                                            :id="'secondary-category-' + index"
                                            label="Categoria aggiuntiva"
                                            class="min-w-52"
                                            :model-value="String(id || '')"
                                            :options="
                                                choiceOptions(
                                                    references.categories.filter(
                                                        (c) =>
                                                            c.id !== form.category_id &&
                                                            (c.id === id || !form.category_ids.includes(c.id)),
                                                    ),
                                                    'Scegli',
                                                )
                                            "
                                            @update:model-value="form.category_ids[index] = Number($event)"
                                        />
                                        <Button
                                            v-if="canWrite()"
                                            variant="sabbia"
                                            @click="form.category_ids.splice(index, 1)"
                                            >Rimuovi</Button
                                        >
                                    </div>
                                </template>
                            </div>
                        </Card>
                    </template>
                    <template #panel-image>
                        <Card title="Immagini">
                            <div ref="primaryImageField">
                                <ImageField
                                    v-model="form.image_key"
                                    label="Immagine principale"
                                    :error="errors.image_key"
                                    :excluded="form.gallery"
                                    :preview-only="!enhanced"
                                />
                                <Button
                                    v-if="!enhanced && form.image_key && canWrite()"
                                    class="mt-2"
                                    type="submit"
                                    name="editor_action"
                                    value="image-clear"
                                    variant="sabbia"
                                    formnovalidate
                                >
                                    Rimuovi immagine principale
                                </Button>
                            </div>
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
                                    <input type="hidden" name="gallery[]" :value="image" />
                                    <img
                                        :src="previewUrl(image)"
                                        :alt="`Immagine galleria ${index + 1}`"
                                        class="aspect-[4/3] w-full bg-sabbia-100 object-contain"
                                    />
                                    <div class="flex flex-wrap items-center gap-x-3 gap-y-1 px-2 py-2 text-sm">
                                        <Button
                                            v-if="canWrite()"
                                            :type="enhanced ? 'button' : 'submit'"
                                            name="editor_action"
                                            formnovalidate
                                            class="basis-full justify-start"
                                            variant="text"
                                            :aria-label="
                                                t(
                                                    `Usa l’immagine ${index + 1} come principale`,
                                                    `Use image ${index + 1} as primary`,
                                                )
                                            "
                                            :value="'gallery-promote:' + index"
                                            @click="enhanced && makePrimaryImage(index)"
                                        >
                                            {{ t('Usa come principale', 'Use as primary') }}
                                        </Button>
                                        <Button
                                            :type="enhanced ? 'button' : 'submit'"
                                            name="editor_action"
                                            formnovalidate
                                            variant="text"
                                            :aria-label="`Sposta prima l’immagine ${index + 1}`"
                                            :disabled="index === 0"
                                            :value="'gallery-before:' + index"
                                            @click="enhanced && moveImage(index, -1)"
                                        >
                                            Prima
                                        </Button>
                                        <Button
                                            :type="enhanced ? 'button' : 'submit'"
                                            name="editor_action"
                                            formnovalidate
                                            variant="text"
                                            :aria-label="`Sposta dopo l’immagine ${index + 1}`"
                                            :disabled="index === form.gallery.length - 1"
                                            :value="'gallery-after:' + index"
                                            @click="enhanced && moveImage(index, 1)"
                                        >
                                            Dopo
                                        </Button>
                                        <Button
                                            :type="enhanced ? 'button' : 'submit'"
                                            name="editor_action"
                                            formnovalidate
                                            variant="danger-text"
                                            :aria-label="`Rimuovi l’immagine ${index + 1}`"
                                            :value="'gallery-remove:' + index"
                                            @click="enhanced && form.gallery.splice(index, 1)"
                                        >
                                            Rimuovi
                                        </Button>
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
                                v-if="enhanced && form.gallery.length < 12"
                                class="self-start"
                                variant="cielo"
                                icon="plus"
                                @click="galleryPicker = true"
                                >Aggiungi dalla libreria</Button
                            >
                            <NativeImagePicker
                                v-if="!enhanced && canChooseMedia()"
                                :search="imageSearch"
                                :candidates="imageCandidates"
                                :primary="form.image_key"
                                :gallery="form.gallery"
                            />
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
                    <template #panel-options>
                        <Card title="Opzioni">
                            <div>
                                <Badge :variant="hasOptions ? 'cielo' : 'sabbia'">{{
                                    hasOptions ? 'Con varianti' : 'Semplice'
                                }}</Badge>
                            </div>
                            <div class="grid gap-3 md:grid-cols-3">
                                <FormSelect
                                    v-for="(selected, index) in form.option_ids"
                                    :id="`option-${index}`"
                                    :name="`option_ids[${index}]`"
                                    :key="index"
                                    :label="`Opzione ${index + 1}`"
                                    :model-value="String(selected || 0)"
                                    :options="optionChoices"
                                    :disabled="variantCount > 0 || form.variants.length > 0"
                                    @update:model-value="form.option_ids[index] = Number($event ?? 0)"
                                />
                            </div>
                            <p
                                v-if="optionError"
                                role="alert"
                                tabindex="-1"
                                data-panel-error
                                class="text-sm text-red-700"
                            >
                                {{ optionError }}
                            </p>
                            <div class="flex flex-wrap gap-4">
                                <Button
                                    v-if="enhanced && hasOptions"
                                    variant="secondary"
                                    size="sm"
                                    @click="activeTab = 'variants'"
                                    >Vai a Varianti</Button
                                >
                                <Link
                                    href="/admin/catalog/options"
                                    class="w-fit text-sm font-semibold text-brand-800 hover:underline"
                                    >Gestisci le opzioni del catalogo</Link
                                >
                            </div>
                            <p v-if="variantCount > 0 || form.variants.length" class="text-sm text-zinc-600">
                                Le opzioni sono bloccate mentre il prodotto ha varianti.
                            </p>
                        </Card>
                    </template>
                    <template #panel-variants>
                        <VariantFields
                            v-if="enhanced"
                            v-model="form.variants"
                            :axes="axes"
                            :errors="errors"
                            :submitted="submittedVariants"
                            :currency="currency"
                            :price-mode="priceMode"
                            :special-prices="form.promotion.mode === 'variant'"
                            :manage-stock="form.manage_stock"
                            :can-write="canWrite() && !form.processing"
                            :can-choose-media="canChooseMedia() && !form.processing"
                            @options="activeTab = 'options'"
                        />
                        <Link
                            v-else-if="persistedOptions"
                            :href="`${productUrl}/variants`"
                            class="text-sm font-semibold text-brand-800 underline"
                            >Gestisci varianti</Link
                        >
                        <p v-else>Salva prima le opzioni del prodotto.</p>
                    </template>
                    <template #panel-attributes>
                        <AttributeFields
                            v-model="form.attributes"
                            :native="!enhanced"
                            :product-id="product.id"
                            :persisted="attributes.map((value) => value.attribute_id)"
                            :can-write="canWrite()"
                            :groups="attributeGroups"
                            :definitions="attributeDefinitions"
                            :errors="errors"
                        />
                    </template>
                    <template #panel-related>
                        <RelatedFields
                            v-model="form.related"
                            v-model:mode="form.related_mode"
                            :product-id="product.id"
                            :native="!enhanced"
                            :initial-search="relatedSearch"
                            :initial-candidates="relatedCandidates"
                            :mode-error="errors.related_mode"
                            :links-error="errors.related_ids"
                        />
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
                                <FormCheckbox
                                    v-model="deletion.confirm"
                                    form="product-delete-form"
                                    name="confirm"
                                    value="true"
                                    required
                                    danger
                                />
                                Confermo l’eliminazione
                            </label>
                            <Button
                                v-if="canWrite()"
                                form="product-delete-form"
                                type="submit"
                                variant="secondary"
                                class="self-start"
                                :disabled="
                                    stale || (enhanced && !deletion.confirm) || deletion.processing || form.processing
                                "
                                >{{
                                    deletion.processing ? 'Eliminazione in corso…' : 'Elimina definitivamente'
                                }}</Button
                            >
                            <p
                                v-if="deletionIssue"
                                id="product-delete-error"
                                role="alert"
                                tabindex="-1"
                                class="text-sm text-red-700"
                            >
                                {{ deletionIssue }}
                            </p>
                        </Card>
                    </template>
                </Tabs>
            </fieldset>
        </form>
        <div
            v-if="canWrite() && (!enhanced || activeTab !== 'delete')"
            class="flex flex-wrap items-center justify-between gap-3 border-t border-zinc-200 pt-4"
            :class="{ 'sticky bottom-0 z-10 bg-white px-4 pb-4 shadow-sm': activeTab === 'variants' }"
        >
            <div>
                <p v-if="unmappedError" ref="saveError" role="alert" tabindex="-1" class="text-sm text-red-700">
                    {{ unmappedError }}
                </p>
                <p v-else-if="form.isDirty" class="text-sm text-zinc-600">Modifiche da salvare</p>
            </div>
            <Button
                v-if="canWrite()"
                form="product-editor-form"
                type="submit"
                :icon="editing ? 'check' : 'plus'"
                :disabled="stale || form.processing || deletion.processing"
                >{{ form.processing ? 'Salvataggio in corso…' : editing ? 'Salva prodotto' : 'Crea prodotto' }}</Button
            >
        </div>
        <form
            v-if="editing"
            id="product-delete-form"
            :action="productUrl"
            method="post"
            @submit.prevent="deletion.delete(productUrl, { onError: showDeleteError })"
        >
            <input type="hidden" name="_method" value="DELETE" />
            <input type="hidden" name="_token" :value="csrfToken" />
            <input type="hidden" name="revision" :value="stale ? '' : deletion.revision" />
        </form>
    </div>
</template>
