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
import { useAdminPermissions } from '../../../composables/adminPermissions';
import type { PageBody } from '../../../types/content';
import type { Page } from '../../../types/catalog';

defineProps<{ pages: Page<PageBody>; notice?: string | null }>();

const allowed = useAdminPermissions();
const { t, locale } = useAdminLanguage();
</script>

<template>
    <Head :title="t('Pagine del negozio', 'Store pages')" />
    <PageHeader
        :title="t('Pagine del negozio', 'Store pages')"
        :description="
            t(
                'Pagine informative della vetrina, come Chi siamo o Condizioni di vendita.',
                'Storefront information pages, such as About us or Terms of sale.',
            )
        "
    >
        <template #actions>
            <ButtonLink v-if="allowed('pages.write')" href="/admin/content/pages/new" icon="plus">
                {{ t('Nuova pagina', 'New page') }}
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
                        class="font-semibold break-words text-mare-800 hover:underline"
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
