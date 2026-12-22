<script setup lang="ts">
import { Link } from '@inertiajs/vue3';
import { computed, reactive } from 'vue';

import Icon from '../Icon.vue';
import PriceAmount from '../../components/PriceAmount.vue';
import { useStoreMoney } from '../../composables/storeMoney';
import { useStoreLanguage } from '../../composables/storeLanguage';
import { type CardColor, type CatalogCard } from '../../types/catalog';
import ProductBadges from './ProductBadges.vue';
import CatalogImage from './CatalogImage.vue';
import ColorSwatch from './ColorSwatch.vue';
const { priceParts } = useStoreMoney();
const { text, path } = useStoreLanguage();

const props = withDefaults(
    defineProps<{ cards: CatalogCard[]; country?: string; view?: 'grid' | 'list'; columns?: 3 | 4 }>(),
    { view: 'grid', columns: 4 },
);
const previews = reactive<Record<string, CardColor | undefined>>({});
// Roughly two rows of swatches in a grid card and one long row in the list.
const swatchLimit = computed(() => (props.view === 'list' ? 22 : props.columns === 3 ? 19 : 13));

function productUrl(product: CatalogCard, color?: CardColor) {
    const query = new URLSearchParams();
    if (props.country) query.set('country', props.country);
    if (color) query.set(`value_${color.position}`, String(color.value_id));
    return path('/products/' + product.slug) + (query.size ? `?${query}` : '');
}

function colorName(color: CardColor) {
    return text(color.name, color.name_en || color.name);
}

function shownColors(product: CatalogCard) {
    const colors = product.colors ?? [];
    return product.color_count > swatchLimit.value ? colors.slice(0, swatchLimit.value - 1) : colors;
}

function preview(product: CatalogCard, color?: CardColor) {
    previews[product.slug] = color?.image ? color : undefined;
}

function image(product: CatalogCard) {
    const color = previews[product.slug];
    return color ? { url: color.image, photo: color.photo } : { url: product.image, photo: product.photo };
}

