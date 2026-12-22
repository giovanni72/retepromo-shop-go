<script setup lang="ts">
import { useInterfaceLanguage } from '../composables/interfaceLanguage';
import messagesIT from '../../translations/ui/shop.json';

import StoreBanners, { type Slide } from '../components/catalog/StoreBanners.vue';
import ProductCards from '../components/catalog/ProductCards.vue';
import type { CatalogCard } from '../types/catalog';

const tr = useInterfaceLanguage(messagesIT);
defineProps<{
    banners: Slide[];
    featured: CatalogCard[];
    showFeatured: boolean;
    publicOrigin: string;
    home: { heading: string; introduction: string; seo_title: string; seo_description: string };
}>();
</script>

<template>
    <h1 class="sr-only">{{ home.heading }}</h1>
    <StoreBanners :slides="banners" />

    <section v-if="showFeatured" class="grid gap-5" aria-labelledby="home-featured">
        <h2 id="home-featured" class="store-display text-2xl font-semibold tracking-tight text-zinc-900 sm:text-3xl">
            {{ tr('From the catalogue') }}
        </h2>
        <ProductCards v-if="featured.length" :cards="featured" />
        <p v-else class="text-sm text-zinc-600">
            {{ tr('Published products will appear here.') }}
        </p>
    </section>
</template>
