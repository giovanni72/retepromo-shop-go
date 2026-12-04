<script setup lang="ts">
import { Link } from '@inertiajs/vue3';

import Icon from '../Icon.vue';
import { useStoreMoney } from '../../composables/storeMoney';
import { useStoreLanguage } from '../../composables/storeLanguage';
import { type CatalogCard } from '../../types/catalog';
import CatalogImage from './CatalogImage.vue';
const { money } = useStoreMoney();
const { text, path } = useStoreLanguage();

defineProps<{ cards: CatalogCard[]; country?: string }>();
</script>
<template>
    <ul class="store-product-grid grid grid-cols-2 gap-4 sm:grid-cols-3 lg:grid-cols-4">
        <li v-for="product in cards" :key="product.slug">
            <Link
                :href="path('/products/' + product.slug) + (country ? '?country=' + encodeURIComponent(country) : '')"
                class="store-product-card group grid h-full overflow-hidden rounded-xl border border-zinc-200 bg-white transition-colors hover:border-brand-600 focus-visible:outline-2 focus-visible:outline-offset-3 focus-visible:outline-brand-800"
            >
                <div
                    class="grid aspect-[4/3] place-items-center overflow-hidden"
                    :class="product.image ? 'bg-white' : 'bg-brand-50'"
                >
                    <CatalogImage
                        v-if="product.image"
                        :url="product.image"
                        :photo="product.photo"
                        slot-size="tile"
                        alt=""
                        class="h-full w-full object-contain motion-safe:transition-transform motion-safe:group-hover:scale-[1.02]"
                        loading="lazy"
                    />
                    <Icon v-else name="image" class="text-sabbia-700" />
                </div>
                <div class="store-product-label grid gap-1 px-4 py-3">
                    <span class="font-semibold text-zinc-900 group-hover:underline">{{ product.name }}</span>
                    <span class="text-sm"
                        >{{ product.configured ? text('Da ', 'From ') : '' }}{{ money(product.price_cents) }}</span
                    >
                    <span v-if="!product.available" class="text-xs text-zinc-600">{{
                        text('Esaurito', 'Out of stock')
                    }}</span>
                </div>
            </Link>
        </li>
    </ul>
</template>
