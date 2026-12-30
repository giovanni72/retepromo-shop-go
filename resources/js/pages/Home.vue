<script setup lang="ts">
import { useInterfaceLanguage } from '../composables/interfaceLanguage';
import { Link } from '@inertiajs/vue3';
import { useStoreLanguage } from '../composables/storeLanguage';
import messagesIT from '../../translations/ui/shop.json';

import StoreBanners, { type Slide } from '../components/catalog/StoreBanners.vue';
import ProductCards from '../components/catalog/ProductCards.vue';
import type { CatalogCard } from '../types/catalog';
import type { RenderedBlock } from '../types/homepage';
import HomeSections from '../components/catalog/HomeSections.vue';

const tr = useInterfaceLanguage(messagesIT);
const { path } = useStoreLanguage();
defineProps<{
    banners: Slide[];
    featured: CatalogCard[];
    showFeatured: boolean;
    customHome: boolean;
    sections: RenderedBlock[] | null;
    publicOrigin: string;
    home: { heading: string; introduction: string; seo_title: string; seo_description: string };
}>();
</script>

<template>
    <h1 class="sr-only">{{ home.heading }}</h1>
    <HomeSections v-if="customHome" :blocks="sections ?? []">
        <div class="grid justify-items-start gap-4 py-8">
            <h2 class="store-display text-2xl font-semibold text-zinc-900">{{ home.heading }}</h2>
            <Link
                :href="path('/products')"
                class="rounded-lg bg-brand-700 px-4 py-2 font-semibold text-white hover:bg-brand-800"
                >{{ tr('Browse the catalogue') }}</Link
            >
        </div>
    </HomeSections>
    <StoreBanners v-else :slides="banners" />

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
