<script setup lang="ts">
import { Head, Link, router, useForm, usePage } from '@inertiajs/vue3';
import { computed, onMounted, shallowRef, watch } from 'vue';
import Button from '../../../components/Button.vue';
import FormInput from '../../../components/FormInput.vue';
import RichContent from '../../../components/RichContent.vue';
import Icon from '../../../components/Icon.vue';
import FormSelect from '../../../components/FormSelect.vue';
import { useStoreMoney } from '../../../composables/storeMoney';
import { useStoreLanguage } from '../../../composables/storeLanguage';
import { type CatalogCard, type CatalogOption, type PublicBrand, type Specification } from '../../../types/catalog';
import type { PhotoPresentation } from '../../../components/catalog/photos';
import CatalogImage from '../../../components/catalog/CatalogImage.vue';
import ColorChoices from '../../../components/catalog/ColorChoices.vue';
import { compareValues } from '../../../components/catalog/sizes';
import ModuleView from '../../../components/ModuleView.vue';
import ModuleMount, { type ModuleExtension } from '../../../components/ModuleMount.vue';
import ProductCards from '../../../components/catalog/ProductCards.vue';

type Totals = { net: number; tax: number; gross: number };
type Offer = { totals: Totals; available: boolean; image: string };
type Variant = Offer & { id: number; sku: string; value_ids: number[] };
type Axis = CatalogOption & { position: number };
type Selection = { values: number[]; photo: string; quantity: number };
type UnitPreview = { variant_id: number; country: string; quantity: number; totals: Totals };
const { money, currency } = useStoreMoney();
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
    quantityLimits: Record<number, number>;
    configurator: unknown;
    configuratorViews?: ModuleExtension | null;
    productExtension?: ModuleExtension | null;
    brand: PublicBrand | null;
    specifications: Specification[];
    related: CatalogCard[];
    variants: Variant[];
    axes: Axis[];
    tariff: { country: string; basis_points: number };
    taxCountries: string[];
    defaultTaxCountry: string;
    minimumQuantity: number;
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
function selectedVariant(values: number[]) {
    return props.axes.length && values.length === props.axes.length
        ? props.variants.find((v) => values.every((value, i) => v.value_ids[i] === value))
        : undefined;
}
const variant = computed(() => selectedVariant(props.selection.values));
const maximum = computed(() => props.quantityLimits?.[variant.value?.id ?? 0]);
const limited = shallowRef(false);
const quantityError = shallowRef('');
const quantityRules = computed(() => {
    const rules = [];
    if (props.minimumQuantity > 1)
        rules.push(text(`Minimo ${props.minimumQuantity} pezzi`, `Minimum ${props.minimumQuantity} pieces`));
    if (props.packs > 1) rules.push(text(`Confezioni da ${props.packs} pezzi`, `Packs of ${props.packs}`));
    return rules.join(' · ');
});

function updateQuantity(event: Event) {
    const field = event.target as HTMLInputElement;
    quantityError.value = '';
    const limit = maximum.value;
    limited.value = limit != null && field.valueAsNumber > limit;
    if (limited.value) field.value = String(limit);
    cartForm.quantity = Number.isFinite(field.valueAsNumber) ? field.valueAsNumber : null;
}

function showQuantityError(event: Event) {
    const field = event.target as HTMLInputElement;
    if (field.validity.rangeOverflow) {
        quantityError.value = text(`Inserisci al massimo ${field.max} pezzi.`, `Enter at most ${field.max} pieces.`);
    } else if (props.packs > 1) {
        quantityError.value = text(
            `Inserisci almeno ${props.firstQuantity} pezzi, in multipli di ${props.packs}.`,
            `Enter at least ${props.firstQuantity} pieces in multiples of ${props.packs}.`,
        );
    } else {
        quantityError.value = text(
            `Inserisci un numero intero di almeno ${props.firstQuantity}.`,
            `Enter a whole number of at least ${props.firstQuantity}.`,
        );
    }
    field.focus();
}

