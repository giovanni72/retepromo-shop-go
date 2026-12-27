<script setup lang="ts">
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import quoteMessages from '../../../../translations/ui/quote.json';
import messagesIT from '../../../../translations/ui/shop.json';

import { Link, router, useForm, usePage } from '@inertiajs/vue3';
import { assistantIdentity } from '../../../types/assistantIdentity';
import { useRemoDock } from '../../../composables/remoDock';
import { computed, onMounted, shallowRef, watch, watchEffect, onBeforeUnmount } from 'vue';
import Button from '../../../components/Button.vue';
import DocumentDownload from '../../../components/DocumentDownload.vue';
import PurchaseQuantity from '../../../components/catalog/PurchaseQuantity.vue';
import RichContent from '../../../components/RichContent.vue';
import Icon from '../../../components/Icon.vue';
import FormSelect from '../../../components/FormSelect.vue';
import PriceAmount from '../../../components/PriceAmount.vue';
import { useStoreMoney } from '../../../composables/storeMoney';
import { useStoreLanguage } from '../../../composables/storeLanguage';
import { type CatalogCard, type CatalogOption, type PublicBrand, type Specification } from '../../../types/catalog';
import type { PhotoPresentation } from '../../../components/catalog/photos';
import ProductBadges from '../../../components/catalog/ProductBadges.vue';
import CatalogImage from '../../../components/catalog/CatalogImage.vue';
import ProductPhotoViewer from '../../../components/catalog/ProductPhotoViewer.vue';
import ColorChoices from '../../../components/catalog/ColorChoices.vue';
import { compareValues } from '../../../components/catalog/sizes';
import ModuleView from '../../../components/ModuleView.vue';
import ModuleMount, { type ModuleExtension } from '../../../components/ModuleMount.vue';
import ProductCards from '../../../components/catalog/ProductCards.vue';

const tr = useInterfaceLanguage(messagesIT);
type Totals = { net: number; tax: number; gross: number };
type Offer = {
    original_net: number;
    original: number;
    sale_bp: number;
    totals: Totals;
    available: boolean;
    image: string;
};
type Variant = Offer & { id: number; sku: string; value_ids: number[] };
type Axis = CatalogOption & { position: number };
type Selection = { values: number[]; photo: string; quantity: number };
type UnitPreview = { variant_id: number; country: string; quantity: number; totals: Totals };
const { priceParts, currency } = useStoreMoney();
const { locale, path, text } = useStoreLanguage();
const page = usePage();

