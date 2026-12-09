<script setup lang="ts">
import { Head, Link, router, useForm, usePage } from '@inertiajs/vue3';
import { computed, onMounted, shallowRef, watch } from 'vue';
import Button from '../../../components/Button.vue';
import ModelInput from '../../../components/catalog/ModelInput.vue';
import RichContent from '../../../components/RichContent.vue';
import Icon from '../../../components/Icon.vue';
import FormSelect from '../../../components/FormSelect.vue';
import { useStoreMoney } from '../../../composables/storeMoney';
import { useStoreLanguage } from '../../../composables/storeLanguage';
import { type CatalogCard, type CatalogOption, type PublicBrand, type Specification } from '../../../types/catalog';
import type { PhotoPresentation } from '../../../components/catalog/photos';
import CatalogImage from '../../../components/catalog/CatalogImage.vue';
import ColorChoices from '../../../components/catalog/ColorChoices.vue';
import ProductCards from '../../../components/catalog/ProductCards.vue';

type Totals = { net: number; tax: number; gross: number };
type Offer = { totals: Totals; available: boolean; image: string };
type Variant = Offer & { id: number; sku: string; value_ids: number[] };
type Axis = CatalogOption & { position: number };
type Selection = { values: number[]; photo: string; quantity: number };
type UnitPreview = { variant_id: number; country: string; quantity: number; totals: Totals };
const { money } = useStoreMoney();
const { locale, enabled, primary, path, text } = useStoreLanguage();
const page = usePage();

const props = defineProps<{
    product: Offer & {
        id: number;
        slug: string;
        name: string;
        model: string;
        description: string;
        description_rich: boolean;
        seo_title: string;
        seo_description: string;
    };
    gallery: string[];
    photoSizes: Record<string, PhotoPresentation>;
    photoKeys: Record<string, string>;
    selection: Selection;
    unitPreview: UnitPreview | null;
    quantityPricing: boolean;
    brand: PublicBrand | null;
    specifications: Specification[];
    related: CatalogCard[];
    variants: Variant[];
    axes: Axis[];
    tariff: { country: string; basis_points: number };
    taxCountries: string[];
    defaultTaxCountry: string;
    firstQuantity: number;
    packs: number;
    publicOrigin: string;
    csrfToken: string;
}>();
const productPath = computed(() => '/products/' + encodeURIComponent(props.product.slug));
const cartForm = useForm({
    product_id: props.product.id,
    variant_id: 0,
    quantity: props.selection.quantity as number | null,
    country: '',
});
const variant = computed(() =>
    props.axes.length && props.selection.values.length === props.axes.length
        ? props.variants.find((v) => props.selection.values.every((value, i) => v.value_ids[i] === value))
        : undefined,
);
const previewAddress = computed(() =>
    !props.quantityPricing || (props.axes.length && !variant.value)
        ? ''
        : priceUrl(variant.value?.id ?? 0, props.selection.quantity, props.tariff.country),
);
const loadedPreview = shallowRef<{ url: string; totals: Totals | null }>();
const enhanced = shallowRef(false);
const discountedUnit = computed(() => {
    if (loadedPreview.value?.url === previewAddress.value) return loadedPreview.value.totals;
    const preview = props.unitPreview;
    if (preview && priceUrl(preview.variant_id, preview.quantity, preview.country) === previewAddress.value) {
        return preview.totals;
    }
});

function priceUrl(variantID: number, quantity: number, country: string) {
    const query = new URLSearchParams({ variant_id: String(variantID), quantity: String(quantity), country });
    return path(`${productPath.value}/price?${query}`);
}

