<script setup lang="ts">
import { Head, Link } from '@inertiajs/vue3';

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

    <section
        aria-labelledby="home-title"
        class="store-hero grid items-center gap-8 border-b border-zinc-200 pb-9 sm:gap-10"
        :class="banners.length ? 'lg:grid-cols-[minmax(0,0.85fr)_minmax(0,1.3fr)]' : ''"
    >
        <div class="grid content-center gap-5 py-5 sm:py-9" data-enter>
            <h1
                id="home-title"
                class="store-display max-w-3xl text-4xl font-semibold tracking-tight break-words text-zinc-900 sm:text-5xl lg:text-6xl"
            >
                {{ home.heading }}
            </h1>
            <p v-if="home.introduction" class="max-w-[42ch] text-base leading-relaxed text-zinc-700 sm:text-lg">
                {{ home.introduction }}
            </p>
            <Link
                :href="path('/products')"
                class="store-action inline-flex min-h-11 w-fit items-center gap-2 rounded-lg bg-brand-800 px-4 py-2 text-sm font-semibold text-white transition-colors hover:bg-brand-600 focus-visible:outline-2 focus-visible:outline-offset-3 focus-visible:outline-brand-800"
            >
                {{ text('Sfoglia il catalogo', 'Browse the catalogue') }}
            </Link>
        </div>
        <StoreBanners :slides="banners" />
    </section>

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
