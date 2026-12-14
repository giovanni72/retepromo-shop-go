<script setup lang="ts">
import { Head } from '@inertiajs/vue3';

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
const { text, path, enabled, primary } = useStoreLanguage();
</script>

<template>
    <Head :title="home.seo_title">
        <meta
            v-if="home.seo_description"
            head-key="home-description"
            name="description"
            :content="home.seo_description"
        />
        <template v-if="publicOrigin">
            <link head-key="canonical" rel="canonical" :href="publicOrigin + path('/')" />
            <link
                v-for="code in enabled"
                :key="code"
                :head-key="'alternate-' + code"
                rel="alternate"
                :hreflang="code"
                :href="publicOrigin + path('/', code)"
            />
            <link
                head-key="alternate-default"
                rel="alternate"
                hreflang="x-default"
                :href="publicOrigin + path('/', primary)"
            />
        </template>
    </Head>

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