onMounted(() => {
    enhanced.value = true;
    watch(
        [previewAddress, () => page.props.cartQuantity],
        async ([url], _, cleanup) => {
            if (!url) return;
            const request = new AbortController();
            cleanup(() => request.abort());
            try {
                const response = await fetch(url, { signal: request.signal, headers: { Accept: 'application/json' } });
                if (!response.ok) return;
                const totals: Totals | null = await response.json();
                if (!request.signal.aborted) loadedPreview.value = { url, totals };
            } catch {
                // The catalog price remains available when the preview request fails.
            }
        },
        { immediate: true },
    );
});
const specificationGroups = computed(() => {
    const groups = new Map<number, { id: number; name: string; values: Specification[] }>();
    for (const spec of props.specifications) {
        let group = groups.get(spec.group_id);
        if (!group) {
            group = {
                id: spec.group_id,
                name: locale.value === 'en' ? spec.group_name_en || spec.group_name : spec.group_name,
                values: [],
            };
            groups.set(spec.group_id, group);
        }
        group.values.push(spec);
    }
    return [...groups.values()];
});
const basePhoto = computed(() => props.product.image || props.gallery[0] || '');
// A partial choice, such as a colour without a size yet, shows the photo of its first matching variant.
const choicePhoto = computed(() => {
    if (variant.value) return variant.value.image || '';
    const chosen = props.selection.values;
    if (!chosen.some(Boolean)) return '';
    return (
        props.variants.find((v) => v.image && chosen.every((value, i) => !value || v.value_ids[i] === value))?.image ||
        ''
    );
});
const photos = computed(() => [...new Set([choicePhoto.value, props.product.image, ...props.gallery].filter(Boolean))]);
const photo = computed(
    () =>
        photos.value.find((url) => props.photoKeys[url] === props.selection.photo) ||
        choicePhoto.value ||
        basePhoto.value,
);
const price = computed(
    () =>
        discountedUnit.value?.gross ??
        variant.value?.totals.gross ??
        (!props.axes.length || props.variants.length ? props.product.totals.gross : undefined),
);
const details = computed(
    () => discountedUnit.value ?? variant.value?.totals ?? (!props.axes.length ? props.product.totals : undefined),
);
const rate = computed(() =>
    new Intl.NumberFormat(locale.value, { maximumFractionDigits: 2 }).format(props.tariff.basis_points / 100),
);
const taxDestinations = computed(() => {
    const names = new Intl.DisplayNames(locale.value, { type: 'region' });
    return [...new Set([props.defaultTaxCountry, ...props.taxCountries, props.tariff.country])].map((value) => ({
        value,
        label: value ? (names.of(value) ?? value) : text('Aliquota base', 'Base tax rate'),
    }));
});

function changeCountry(country: string | undefined) {
    if (country === undefined || country === props.tariff.country) return;
    router.get(
        viewUrl(currentSelection(), country),
        {},
        {
            preserveState: true,
            preserveScroll: true,
            only: [
                'product',
                'axes',
                'variants',
                'photoSizes',
                'photoKeys',
                'selection',
                'unitPreview',
                'quantityPricing',
                'tariff',
                'related',
                'taxCountries',
                'defaultTaxCountry',
            ],
        },
    );
}

const availability = computed(() => {
    if (props.axes.length && !variant.value) {
        if (!props.variants.length) return text('Non disponibile', 'Unavailable');
        if (props.product.available) return text('Seleziona una variante', 'Select a variant');
    }
    return (variant.value?.available ?? props.product.available)
        ? text('Disponibile', 'In stock')
        : text('Esaurito', 'Out of stock');
});
const canAdd = computed(() => (props.axes.length ? variant.value?.available : props.product.available));
function addToCart(event: SubmitEvent) {
    if (event.submitter?.hasAttribute('formaction')) return;
    event.preventDefault();
    cartForm.variant_id = variant.value?.id ?? 0;
    cartForm.country = props.tariff.country;
    cartForm.post(path('/cart/items'), { preserveScroll: true });
}