watch(maximum, (limit) => {
    limited.value = false;
    quantityError.value = '';
    if (limit && cartForm.quantity != null && cartForm.quantity > limit) {
        cartForm.quantity = limit;
        limited.value = true;
    }
});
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
const entities: Record<string, string> = { amp: '&', lt: '<', gt: '>', quot: '"', '#39': "'", nbsp: ' ' };
const excerpt = computed(() => {
    const plain = props.product.description
        .replace(/<[^>]*>/g, ' ')
        .replace(/&(amp|lt|gt|quot|#39|nbsp);/g, (_, name: string) => entities[name]!)
        .replace(/\s+/g, ' ')
        .trim();
    return plain.length > 240 ? plain.slice(0, 240).replace(/\s+\S*$/, '') + '…' : plain;
});
const basePhoto = computed(() => props.product.image || props.gallery[0] || '');
// A partial choice, such as a colour without a size yet, shows the photo of its first matching variant.
const choicePhoto = computed(() => {
    if (variant.value?.image) return variant.value.image;
    const chosen = props.selection.values;
    if (!chosen.some(Boolean)) return '';
    const color = props.axes.find((axis) => axis.kind === 'color');
    const colorId = color && chosen[color.position - 1];
    return (
        props.variants.find((v) => v.image && chosen.every((value, i) => !value || v.value_ids[i] === value))?.image ||
        (colorId && color?.colorPhotos?.[colorId]) ||
        ''
    );
});
const colorNames = computed(() => {
    const names = new Map<string, string>();
    for (const axis of props.axes) {
        if (!axis.colorPhotos) continue;
        for (const value of axis.values ?? []) {
            const url = axis.colorPhotos[value.id];
            if (!url) continue;
            const previous = names.get(url);
            names.set(url, previous ? `${previous} / ${value.name}` : value.name);
        }
    }
    return names;
});
const photos = computed(() => {
    const urls = [props.product.image, ...props.gallery];
    if (colorNames.value.size) urls.push(choicePhoto.value);
    else urls.unshift(choicePhoto.value);
    return [...new Set(urls.filter(Boolean))];
});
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
                'gallery',
                'photoSizes',
                'photoKeys',
                'selection',
                'unitPreview',
                'quantityPricing',
                'quantityLimits',
                'configurator',
                'productExtension',
                'configuratorViews',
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
    if (!(variant.value?.available ?? props.product.available)) return text('Esaurito', 'Out of stock');
    if (maximum.value === 0) return text('Non puoi aggiungere altri pezzi', 'No more pieces can be added');
    if (maximum.value != null) return text(`Disponibili ${maximum.value}`, `Available ${maximum.value}`);
    return text('Disponibile', 'In stock');
});
const canAdd = computed(
    () => maximum.value !== 0 && (props.axes.length ? variant.value?.available : props.product.available),
);
function addToCart(event: SubmitEvent) {
    if (event.submitter?.hasAttribute('formaction')) return;
    event.preventDefault();
    if (!(event.currentTarget as HTMLFormElement).checkValidity()) return;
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
    return (axis.values ?? [])
        .filter((opt) => candidates.some((v) => v.value_ids[axis.position - 1] === opt.id))
        .sort((a, b) => compareValues(a, b, locale.value));
}
function choose(index: number, value: string) {
    const values = props.axes.map(() => 0);
    for (const axis of props.axes.slice(0, index)) {
        values[axis.position - 1] = props.selection.values[axis.position - 1] || 0;
    }
    values[props.axes[index]!.position - 1] = Number(value);
    while (values.length && !values.at(-1)) values.pop();
    const selection = { ...currentSelection(), values, photo: '' };
    const next = selectedVariant(values);
    const limit = next && props.quantityLimits?.[next.id];
    if (limit) selection.quantity = Math.min(selection.quantity, limit);
    limited.value = false;
    quantityError.value = '';
    visitSelection(selection);
}

