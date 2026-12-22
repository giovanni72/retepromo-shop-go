<script setup lang="ts">
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/shop.json';

import { Head, Link } from '@inertiajs/vue3';

import CatalogImage from '../../components/catalog/CatalogImage.vue';
import type { Slide } from '../../components/catalog/StoreBanners.vue';
import { useStoreLanguage } from '../../composables/storeLanguage';

const tr = useInterfaceLanguage(messagesIT);
defineProps<{ promotions: Slide[] }>();
const { path, bannerPath } = useStoreLanguage();
</script>

<template>
    <Head :title="tr('Promotions')" />
    <h1 class="store-display text-3xl font-semibold tracking-tight text-zinc-900 sm:text-4xl">
        {{ tr('Promotions') }}
    </h1>
    <ul v-if="promotions.length" class="grid gap-5 md:grid-cols-2">
        <li v-for="promotion in promotions" :key="promotion.id">
            <component
                :is="promotion.href.startsWith('/') ? Link : 'a'"
                :href="bannerPath(promotion.href)"
                class="group block overflow-hidden rounded-xl border border-zinc-200 bg-white transition-colors hover:border-brand-500 focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-brand-800"
            >
                <CatalogImage
                    :url="promotion.image"
                    :photo="promotion.photo"
                    slot-size="promotion"
                    :alt="promotion.alt"
                    class="aspect-[16/7] w-full object-contain motion-safe:transition-transform motion-safe:group-hover:scale-[1.02]"
                    loading="lazy"
                />
            </component>
        </li>
    </ul>
    <div v-else class="grid justify-items-start gap-4">
        <p class="text-zinc-600">
            {{ tr('There are no published promotions at the moment.') }}
        </p>
        <Link :href="path('/products')" class="font-semibold text-brand-800 hover:underline">
            {{ tr('Browse the catalogue') }}
        </Link>
    </div>
</template>