function available(index: number) {
    const axis = props.axes[index]!;
    const preceding = props.axes.slice(0, index);
    const candidates = props.variants.filter((v) =>
        preceding.every(({ position }) => {
            const value = props.selection.values[position - 1];
            return !value || v.value_ids[position - 1] === value;
        }),
    );
    return (axis.values ?? []).filter((opt) => candidates.some((v) => v.value_ids[axis.position - 1] === opt.id));
}
function choices(index: number) {
    return [
        { value: '', label: text('Scegli ', 'Select ') + props.axes[index]!.name.toLowerCase() },
        ...available(index).map((opt) => ({ value: String(opt.id), label: opt.name })),
    ];
}
function choose(index: number, value: string) {
    const values = props.axes.map(() => 0);
    for (const axis of props.axes.slice(0, index)) {
        values[axis.position - 1] = props.selection.values[axis.position - 1] || 0;
    }
    values[props.axes[index]!.position - 1] = Number(value);
    while (values.length && !values.at(-1)) values.pop();
    visitSelection({ ...currentSelection(), values, photo: '' });
}

function currentSelection(): Selection {
    const quantity = cartForm.quantity;
    const valid = quantity !== null && Number.isInteger(quantity) && quantity >= 1 && quantity <= 999999;
    return { ...props.selection, quantity: valid ? quantity : props.firstQuantity };
}

function viewQuery(selection: Selection, country = props.tariff.country) {
    const query = new URLSearchParams();
    if (country !== props.defaultTaxCountry) query.set('country', country);
    selection.values.forEach((value, i) => {
        if (value) query.set(`value_${i + 1}`, String(value));
    });
    if (selection.photo) query.set('photo', selection.photo);
    if (selection.quantity !== props.firstQuantity) query.set('quantity', String(selection.quantity));
    return query.size ? `?${query}` : '';
}

function viewUrl(selection: Selection, country = props.tariff.country) {
    return path(productPath.value + viewQuery(selection, country));
}

function rememberQuantity() {
    const selection = currentSelection();
    if (selection.quantity === props.selection.quantity) return;
    router.replace({
        url: viewUrl(selection),
        props: (current) => ({ ...current, selection }),
        preserveState: true,
        preserveScroll: true,
        preserveFlash: true,
    });
}

function visitSelection(selection: Selection) {
    const url = viewUrl(selection);
    if (url === page.url) return;
    rememberQuantity();
    router.push({
        url,
        props: (current) => ({ ...current, selection }),
        preserveState: true,
        preserveScroll: true,
        preserveFlash: true,
    });
}

function photoSelection(url: string): Selection {
    return { ...currentSelection(), photo: props.photoKeys[url] ?? '' };
}

