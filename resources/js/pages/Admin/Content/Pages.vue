<script setup lang="ts">
import { Head, Link } from '@inertiajs/vue3';

import Badge from '../../../components/Badge.vue';
import Card from '../../../components/Card.vue';
import CatalogPager from '../../../components/catalog/CatalogPager.vue';
import { useAdminLanguage } from '../../../composables/adminLanguage';
import { useAdminPermissions } from '../../../composables/adminPermissions';
import type { PageBody } from '../../../types/content';
import type { Page } from '../../../types/catalog';

defineProps<{ pages: Page<PageBody>; notice?: string | null }>();
defineOptions({
    layout: (props: { adminLocale?: string }) => ({
        title: props.adminLocale === 'en' ? 'Store pages' : 'Pagine del negozio',
    }),
});

const allowed = useAdminPermissions();
const { t, locale } = useAdminLanguage();
</script>

<template>
    <Head :title="t('Pagine del negozio', 'Store pages')" />
    <Link href="/admin/content/banners" class="w-fit text-sm font-medium text-brand-800 hover:underline">
        {{ t('Gestisci i banner', 'Manage banners') }}
    </Link>
    <p v-if="notice" role="status" class="rounded-lg border border-emerald-200 bg-emerald-50 p-3 text-emerald-900">
        {{ notice }}
    </p>
    <Card :title="t('Pagine del negozio', 'Store pages')">
        <template #actions>
            <Link
                v-if="allowed('pages.write')"
                href="/admin/content/pages/new"
                class="text-sm font-semibold text-brand-800 hover:underline"
            >
                {{ t('Nuova pagina', 'New page') }}
            </Link>
        </template>
        <p v-if="!pages.data.length" class="text-sm text-zinc-600">
            {{ t('Nessuna pagina configurata.', 'No pages configured.') }}
        </p>
        <ul v-else class="divide-y divide-zinc-100">
            <li
                v-for="page in pages.data"
                :key="page.id"
                class="flex flex-wrap items-start justify-between gap-3 py-3 text-sm"
            >
                <div class="grid min-w-0 gap-1">
                    <Link
                        :href="'/admin/content/pages/' + page.id"
                        class="font-semibold break-words text-brand-800 hover:underline"
                    >
                        {{ page.name }}
                    </Link>
                    <p class="break-words text-zinc-600">/pages/{{ page.slug }}</p>
                    <p
                        v-if="page.header_menu || page.footer_menu"
                        class="flex flex-wrap gap-x-3 gap-y-1 text-xs text-zinc-600"
                    >
                        <span v-if="page.header_menu">{{ t('Menu principale', 'Main menu') }}</span>
                        <span v-if="page.footer_menu">{{ t('Menu a piè di pagina', 'Footer menu') }}</span>
                        <span>{{ t('Posizione', 'Position') }} {{ page.sort_order }}</span>
                    </p>
                </div>
                <Badge :variant="page.published ? 'cielo' : 'sabbia'">
                    {{ page.published ? t('Pubblicata', 'Published') : t('Bozza', 'Draft') }}
                </Badge>
            </li>
        </ul>
        <CatalogPager :page="pages" :label="t('Paginazione pagine', 'Store page pagination')" :locale="locale" />
    </Card>
</template>