function bestTier(product: CatalogCard) {
    return product.tiers?.reduce<(typeof product.tiers)[number] | undefined>((best, tier) => {
        if (tier.price_cents > product.price_cents && product.tiers?.[0]?.quantity !== 1) return best;
        return !best || tier.price_cents < best.price_cents ? tier : best;
    }, undefined);
}
function cardPrice(product: CatalogCard) {
    const offer = bestTier(product) ?? product;
    return priceParts(offer.net_cents, offer.price_cents);
}
</script>
<template>
    <ul
        class="store-product-grid grid gap-4"
        :class="
            view === 'list'
                ? 'grid-cols-1'
                : columns === 3
                  ? 'grid-cols-2 lg:grid-cols-3'
                  : 'grid-cols-2 sm:grid-cols-3 lg:grid-cols-4'
        "
    >
        <li
            v-for="product in cards"
            :key="product.slug"
            class="store-product-card group relative grid overflow-hidden rounded-2xl border border-zinc-200 bg-white transition-colors focus-within:border-brand-600 hover:border-brand-600"
            :class="
                view === 'list'
                    ? 'sm:grid-cols-[calc((100%_-_1rem)/2)_minmax(0,1fr)] lg:grid-cols-[calc((100%_-_2rem)/3)_minmax(0,1fr)_minmax(10rem,25%)]'
                    : 'grid-rows-[auto_1fr]'
            "
            @mouseleave="preview(product)"
        >
            <div
                class="relative grid aspect-[4/5] place-items-center overflow-hidden"
                :class="[
                    product.image ? 'bg-white' : 'bg-brand-50',
                    view === 'list'
                        ? 'w-[calc((100%_-_1rem)/2)] justify-self-center self-start sm:w-full sm:border-r'
                        : 'border-b',
                    'border-zinc-100',
                ]"
            >
                <CatalogImage
                    v-if="image(product).url"
                    :url="image(product).url"
                    :photo="image(product).photo"
                    slot-size="tile"
                    :alt="product.name"
                    class="absolute inset-0 size-full object-contain p-3 motion-safe:transition-transform motion-safe:group-hover:scale-[1.02]"
                    loading="lazy"
                />
                <Icon v-else name="image" class="text-sabbia-700" />
                <ProductBadges
                    :best-seller="product.best_seller"
                    :promo="product.promo"
                    :sale-bp="product.sale_bp"
                    :range="product.sale_range"
                />
            </div>
            <div class="store-product-label flex min-w-0 flex-col gap-2 p-4" :class="{ 'sm:p-5': view === 'list' }">
                <div class="flex min-h-9 items-center justify-between gap-3">
                    <span class="truncate text-xs font-semibold tracking-wider text-zinc-500 uppercase">{{
                        product.model
                    }}</span>
                    <CatalogImage
                        v-if="product.brand_logo"
                        :url="product.brand_logo"
                        :photo="product.brand_logo_photo"
                        slot-size="brandTile"
                        :alt="product.brand_name"
                        class="h-9 w-24 shrink-0 object-contain object-right"
                        loading="lazy"
                    />
                    <span v-else-if="product.brand_name" class="truncate text-xs text-zinc-500">{{
                        product.brand_name
                    }}</span>
                </div>
                <h3 class="store-display text-base leading-snug font-semibold text-zinc-900 uppercase">
                    <Link
                        :href="productUrl(product)"
                        class="after:absolute after:inset-0 after:content-[''] group-hover:underline focus-visible:outline-none"
                        >{{ product.name }}</Link
                    >
                </h3>
                <template v-if="view === 'list'">
                    <p v-if="product.summary" class="line-clamp-2 text-sm text-zinc-600">{{ product.summary }}</p>
                    <p
                        v-if="product.sizes?.values.length"
                        class="w-fit rounded-lg bg-zinc-100 px-3 py-1.5 text-sm text-zinc-700"
                    >
                        <span class="font-semibold">{{ product.sizes.name }}</span>
                        {{ product.sizes.values.join(' - ') }}
                    </p>
                </template>
                <ul
                    v-if="product.colors?.length"
                    class="relative z-10 mt-auto flex flex-wrap items-center gap-0.5 pt-1"
                    :aria-label="
                        text(
                            `${product.name}: ${product.color_count} colori`,
                            `${product.name}: ${product.color_count} colours`,
                        )
                    "
                >
                    <li v-for="color in shownColors(product)" :key="color.value_id">
                        <Link
                            :href="productUrl(product, color)"
                            :title="colorName(color)"
                            class="grid size-7 place-items-center rounded-full hover:bg-zinc-100 focus-visible:outline-2 focus-visible:outline-brand-800"
                            @mouseenter="preview(product, color)"
                            @focus="preview(product, color)"
                            @blur="preview(product)"
                        >
                            <ColorSwatch v-if="color.swatch" :swatch="color.swatch" size="card" />
                            <span
                                v-else
                                aria-hidden="true"
                                class="size-5 rounded-full border border-dashed border-zinc-400 bg-zinc-50"
                            />
                            <span class="sr-only">{{ colorName(color) }}</span>
                        </Link>
                    </li>
                    <li v-if="product.color_count > shownColors(product).length">
                        <Link
                            :href="productUrl(product)"
                            class="px-1 text-sm font-semibold text-zinc-600 hover:underline"
                            :aria-label="
                                text(
                                    `Altri ${product.color_count - shownColors(product).length} colori`,
                                    `${product.color_count - shownColors(product).length} more colours`,
                                )
                            "
                            >+{{ product.color_count - shownColors(product).length }}</Link
                        >
                    </li>
                </ul>
                <div v-if="view === 'grid'" class="grid gap-3 pt-2" :class="{ 'mt-auto': !product.colors?.length }">
                    <p class="grid">
                        <span v-if="product.configured || bestTier(product)" class="text-sm text-zinc-600">{{
                            text('a partire da', 'from')
                        }}</span>
                        <span class="text-zinc-600">
                            <del
                                v-if="product.original > product.price_cents && !bestTier(product)"
                                class="block text-sm"
                                ><PriceAmount :parts="priceParts(product.original_net, product.original)"
                            /></del>
                            <strong class="text-lg font-bold text-zinc-900"
                                ><PriceAmount :parts="cardPrice(product)"
                            /></strong>
                            <span v-if="bestTier(product)" class="ml-1 inline-block text-sm whitespace-nowrap">
                                · {{ bestTier(product)!.quantity }} {{ text('pz', 'pcs') }}</span
                            >
                        </span>
                        <span v-if="!product.available" class="text-xs text-zinc-600">{{
                            text('Esaurito', 'Out of stock')
                        }}</span>
                    </p>
                    <span
                        aria-hidden="true"
                        class="flex min-h-11 items-center justify-center gap-2 rounded-full border border-zinc-900 px-4 text-sm font-bold tracking-wide text-zinc-900 uppercase transition-colors group-hover:bg-zinc-900 group-hover:text-white"
                        >{{ text('Vedi dettagli', 'View details') }} <span>→</span></span
                    >
                </div>
            </div>
            <div
                v-if="view === 'list'"
                class="flex flex-col gap-3 border-t border-zinc-100 bg-zinc-50 p-4 sm:col-span-2 sm:p-5 lg:col-span-1 lg:border-t-0 lg:border-l"
            >
                <p class="grid">
                    <span v-if="product.configured || bestTier(product)" class="text-sm text-zinc-600">{{
                        text('a partire da', 'from')
                    }}</span>
                    <span class="text-zinc-600">
                        <del v-if="product.original > product.price_cents && !bestTier(product)" class="block text-sm"
                            ><PriceAmount :parts="priceParts(product.original_net, product.original)"
                        /></del>
                        <strong class="text-lg font-bold text-zinc-900"
                            ><PriceAmount :parts="cardPrice(product)"
                        /></strong>
                        <span v-if="bestTier(product)" class="ml-1 inline-block text-sm whitespace-nowrap">
                            · {{ bestTier(product)!.quantity }} {{ text('pz', 'pcs') }}</span
                        >
                    </span>
                    <span v-if="!product.available" class="text-xs text-zinc-600">{{
                        text('Esaurito', 'Out of stock')
                    }}</span>
                </p>
                <dl v-if="product.tiers?.length" class="grid grid-cols-2 gap-2">
                    <div
                        v-for="tier in product.tiers.slice(-4)"
                        :key="tier.quantity"
                        class="rounded-lg border bg-white px-3 py-2"
                        :class="
                            tier === bestTier(product)
                                ? 'border-brand-600 bg-brand-50 text-brand-800'
                                : 'border-zinc-200'
                        "
                    >
                        <dt class="text-xs text-zinc-600">{{ tier.quantity }} {{ text('pz', 'pcs') }}</dt>
                        <dd class="text-sm font-bold">
                            <PriceAmount :parts="priceParts(tier.net_cents, tier.price_cents)" />
                        </dd>
                    </div>
                </dl>
                <span
                    aria-hidden="true"
                    class="mt-auto flex min-h-11 items-center justify-center gap-2 rounded-full border border-zinc-900 bg-white px-4 text-sm font-bold tracking-wide text-zinc-900 uppercase transition-colors group-hover:bg-zinc-900 group-hover:text-white"
                    >{{ text('Vedi dettagli', 'View details') }} <span>→</span></span
                >
            </div>
        </li>
    </ul>
</template>