function choosePhoto(event: MouseEvent, url: string) {
    if (event.button !== 0 || event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return;
    event.preventDefault();
    if (url !== photo.value) visitSelection(photoSelection(url));
}
</script>
<template>
    <Head :title="product.seo_title || product.name">
        <meta
            v-if="product.seo_description"
            head-key="product-description"
            name="description"
            :content="product.seo_description"
        />
        <template v-if="publicOrigin">
            <link head-key="canonical" rel="canonical" :href="publicOrigin + path(productPath)" />
            <link
                v-for="code in enabled"
                :key="code"
                :head-key="'alternate-' + code"
                rel="alternate"
                :hreflang="code"
                :href="publicOrigin + path(productPath, code)"
            />
            <link
                head-key="alternate-default"
                rel="alternate"
                hreflang="x-default"
                :href="publicOrigin + path(productPath, primary)"
            />
        </template>
    </Head>
    <Link :href="path('/products')" class="w-fit text-sm font-medium text-brand-800 hover:underline"
        >← {{ text('Tutti i prodotti', 'All products') }}</Link
    >
    <div class="grid items-start gap-8 md:grid-cols-[minmax(0,1.15fr)_minmax(0,1fr)] lg:gap-14">
        <section class="grid min-w-0 gap-3" :aria-label="text('Galleria del prodotto', 'Product gallery')">
            <div
                class="grid place-items-center"
                :class="{ 'aspect-[4/3] rounded-2xl border border-sabbia-400/50 bg-white': !photo }"
            >
                <CatalogImage
                    v-if="photo"
                    :url="photo"
                    :photo="photoSizes[photo]"
                    slot-size="detail"
                    :alt="product.name"
                    class="h-auto max-h-[min(75vh,40rem)] w-auto max-w-full rounded-2xl"
                    fetchpriority="high"
                />
                <div v-else class="grid justify-items-center gap-2 text-sm text-zinc-500">
                    <Icon name="image" />{{ text('Immagine non disponibile', 'Image unavailable') }}
                </div>
            </div>
            <nav
                v-if="photos.length"
                class="flex flex-wrap gap-2"
                :aria-label="text('Immagini prodotto', 'Product photos')"
            >
                <a
                    v-for="(url, i) in photos"
                    :key="url"
                    :href="viewUrl(photoSelection(url))"
                    class="size-16 overflow-hidden rounded-lg border bg-white sm:size-20"
                    :class="
                        url === photo
                            ? 'border-brand-700 ring-2 ring-brand-700'
                            : 'border-zinc-200 hover:border-brand-500'
                    "
                    :aria-label="
                        text(`Mostra foto ${i + 1} di ${photos.length}`, `Show photo ${i + 1} of ${photos.length}`)
                    "
                    :aria-current="url === photo ? 'true' : undefined"
                    @click="choosePhoto($event, url)"
                >
                    <CatalogImage
                        :url="url"
                        :photo="photoSizes[url]"
                        slot-size="preview"
                        alt=""
                        class="size-full object-cover"
                        loading="lazy"
                    />
                </a>
            </nav>
        </section>
        <section class="grid min-w-0 gap-6">
            <header class="grid gap-2">
                <Link
                    v-if="brand"
                    :href="path(`/brands/${encodeURIComponent(brand.slug)}`)"
                    class="flex w-fit items-center gap-2 text-sm font-medium text-brand-800 hover:underline"
                >
                    <CatalogImage
                        v-if="brand.logo"
                        :url="brand.logo"
                        :photo="brand.logo_photo"
                        slot-size="compactBrand"
                        alt=""
                        class="h-8 w-14 object-scale-down"
                    />
                    {{ brand.name }}
                </Link>
                <p class="text-sm text-zinc-600">{{ text('Modello', 'Model') }} {{ product.model }}</p>
                <h1 class="store-display text-3xl font-semibold tracking-tight text-zinc-900 sm:text-4xl">
                    {{ product.name }}
                </h1>
            </header>
            <div
                class="flex flex-wrap items-baseline justify-between gap-3 border-y border-zinc-200 py-4"
                aria-live="polite"
            >
                <p v-if="price !== undefined" class="text-2xl font-semibold text-zinc-900">
                    <span v-if="axes.length && !variant" class="text-sm font-normal">{{ text('Da ', 'From ') }}</span
                    >{{ money(price) }}
                </p>
                <p class="text-sm">{{ availability }}</p>
                <p v-if="price !== undefined" class="basis-full text-sm text-zinc-600">
                    {{ text(`IVA ${rate}% inclusa`, `Includes ${rate}% VAT`)
                    }}<span v-if="details">
                        · {{ money(details.net) }} {{ text('imponibile', 'net') }} · {{ money(details.tax) }}
                        {{ text('IVA', 'VAT') }}</span
                    >
                </p>
                <p v-if="discountedUnit" class="basis-full text-sm font-medium text-brand-800">
                    {{ text('Prezzo unitario con sconto quantità', 'Unit price with quantity discount') }}
                </p>
            </div>
            <form
                v-if="taxDestinations.length > 1 || (axes.length && variants.length)"
                class="grid gap-4"
                method="get"
                :action="path(productPath)"
            >
                <input
                    v-if="selection.quantity !== firstQuantity"
                    type="hidden"
                    name="quantity"
                    :value="selection.quantity"
                />
                <FormSelect
                    v-if="taxDestinations.length > 1"
                    id="tax-destination"
                    name="country"
                    :label="text('Paese per il calcolo IVA', 'Country for VAT')"
                    :options="taxDestinations"
                    :model-value="tariff.country"
                    @update:model-value="changeCountry"
                />
                <template v-for="(axis, index) in variants.length ? axes : []" :key="axis.id">
                    <ColorChoices
                        v-if="axis.kind === 'color'"
                        :name="'value_' + axis.position"
                        :label="axis.name"
                        :values="available(index)"
                        :model-value="String(selection.values[axis.position - 1] || '')"
                        :disabled="axes.slice(0, index).some(({ position }) => !selection.values[position - 1])"
                        @update:model-value="choose(index, $event || '')"
                    />
                    <FormSelect
                        v-else
                        :id="'option-' + axis.id"
                        :name="'value_' + axis.position"
                        :label="axis.name"
                        :options="choices(index)"
                        :model-value="String(selection.values[axis.position - 1] || '')"
                        :disabled="axes.slice(0, index).some(({ position }) => !selection.values[position - 1])"
                        @update:model-value="choose(index, $event || '')"
                    />
                </template>
                <p v-if="variant" class="text-sm" aria-live="polite">SKU {{ variant.sku }}</p>
                <Button v-if="!enhanced" type="submit" variant="sabbia" class="justify-self-start">{{
                    text('Aggiorna selezione', 'Update selection')
                }}</Button>
            </form>
            <form
                v-if="canAdd"
                class="flex flex-wrap items-end gap-3"
                method="post"
                :action="path('/cart/items')"
                @submit="addToCart"
            >
                <input type="hidden" name="_token" :value="csrfToken" />
                <input type="hidden" name="product_id" :value="product.id" />
                <input type="hidden" name="variant_id" :value="variant?.id ?? 0" />
                <input type="hidden" name="country" :value="tariff.country" />
                <ModelInput
                    id="cart-quantity"
                    name="quantity"
                    v-model="cartForm.quantity"
                    :label="text('Quantità', 'Quantity')"
                    type="number"
                    :min="firstQuantity"
                    :step="packs"
                    max="999999"
                    :error="cartForm.errors.quantity || page.props.errors?.quantity"
                    @change="rememberQuantity"
                    required
                />
                <Button type="submit" icon="cart" :disabled="cartForm.processing">{{
                    text('Aggiungi al carrello', 'Add to cart')
                }}</Button>
                <Button
                    v-if="quantityPricing && !enhanced"
                    type="submit"
                    variant="sabbia"
                    :formaction="path(productPath + '/price' + viewQuery(selection))"
                    >{{ text('Aggiorna prezzo', 'Update price') }}</Button
                >
            </form>
            <div v-if="product.description" class="grid gap-2">
                <h2 class="font-semibold text-zinc-900">{{ text('Descrizione', 'Description') }}</h2>
                <RichContent :body="product.description" :rich="product.description_rich" />
            </div>
        </section>
    </div>
    <section
        v-if="specificationGroups.length"
        class="grid gap-4 rounded-2xl border border-zinc-200 bg-white p-5 sm:p-6"
    >
        <h2 class="text-xl font-semibold text-zinc-900">{{ text('Specifiche', 'Specifications') }}</h2>
        <section v-for="group in specificationGroups" :key="group.id" class="grid gap-2">
            <h3 class="font-semibold">{{ group.name }}</h3>
            <dl class="divide-y divide-zinc-100 text-sm">
                <div
                    v-for="item in group.values"
                    :key="item.attribute_id"
                    class="grid gap-1 py-2 sm:grid-cols-2 sm:gap-4"
                >
                    <dt class="text-zinc-600">{{ locale === 'en' ? item.name_en || item.name : item.name }}</dt>
                    <dd class="break-words">{{ locale === 'en' ? item.value_en || item.value : item.value }}</dd>
                </div>
            </dl>
        </section>
    </section>
    <section v-if="related.length" class="grid gap-3">
        <h2 class="text-xl font-semibold text-zinc-900">{{ text('Prodotti correlati', 'Related products') }}</h2>
        <ProductCards :cards="related" :country="tariff.country" />
    </section>
</template>
