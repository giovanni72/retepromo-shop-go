<script setup lang="ts">
import { Head, Link } from '@inertiajs/vue3';

import Badge from '../../../components/Badge.vue';
import Card from '../../../components/Card.vue';
import CatalogPager from '../../../components/catalog/CatalogPager.vue';
import { useAdminLanguage } from '../../../composables/adminLanguage';
import type { Page } from '../../../types/catalog';
import { mediaRef, previewUrl } from '../../../types/media';

type Banner = {
    id: number;
    label: string;
    media_id: number;
    active: boolean;
    promotion: boolean;
    sort_order: number;
};
defineProps<{ banners: Page<Banner>; canWrite: boolean; canReadMedia: boolean; notice?: string | null }>();
defineOptions({
    layout: (props: { adminLocale?: string }) => ({
        title: props.adminLocale === 'en' ? 'Homepage banners' : 'Banner della home',
    }),
});

const path = '/admin/content/banners';
const { t, locale } = useAdminLanguage();
</script>

<template>
    <Head :title="t('Banner della home', 'Homepage banners')" />
    <nav class="flex flex-wrap gap-4 text-sm font-medium text-brand-800" :aria-label="t('Vetrina', 'Storefront')">
        <a href="/" class="hover:underline">{{ t('Apri la home', 'Open homepage') }}</a>
        <a href="/promotions" class="hover:underline">{{ t('Apri Promozioni', 'Open promotions') }}</a>
    </nav>
    <p v-if="notice" role="status" class="rounded-lg border border-emerald-200 bg-emerald-50 p-3 text-emerald-900">
        {{ notice }}
    </p>
    <Card :title="t('Banner della home', 'Homepage banners')">
        <template #actions>
            <Link
                v-if="canWrite && canReadMedia"
                :href="path + '/new'"
                class="text-sm font-semibold text-brand-800 hover:underline"
            >
                {{ t('Nuovo banner', 'New banner') }}
            </Link>
        </template>
        <p v-if="!banners.data.length" class="text-sm text-zinc-600">
            {{ t('Nessun banner configurato.', 'No banners configured.') }}
        </p>
        <ul v-else class="divide-y divide-zinc-100">
            <li
                v-for="banner in banners.data"
                :key="banner.id"
                class="flex flex-wrap items-center justify-between gap-3 py-3 text-sm"
            >
                <div class="flex min-w-0 items-center gap-3">
                    <img
                        v-if="canReadMedia"
                        :src="previewUrl(mediaRef(banner.media_id))"
                        alt=""
                        loading="lazy"
                        class="h-14 w-24 rounded-md bg-sabbia-100 object-contain"
                    />
                    <div class="grid min-w-0 gap-1">
                        <Link
                            :href="path + '/' + banner.id"
                            class="font-semibold break-words text-brand-800 hover:underline"
                        >
                            {{ banner.label }}
                        </Link>
                        <span class="text-zinc-600">{{ t('Posizione', 'Position') }} {{ banner.sort_order }}</span>
                    </div>
                </div>
                <div class="flex flex-wrap items-center gap-2">
                    <Badge :variant="banner.active ? 'cielo' : 'sabbia'">
                        {{ banner.active ? t('Attivo', 'Active') : t('Disattivato', 'Inactive') }}
                    </Badge>
                    <span v-if="banner.promotion" class="text-xs text-zinc-600">{{
                        t('Promozioni', 'Promotions')
                    }}</span>
                </div>
            </li>
        </ul>
        <CatalogPager :page="banners" :label="t('Pagine banner', 'Banner pages')" :locale="locale" />
    </Card>
</template>
