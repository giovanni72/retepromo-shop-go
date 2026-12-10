<script setup lang="ts">
import CatalogPager from '../../../components/catalog/CatalogPager.vue';
import { Link } from '@inertiajs/vue3';
import { computed } from 'vue';

import CatalogImage from '../../../components/catalog/CatalogImage.vue';
import StorePageHead from '../../../components/catalog/StorePageHead.vue';
import { useStoreLanguage } from '../../../composables/storeLanguage';
import type { Page, PublicBrand } from '../../../types/catalog';

const props = defineProps<{ brands: Page<PublicBrand>; publicOrigin: string }>();
const { path, text, locale } = useStoreLanguage();
const title = computed(() => text('Marchi', 'Brands'));
const local = computed(() => (props.brands.current_page > 1 ? '/brands?page=' + props.brands.current_page : '/brands'));
</script>

<template>
    <StorePageHead :title="title" :origin="publicOrigin" :local="local" />
    <h1 class="store-display text-3xl font-semibold tracking-tight text-zinc-900">{{ title }}</h1>
    <ul v-if="brands.data.length" class="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-4">
        <li v-for="brand in brands.data" :key="brand.slug" class="min-w-0">
            <Link
                :href="path('/brands/' + brand.slug)"
                class="flex h-full min-h-24 flex-col items-center justify-center gap-3 rounded-xl border border-zinc-200 bg-white p-4 text-center text-sm font-semibold break-words text-brand-800 transition-colors hover:border-brand-800 hover:bg-zinc-50"
            >
                <CatalogImage
                    v-if="brand.logo"
                    :url="brand.logo"
                    :photo="brand.logo_photo"
                    alt=""
                    slot-size="brandTile"
                    class="h-10 w-24 max-w-full object-scale-down"
                />
                <span class="max-w-full [overflow-wrap:anywhere]">{{ brand.name }}</span>
            </Link>
        </li>
    </ul>
    <p v-else>{{ text('Nessun marchio disponibile.', 'No brands available.') }}</p>
    <CatalogPager
        v-if="brands.last_page > 1"
        :page="brands"
        :label="text('Pagine dei marchi', 'Brand pages')"
        :locale="locale"
        :preserve-scroll="false"
    />
</template>
