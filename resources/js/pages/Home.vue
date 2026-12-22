<script setup lang="ts">
import StoreBanners, { type Slide } from '../components/catalog/StoreBanners.vue';
import ProductCards from '../components/catalog/ProductCards.vue';
import { useStoreLanguage } from '../composables/storeLanguage';
import type { CatalogCard } from '../types/catalog';

defineProps<{
    banners: Slide[];
    featured: CatalogCard[];
    showFeatured: boolean;
    publicOrigin: string;
    home: { heading: string; introduction: string; seo_title: string; seo_description: string };
}>();
const { text } = useStoreLanguage();
</script>

<template>
    <h1 class="sr-only">{{ home.heading }}</h1>
    <StoreBanners :slides="banners" />

    <section v-if="showFeatured" class="grid gap-5" aria-labelledby="home-featured">
        <h2 id="home-featured" class="store-display text-2xl font-semibold tracking-tight text-zinc-900 sm:text-3xl">
            {{ text('Dal catalogo', 'From the catalogue') }}
        </h2>
        <ProductCards v-if="featured.length" :cards="featured" />
        <p v-else class="text-sm text-zinc-600">
            {{
                text(
                    'I prodotti saranno disponibili qui dopo la pubblicazione.',
                    'Published products will appear here.',
                )
            }}
        </p>
    </section>
</template>