const props = defineProps<{
    product: Offer & {
        from_quantity?: number;
        best_seller: boolean;
        sale_range: boolean;
        promo: boolean;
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
    configurator: { minimum: number | null } | null;
    nativeQuote?: Record<string, string>;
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
const quoteText = useInterfaceLanguage(quoteMessages, 'configurator');
const dock = useRemoDock();
const dual = computed(() => !!(dock.assist && dock.classic && props.variants.length));
const quoteArea = shallowRef<HTMLElement>();
watchEffect((cleanup) => {
    const area = quoteArea.value;
    if (!area || !dual.value) return;
    const header = document.querySelector('.store-header');
    if (!header) return;
    const adjust = () => area.style.setProperty('--quote-top', header.getBoundingClientRect().height + 'px');
    const observer = new ResizeObserver(adjust);
    observer.observe(header);
    adjust();
    cleanup(() => observer.disconnect());
});
function connectQuote(api: typeof dock.classic) {
    dock.classic = api;
}
function startRemo() {
    const { name, slug, image, model } = props.product;
    void dock.assist?.({ name, slug, image, model, brand_name: props.brand?.name ?? '' });
}
const host = shallowRef<HTMLElement>();
const assisted = computed(() => !!host.value && dock.selected === props.product.slug);
const galleryPhoto = shallowRef('');
watchEffect(() => {
    dock.host = host.value ?? null;
    dock.slug = props.product.slug;
    dock.country = props.tariff.country;
    dock.printable = props.configurator?.minimum != null;
});
onBeforeUnmount(() => {
    if (dock.host === host.value) {
        dock.host = null;
        dock.slug = '';
        dock.error = '';
        dock.country = '';
    }
});
watch(
    () => [dock.photo, assisted.value],
    () => {
        galleryPhoto.value = '';
    },
);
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
const previewAddress = computed(() =>
    !props.quantityPricing || (props.axes.length && !variant.value)
        ? ''
        : priceUrl(variant.value?.id ?? 0, props.selection.quantity, props.tariff.country),
);
const loadedPreview = shallowRef<{ url: string; totals: Totals | null }>();
const enhanced = shallowRef(false);
const quantityUnit = computed(() => {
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
    if (assisted.value && dock.photo) urls.push(dock.photo);
    if (colorNames.value.size) urls.push(choicePhoto.value);
    else urls.unshift(choicePhoto.value);
    return [...new Set(urls.filter(Boolean))];
});
const photo = computed(
    () =>
        (assisted.value && (galleryPhoto.value || dock.photo)) ||
        photos.value.find((url) => props.photoKeys[url] === props.selection.photo) ||
        choicePhoto.value ||
        basePhoto.value,
);
const viewerOpen = shallowRef(false);
const photoIndex = computed(() => photos.value.indexOf(photo.value));
const photoCount = computed(() =>
    tr('Photo :value0 of :value1', { value0: photoIndex.value + 1, value1: photos.value.length }),
);
const adjacentPhotos = computed(() => {
    const urls = photos.value;
    const index = photoIndex.value;
    if (urls.length < 2 || index < 0) return;

    return {
        previous: urls.at(index - 1)!,
        next: urls[(index + 1) % urls.length]!,
    };
});
const thumbnailTrack = shallowRef<HTMLElement>();
const thumbnailList = shallowRef<HTMLElement>();
const thumbnailOverflow = shallowRef(false);
const canScrollLeft = shallowRef(false);
const canScrollRight = shallowRef(false);
let selectedInView = true;

function updateThumbnailPosition(revealSelected: boolean) {
    const track = thumbnailTrack.value;
    if (!track) return;

    const selected = track.querySelector<HTMLElement>('[aria-current="true"]');
    if (selected) {
        const left = selected.offsetLeft - track.scrollLeft;
        const right = left + selected.offsetWidth - track.clientWidth;
        selectedInView = left >= 0 && right <= 0;
        if (revealSelected && !selectedInView) {
            track.scrollBy({ left: left < 0 ? left : right, behavior: 'instant' });
            selectedInView = true;
        }
    }

    canScrollLeft.value = track.scrollLeft > 1;
    canScrollRight.value = track.scrollWidth - track.clientWidth - track.scrollLeft > 1;
}

watchEffect(
    (cleanup) => {
        const nav = thumbnailTrack.value?.parentElement;
        const list = thumbnailList.value;
        if (!nav || !list || typeof ResizeObserver === 'undefined') return;

        const measure = () => {
            thumbnailOverflow.value = list.offsetWidth > nav.clientWidth;
            // Keep the selection visible on resize unless the customer scrolled away from it.
            updateThumbnailPosition(selectedInView);
        };
        const observer = new ResizeObserver(measure);
        observer.observe(nav);
        observer.observe(list);
        measure();
        cleanup(() => observer.disconnect());
    },
    { flush: 'post' },
);

watch([photo, photos, thumbnailOverflow], () => updateThumbnailPosition(true), { flush: 'post' });

function scrollThumbnails(direction: -1 | 1) {
    const track = thumbnailTrack.value;
    if (!track) return;

    track.scrollBy({
        left: direction * track.clientWidth,
        behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'instant' : 'smooth',
    });
}
const original = computed(() => variant.value?.original ?? props.product.original);
const price = computed(
    () =>
        quantityUnit.value?.gross ??
        variant.value?.totals.gross ??
        (!props.axes.length || props.variants.length ? props.product.totals.gross : undefined),
);
const details = computed(() => quantityUnit.value ?? variant.value?.totals ?? props.product.totals);
const rate = computed(() =>
    new Intl.NumberFormat(locale.value, { maximumFractionDigits: 2 }).format(props.tariff.basis_points / 100),
);
const taxDestinations = computed(() => {
    const names = new Intl.DisplayNames(locale.value, { type: 'region' });
    return [...new Set([props.defaultTaxCountry, ...props.taxCountries, props.tariff.country])].map((value) => ({
        value,
        label: value ? (names.of(value) ?? value) : tr('Base tax rate'),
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
        if (!props.variants.length) return tr('Unavailable');
        if (props.product.available) return tr('Select a variant');
    }
    if (!(variant.value?.available ?? props.product.available)) return tr('Out of stock');
    if (maximum.value === 0) return tr('No more pieces can be added');
    if (maximum.value != null) return tr('Available :value0', { value0: maximum.value });
    return tr('In stock');
});
const canAdd = computed(
    () => maximum.value !== 0 && (props.axes.length ? variant.value?.available : props.product.available),
);
function addToCart(event: SubmitEvent) {
    if (event.submitter?.hasAttribute('formaction')) return;
    event.preventDefault();
    if (page.props.catalogOperator || !(event.currentTarget as HTMLFormElement).checkValidity()) return;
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
    selectPhoto(url);
}

function selectPhoto(url: string) {
    if (assisted.value) {
        galleryPhoto.value = url;
        return;
    }
    if (url !== photo.value) visitSelection(photoSelection(url));
}
</script>
<template>
    <nav class="text-sm" :aria-label="tr('Breadcrumb [2]')">
        <ol class="flex flex-wrap items-center gap-1.5 text-zinc-500">
            <li><Link :href="path('/')" class="hover:text-zinc-900">{{ text('Home', 'Home') }}</Link></li>
            <li aria-hidden="true">›</li>
            <li>
                <Link :href="path('/products')" class="hover:text-zinc-900">{{ tr('Products') }}</Link>
            </li>
            <li aria-hidden="true">›</li>
            <li class="font-medium text-zinc-900" aria-current="page">{{ product.name }}</li>
        </ol>
    </nav>
    <div class="grid items-start gap-8 md:grid-cols-[minmax(0,1fr)_minmax(0,1fr)] lg:gap-12">
        <section class="grid min-w-0 gap-3 md:sticky md:top-32" :aria-label="tr('Product gallery')">
            <div
                class="relative grid aspect-square grid-cols-[minmax(0,1fr)] grid-rows-[minmax(0,1fr)] place-items-center rounded-3xl border border-zinc-200 bg-white p-4"
            >
                <button
                    v-if="photo"
                    type="button"
                    :disabled="!enhanced"
                    aria-haspopup="dialog"
                    :aria-label="tr('Enlarge image of ') + product.name"
                    class="relative size-full min-h-0 min-w-0 rounded-xl enabled:cursor-zoom-in focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-mare-600"
                    @click="viewerOpen = true"
                >
                    <CatalogImage
                        :url="photo"
                        :photo="photoSizes[photo]"
                        slot-size="detail"
                        :alt="product.name"
                        class="size-full object-contain"
                        fetchpriority="high"
                    />
                    <span
                        v-if="enhanced"
                        class="absolute right-0 bottom-0 grid size-9 place-items-center rounded-full border border-zinc-200 bg-white/95 text-zinc-700 shadow-sm"
                    >
                        <Icon name="expand" size="md" />
                    </span>
                </button>
                <div v-else class="grid justify-items-center gap-2 text-sm text-zinc-500">
                    <Icon name="image" />{{ tr('Image unavailable') }}
                </div>
                <ProductBadges
                    :best-seller="product.best_seller"
                    :promo="product.promo"
                    :sale-bp="variant?.sale_bp ?? product.sale_bp"
                    :range="!!axes.length && !variant && product.sale_range"
                    detail
                />
                <template v-if="adjacentPhotos">
                    <a
                        v-for="(url, direction) in adjacentPhotos"
                        :key="direction"
                        :href="viewUrl(photoSelection(url))"
                        :aria-label="direction === 'previous' ? tr('Previous photo') : tr('Next photo')"
                        class="absolute top-1/2 grid size-10 -translate-y-1/2 place-items-center rounded-full border border-zinc-200 bg-white/95 text-zinc-700 shadow-sm transition-colors hover:border-mare-600 hover:bg-white hover:text-mare-800 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-mare-600 sm:size-11"
                        :class="direction === 'previous' ? 'left-2 sm:left-4' : 'right-2 sm:right-4'"
                        @click="choosePhoto($event, url)"
                    >
                        <Icon name="chevron-down" :class="direction === 'previous' ? 'rotate-90' : '-rotate-90'" />
                    </a>
                    <span role="status" class="sr-only">
                        {{ photoCount }}
                        {{ colorNames.get(photo) }}
                    </span>
                </template>
            </div>
            <ProductPhotoViewer
                v-if="viewerOpen && photo"
                :photo="photo"
                :name="product.name"
                :counter="photoCount"
                :color="colorNames.get(photo)"
                :adjacent="adjacentPhotos"
                @select="selectPhoto"
                @close="viewerOpen = false"
            />
            <nav
                v-if="photos.length > 1"
                class="flex min-w-0 items-start justify-between gap-2"
                :aria-label="tr('Product photos')"
            >
                <button
                    v-if="thumbnailOverflow"
                    type="button"
                    :aria-label="tr('Scroll product photos left')"
                    :disabled="!canScrollLeft"
                    class="mt-4 grid size-10 shrink-0 place-items-center rounded-full border border-zinc-200 bg-white text-zinc-700 enabled:hover:border-mare-600 enabled:hover:text-mare-800 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-mare-600 disabled:opacity-40 sm:mt-6"
                    @click="scrollThumbnails(-1)"
                >
                    <Icon name="chevron-down" class="rotate-90" />
                </button>
                <div
                    ref="thumbnailTrack"
                    class="relative min-w-0 flex-1 overflow-x-auto overscroll-x-contain [--thumb-step:4.5rem] sm:[--thumb-step:5.5rem]"
                    :class="{ 'thumbnail-pages': thumbnailOverflow }"
                    @scroll.passive="updateThumbnailPosition(false)"
                >
                    <div ref="thumbnailList" class="flex w-max">
                        <a
                            v-for="(url, i) in photos"
                            :key="url"
                            :href="viewUrl(photoSelection(url))"
                            class="flex w-(--thumb-step) shrink-0 snap-start flex-col items-center gap-1 rounded-xl p-1"
                            :aria-label="
                                colorNames.get(url) ||
                                tr('Show photo :value0 of :value1', { value0: i + 1, value1: photos.length })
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
                    </div>
                </div>
                <button
                    v-if="thumbnailOverflow"
                    type="button"
                    :aria-label="tr('Scroll product photos right')"
                    :disabled="!canScrollRight"
                    class="mt-4 grid size-10 shrink-0 place-items-center rounded-full border border-zinc-200 bg-white text-zinc-700 enabled:hover:border-mare-600 enabled:hover:text-mare-800 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-mare-600 disabled:opacity-40 sm:mt-6"
                    @click="scrollThumbnails(1)"
                >
                    <Icon name="chevron-down" class="-rotate-90" />
                </button>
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
                        >{{ tr('Code [2]') }} {{ product.model }}</span
                    >
                </div>
                <h1 class="store-display text-3xl font-bold tracking-tight text-zinc-950 sm:text-4xl">
                    {{ product.name }}
                </h1>
                <p v-if="excerpt" class="text-sm leading-relaxed text-zinc-600">
                    {{ excerpt }}
                    <a href="#product-details" class="font-semibold whitespace-nowrap text-mare-600 hover:underline">{{
                        tr('Read more')
                    }}</a>
                </p>
            </header>
            <ModuleView
                v-if="configuratorViews && configurator"
                :extension="configuratorViews"
                view="examples"
                :native-html="nativeQuote?.examples"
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
                    :label="tr('Country for VAT')"
                    :options="taxDestinations"
                    :model-value="tariff.country"
                    @update:model-value="changeCountry"
                />
                <Button v-if="!enhanced" type="submit" variant="sabbia" class="justify-self-start">{{
                    tr('Update selection')
                }}</Button>
            </form>
            <div class="grid gap-4 rounded-2xl border border-zinc-200 bg-zinc-50 p-4 sm:p-5">
                <div class="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1" aria-live="polite">
                    <p v-if="price !== undefined" class="text-xl font-semibold text-zinc-950 tabular-nums">
                        <span v-if="axes.length && !variant" class="text-sm font-normal">{{ tr('From ') }}</span
                        ><del v-if="original > price && !quantityUnit" class="mr-2 text-sm font-normal text-zinc-500"
                            ><PriceAmount
                                :parts="priceParts(variant?.original_net ?? product.original_net, original)" /></del
                        ><PriceAmount :parts="priceParts(details.net, price)" />
                        <span v-if="!variant && product.from_quantity" class="text-sm font-normal">
                            {{ tr('for') }} {{ product.from_quantity }} {{ tr('pcs') }}
                        </span>
                    </p>
                    <p class="flex items-center gap-1.5 text-sm font-medium">
                        <span
                            aria-hidden="true"
                            class="size-2 rounded-full"
                            :class="canAdd ? 'bg-emerald-500' : 'bg-zinc-400'"
                        />{{ availability }}
                    </p>
                    <p v-if="price !== undefined" class="basis-full text-xs text-zinc-600">
                        {{ tr('VAT :value0%', { value0: rate }) }}<span v-if="variant"> · SKU {{ variant.sku }}</span>
                    </p>
                    <p v-if="quantityUnit" class="basis-full text-xs font-medium text-mare-800">
                        {{ tr('Unit price for this quantity') }}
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
                    <PurchaseQuantity
                        :key="variant?.id"
                        id="cart-quantity"
                        v-model="cartForm.quantity"
                        :minimum-quantity="minimumQuantity"
                        :first-quantity="firstQuantity"
                        :packs="packs"
                        :maximum="maximum"
                        :error="cartForm.errors.quantity || page.props.errors?.quantity"
                        @change="rememberQuantity"
                    >
                        <Button
                            v-if="!page.props.catalogOperator"
                            type="submit"
                            :variant="configuratorViews && configurator ? 'secondary' : 'primary'"
                            icon="cart"
                            :disabled="cartForm.processing"
                            >{{ tr('Add to cart') }}</Button
                        >
                        <Button
                            v-if="quantityPricing && !enhanced"
                            type="submit"
                            variant="sabbia"
                            :formaction="path(productPath + '/price' + viewQuery(selection))"
                            >{{ tr('Update price') }}</Button
                        >
                        <DocumentDownload
                            :endpoint="path(productPath + '/quote.pdf')"
                            :token="csrfToken"
                            filename="quote.pdf"
                            :disabled="!cartForm.quantity || price == null"
                            :payload="{
                                variant_id: variant?.id ?? 0,
                                quantity: cartForm.quantity,
                                country: tariff.country,
                                currency,
                                unit_gross: String(price),
                            }"
                        >
                            {{ tr('Quote PDF') }}
                        </DocumentDownload>
                    </PurchaseQuantity>
                </form>
                <ModuleView
                    v-if="configuratorViews && configurator"
                    :extension="configuratorViews"
                    view="link"
                    :native-html="nativeQuote?.link"
                />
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
            <h2 class="text-xl font-semibold text-zinc-950">{{ tr('Description') }}</h2>
            <RichContent :body="product.description" :rich="product.description_rich" />
        </div>
        <div class="grid content-start gap-3">
            <h2 class="text-xl font-semibold text-zinc-950">{{ tr('Specifications') }}</h2>
            <dl class="divide-y divide-zinc-100 overflow-hidden rounded-xl border border-zinc-200 text-sm">
                <div class="grid grid-cols-[minmax(0,2fr)_minmax(0,3fr)] gap-4 px-4 py-2.5">
                    <dt class="text-zinc-600">{{ tr('Item code') }}</dt>
                    <dd class="font-medium break-words">{{ product.model }}</dd>
                </div>
                <div v-if="brand" class="grid grid-cols-[minmax(0,2fr)_minmax(0,3fr)] gap-4 px-4 py-2.5">
                    <dt class="text-zinc-600">{{ tr('Manufacturer') }}</dt>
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
    <div
        v-if="configuratorViews && configurator"
        ref="quoteArea"
        id="product-quote"
        class="grid min-w-0 content-start gap-3"
        :class="{ 'dual-quote': dual }"
        style="scroll-margin-top: var(--quote-top, 8rem)"
    >
        <div v-if="dual" class="quote-heading">
            <div>
                <p class="hidden text-xs font-semibold tracking-widest text-mare-600 uppercase sm:block">
                    {{ quoteText('Instant quote') }}
                </p>
                <h2 class="store-display text-lg font-semibold tracking-tight text-zinc-950 sm:text-2xl lg:text-3xl">
                    {{ quoteText('Build your quote') }}
                </h2>
            </div>
            <div class="quote-toggle">
                <button
                    type="button"
                    :aria-pressed="assisted"
                    :disabled="dock.pending"
                    @click="!assisted && startRemo()"
                >
                    ✦ {{ tr('Assisted by :name', { name: assistantIdentity(page.props.storeStyle).name }) }}
                </button>
                <button
                    type="button"
                    :aria-pressed="!assisted"
                    :disabled="dock.pending"
                    @click="assisted && dock.showClassic?.()"
                >
                    {{ tr('Classic configurator') }}
                </button>
            </div>
        </div>
        <p v-if="dock.error" role="alert" class="text-center text-sm text-red-700">{{ dock.error }}</p>
        <p v-else-if="dock.pending" role="status" class="text-center text-sm">{{ tr('Checking…') }}</p>
        <div v-show="assisted" ref="host" class="min-w-0" />
        <ModuleView
            v-show="!assisted"
            :native-html="nativeQuote?.wizard"
            :key="product.id"
            class="scroll-mt-32"
            :extension="configuratorViews"
            view="wizard"
            :data="{
                sharedHeading: dual,
                connectQuote,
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
    </div>
    <section v-if="related.length" class="grid gap-3">
        <h2 class="text-xl font-semibold text-zinc-900">{{ tr('Related products') }}</h2>
        <ProductCards :cards="related" :country="tariff.country" />
    </section>
</template>

<style scoped>
.thumbnail-pages {
    /* Two 2.5rem buttons and their gaps leave room for whole thumbnails. */
    max-width: max(var(--thumb-step), round(down, 100% - 6rem, var(--thumb-step)));
    scroll-snap-type: x mandatory;
    scrollbar-width: none;
}
.thumbnail-pages::-webkit-scrollbar {
    display: none;
}
.dual-quote {
    min-height: calc(100svh - var(--quote-top, 8rem));
    border-top: 1px solid #e4e4e7;
}
.quote-heading {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    padding: 20px 0 12px;
    background: white;
    position: sticky;
    top: var(--quote-top, 8rem);
    z-index: 10;
}
.quote-toggle {
    display: flex;
    padding: 5px;
    border-radius: 28px;
    background: #eef4f3;
    color: #123e40;
    font-size: 14px;
    font-weight: 600;
}
.quote-toggle button {
    overflow-wrap: anywhere;
    min-width: 0;
    border-radius: 24px;
    padding: 11px 18px;
    cursor: pointer;
    transition: background 0.18s;
}
.quote-toggle button:hover {
    background: #fff;
}
.quote-toggle button[aria-pressed='true'] {
    color: white;
    background: #0d4947;
    box-shadow: 0 3px 7px #14453921;
}
@media (max-width: 800px) {
    .quote-heading {
        flex-direction: column;
        gap: 6px;
        padding: 8px 0;
    }
    .quote-toggle {
        font-size: clamp(10px, 3.2vw, 13px);
    }
    .quote-toggle button {
        padding: 9px 10px;
    }
}
</style>