function currentSelection(): Selection {
    const quantity = cartForm.quantity;
    const valid =
        quantity !== null &&
        Number.isInteger(quantity) &&
        quantity >= props.firstQuantity &&
        quantity % props.packs === 0 &&
        quantity <= (maximum.value ?? 999999);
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
    <nav class="text-sm" :aria-label="text('Percorso', 'Breadcrumb')">
        <ol class="flex flex-wrap items-center gap-1.5 text-zinc-500">
            <li><Link :href="path('/')" class="hover:text-zinc-900">{{ text('Home', 'Home') }}</Link></li>
            <li aria-hidden="true">›</li>
            <li>
                <Link :href="path('/products')" class="hover:text-zinc-900">{{ text('Prodotti', 'Products') }}</Link>
            </li>
            <li aria-hidden="true">›</li>
            <li class="font-medium text-zinc-900" aria-current="page">{{ product.name }}</li>
        </ol>
    </nav>
    <div class="grid items-start gap-8 md:grid-cols-[minmax(0,1fr)_minmax(0,1fr)] lg:gap-12">
        <section
            class="grid min-w-0 gap-3 md:sticky md:top-32"
            :aria-label="text('Galleria del prodotto', 'Product gallery')"
        >
            <div
                class="grid aspect-square grid-cols-[minmax(0,1fr)] grid-rows-[minmax(0,1fr)] place-items-center rounded-3xl border border-zinc-200 bg-white p-4"
            >
                <CatalogImage
                    v-if="photo"
                    :url="photo"
                    :photo="photoSizes[photo]"
                    slot-size="detail"
                    :alt="product.name"
                    class="size-full min-h-0 min-w-0 object-contain"
                    fetchpriority="high"
                />
                <div v-else class="grid justify-items-center gap-2 text-sm text-zinc-500">
                    <Icon name="image" />{{ text('Immagine non disponibile', 'Image unavailable') }}
                </div>
            </div>
            <nav
                v-if="photos.length > 1"
                class="-m-1 flex gap-2 overflow-x-auto p-1"
                :aria-label="text('Immagini prodotto', 'Product photos')"
            >
                <a
                    v-for="(url, i) in photos"
                    :key="url"
                    :href="viewUrl(photoSelection(url))"
                    class="flex w-16 shrink-0 flex-col items-center gap-1 rounded-xl sm:w-20"
                    :aria-label="
                        colorNames.get(url) ||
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
                        class="size-16 shrink-0 rounded-xl border bg-white object-contain p-1 sm:size-20"
                        :class="
                            url === photo
                                ? 'border-mare-600 ring-2 ring-mare-600'
                                : 'border-zinc-200 hover:border-zinc-400'
                        "
                        loading="lazy"
                    />
                    <span
                        v-if="colorNames.has(url)"
                        class="w-full text-center text-xs leading-tight wrap-anywhere text-zinc-700"
                        >{{ colorNames.get(url) }}</span
                    >
                </a>
            </nav>
        </section>
        <section class="grid min-w-0 gap-6">
            <header class="grid gap-3">
                <div class="flex flex-wrap items-center justify-between gap-3">
                    <Link
                        v-if="brand"
                        :href="path(`/brands/${encodeURIComponent(brand.slug)}`)"
                        class="flex w-fit items-center gap-2 text-xs font-semibold tracking-wider text-mare-800 uppercase hover:underline"
                    >
                        <CatalogImage
                            v-if="brand.logo"
                            :url="brand.logo"
                            :photo="brand.logo_photo"
                            slot-size="compactBrand"
                            alt=""
                            class="h-7 w-12 object-scale-down"
                        />
                        {{ brand.name }}
                    </Link>
                    <span class="rounded-md bg-zinc-100 px-2 py-1 text-xs font-medium text-zinc-600"
                        >{{ text('Cod.', 'Code') }} {{ product.model }}</span
                    >
                </div>
                <h1 class="store-display text-3xl font-bold tracking-tight text-zinc-950 sm:text-4xl">
                    {{ product.name }}
                </h1>
                <p v-if="excerpt" class="text-sm leading-relaxed text-zinc-600">
                    {{ excerpt }}
                    <a href="#product-details" class="font-semibold whitespace-nowrap text-mare-600 hover:underline">{{
                        text('Leggi tutto', 'Read more')
                    }}</a>
                </p>
            </header>
            <ModuleView
                v-if="configuratorViews && configurator"
                :extension="configuratorViews"
                view="examples"
                :data="{ catalog: configurator }"
            />
            <form
                v-if="taxDestinations.length > 1 || (axes.length && variants.length)"
                class="grid gap-5"
                method="get"
                :action="path(productPath)"
            >
                <input
                    v-if="selection.quantity !== firstQuantity"
                    type="hidden"
                    name="quantity"
                    :value="selection.quantity"
                />
                <ColorChoices
                    v-for="(axis, index) in variants.length ? axes : []"
                    :key="axis.id"
                    :name="'value_' + axis.position"
                    :label="axis.name"
                    :values="available(index)"
                    :model-value="String(selection.values[axis.position - 1] || '')"
                    :disabled="axes.slice(0, index).some(({ position }) => !selection.values[position - 1])"
                    @update:model-value="choose(index, $event || '')"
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
                <Button v-if="!enhanced" type="submit" variant="sabbia" class="justify-self-start">{{
                    text('Aggiorna selezione', 'Update selection')
                }}</Button>
            </form>
            <div class="grid gap-4 rounded-2xl border border-zinc-200 bg-zinc-50 p-4 sm:p-5">
                <div class="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1" aria-live="polite">
                    <p v-if="price !== undefined" class="text-2xl font-semibold text-zinc-950 tabular-nums">
                        <span v-if="axes.length && !variant" class="text-sm font-normal">{{
                            text('Da ', 'From ')
                        }}</span
                        >{{ money(price) }}
                    </p>
                    <p class="flex items-center gap-1.5 text-sm font-medium">
                        <span
                            aria-hidden="true"
                            class="size-2 rounded-full"
                            :class="canAdd ? 'bg-emerald-500' : 'bg-zinc-400'"
                        />{{ availability }}
                    </p>
                    <p v-if="price !== undefined" class="basis-full text-xs text-zinc-600">
                        {{ text(`IVA ${rate}% inclusa`, `Includes ${rate}% VAT`)
                        }}<span v-if="details">
                            · {{ money(details.net) }} {{ text('imponibile', 'net') }} · {{ money(details.tax) }}
                            {{ text('IVA', 'VAT') }}</span
                        ><span v-if="variant"> · SKU {{ variant.sku }}</span>
                    </p>
                    <p v-if="discountedUnit" class="basis-full text-xs font-medium text-mare-800">
                        {{ text('Prezzo unitario con sconto quantità', 'Unit price with quantity discount') }}
                    </p>
                </div>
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
                    <FormInput
                        id="cart-quantity"
                        name="quantity"
                        :value="cartForm.quantity ?? ''"
                        @input="updateQuantity"
                        :label="text('Quantità', 'Quantity')"
                        type="number"
                        :min="firstQuantity"
                        :step="packs"
                        :max="maximum ?? 999999"
                        class="w-28"
                        :error="quantityError || cartForm.errors.quantity || page.props.errors?.quantity"
                        @invalid.prevent="showQuantityError"
                        @change="rememberQuantity"
                        required
                    />
                    <Button
                        type="submit"
                        :variant="configuratorViews && configurator ? 'secondary' : 'primary'"
                        icon="cart"
                        :disabled="cartForm.processing"
                        >{{ text('Aggiungi al carrello', 'Add to cart') }}</Button
                    >
                    <Button
                        v-if="quantityPricing && !enhanced"
                        type="submit"
                        variant="sabbia"
                        :formaction="path(productPath + '/price' + viewQuery(selection))"
                        >{{ text('Aggiorna prezzo', 'Update price') }}</Button
                    >
                    <p v-if="quantityRules" class="basis-full text-sm text-zinc-600">{{ quantityRules }}</p>
                    <p v-if="limited" role="status" class="basis-full text-sm font-medium text-amber-800">
                        {{ text('Limite raggiunto', 'Limit reached') }} · {{ maximum }}
                    </p>
                </form>
                <ModuleView v-if="configuratorViews && configurator" :extension="configuratorViews" view="link" />
            </div>
        </section>
    </div>
    <section
        v-if="
            product.model ||
            (axes.length && variants.length) ||
            product.description ||
            specificationGroups.length ||
            brand
        "
        id="product-details"
        class="grid scroll-mt-32 gap-6 rounded-3xl border border-zinc-200 bg-white p-5 sm:p-8 lg:grid-cols-[minmax(0,1.4fr)_minmax(0,1fr)] lg:gap-10"
    >
        <div v-if="product.description" class="grid content-start gap-3">
            <h2 class="text-xl font-semibold text-zinc-950">{{ text('Descrizione', 'Description') }}</h2>
            <RichContent :body="product.description" :rich="product.description_rich" />
        </div>
        <div class="grid content-start gap-3">
            <h2 class="text-xl font-semibold text-zinc-950">{{ text('Scheda tecnica', 'Specifications') }}</h2>
            <dl class="divide-y divide-zinc-100 overflow-hidden rounded-xl border border-zinc-200 text-sm">
                <div class="grid grid-cols-[minmax(0,2fr)_minmax(0,3fr)] gap-4 px-4 py-2.5">
                    <dt class="text-zinc-600">{{ text('Codice articolo', 'Item code') }}</dt>
                    <dd class="font-medium break-words">{{ product.model }}</dd>
                </div>
                <div v-if="brand" class="grid grid-cols-[minmax(0,2fr)_minmax(0,3fr)] gap-4 px-4 py-2.5">
                    <dt class="text-zinc-600">{{ text('Produttore', 'Manufacturer') }}</dt>
                    <dd class="font-medium break-words">{{ brand.name }}</dd>
                </div>
                <div
                    v-for="axis in variants.length ? axes : []"
                    :key="'axis-' + axis.id"
                    class="grid grid-cols-[minmax(0,2fr)_minmax(0,3fr)] gap-4 px-4 py-2.5"
                >
                    <dt class="text-zinc-600">{{ axis.name }}</dt>
                    <dd class="break-words">
                        {{
                            (axis.values ?? [])
                                .filter((v) => variants.some((item) => item.value_ids[axis.position - 1] === v.id))
                                .sort((a, b) => compareValues(a, b, locale))
                                .map((v) => v.name)
                                .join(', ')
                        }}
                    </dd>
                </div>
                <template v-for="group in specificationGroups" :key="group.id">
                    <div class="bg-zinc-50 px-4 py-2 text-xs font-semibold tracking-wider text-zinc-700 uppercase">
                        {{ group.name }}
                    </div>
                    <div
                        v-for="item in group.values"
                        :key="item.attribute_id"
                        class="grid grid-cols-[minmax(0,2fr)_minmax(0,3fr)] gap-4 px-4 py-2.5"
                    >
                        <dt class="text-zinc-600">{{ locale === 'en' ? item.name_en || item.name : item.name }}</dt>
                        <dd class="break-words">{{ locale === 'en' ? item.value_en || item.value : item.value }}</dd>
                    </div>
                </template>
            </dl>
        </div>
    </section>
    <ModuleMount
        v-if="productExtension"
        surface="product"
        :extension="productExtension"
        :locale="locale"
        :theme="page.props.storeStyle?.theme_id ?? 'default'"
        :model="product.model"
        :variants="variants.length"
        @refresh="router.reload({ only: ['productExtension'] })"
    />
    <ModuleView
        v-if="configuratorViews && configurator"
        id="product-quote"
        :key="product.id"
        class="scroll-mt-32"
        :extension="configuratorViews"
        view="wizard"
        :data="{
            productId: product.id,
            catalog: configurator,
            endpoint: path(productPath + '/quote'),
            csrfToken,
            currency,
            locale,
            country: tariff.country,
            axes,
            variants,
            firstQuantity,
            packs,
            selectedValues: selection.values,
            cartQuantity: page.props.cartQuantity,
            productName: product.name,
            productCode: product.model,
            productImage: photo || undefined,
            productPhoto: photo ? photoSizes[photo] : undefined,
        }"
    />

    <section v-if="related.length" class="grid gap-3">
        <h2 class="text-xl font-semibold text-zinc-900">{{ text('Prodotti correlati', 'Related products') }}</h2>
        <ProductCards :cards="related" :country="tariff.country" />
    </section>
</template>
