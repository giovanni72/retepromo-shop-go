<script setup lang="ts">
import { Head, Link } from '@inertiajs/vue3';
import ButtonLink from '../../../components/ButtonLink.vue';
import PageNav from '../../../components/PageNav.vue';
import PageNotices from '../../../components/PageNotices.vue';
import PageHeader from '../../../components/PageHeader.vue';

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

const path = '/admin/content/banners';
const { t, locale } = useAdminLanguage();
</script>

<template>
    <Head :title="t('Banner della home', 'Homepage banners')" />
    <PageHeader
        :title="t('Banner della home', 'Homepage banners')"
        :description="
            t(
                'Immagini a scorrimento in cima alla home e nella pagina Promozioni.',
                'Slides at the top of the homepage and the promotions page.',
            )
        "
    >
        <template #actions>
            <ButtonLink href="/" variant="secondary" icon="external">{{
                t('Apri la home', 'Open homepage')
            }}</ButtonLink>
            <ButtonLink v-if="canWrite && canReadMedia" :href="path + '/new'" icon="plus">
                {{ t('Nuovo banner', 'New banner') }}
            </ButtonLink>
        </template>
        <template #nav>
            <PageNav
                :label="t('Contenuti della vetrina', 'Storefront content')"
                :items="[
                    { label: t('Popup e messaggi', 'Popups and messages'), href: '/admin/content/popups' },
                    { label: t('Banner della home', 'Homepage banners'), href: '/admin/content/banners' },
                    { label: t('Pagine del negozio', 'Store pages'), href: '/admin/content/pages' },
                ]"
            />
        </template>
    </PageHeader>
    <PageNotices :notice="notice" />
    <Card>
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
                            class="font-semibold break-words text-mare-800 hover:underline"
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
