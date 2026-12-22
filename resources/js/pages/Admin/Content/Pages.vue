<script setup lang="ts">
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import messagesIT from '../../../../translations/ui/adminContent.json';

import { Head, Link } from '@inertiajs/vue3';
import ButtonLink from '../../../components/ButtonLink.vue';
import PageNotices from '../../../components/PageNotices.vue';
import PageHeader from '../../../components/PageHeader.vue';

import Badge from '../../../components/Badge.vue';
import Card from '../../../components/Card.vue';
import CatalogPager from '../../../components/catalog/CatalogPager.vue';
import { useAdminLanguage } from '../../../composables/adminLanguage';
import { useAdminPermissions } from '../../../composables/adminPermissions';
import type { PageBody } from '../../../types/content';
import type { Page } from '../../../types/catalog';

const tr = useInterfaceLanguage(messagesIT);
defineProps<{ pages: Page<PageBody>; notice?: string | null }>();

const allowed = useAdminPermissions();
const { locale } = useAdminLanguage();
</script>

<template>
    <Head :title="tr('Store pages')" />
    <PageHeader
        :title="tr('Store pages')"
        :description="tr('Storefront information pages, such as About us or Terms of sale.')"
    >
        <template #actions>
            <ButtonLink v-if="allowed('pages.write')" href="/admin/content/pages/new" icon="plus">
                {{ tr('New page') }}
            </ButtonLink>
        </template>
    </PageHeader>
    <PageNotices :notice="notice" />
    <Card>
        <p v-if="!pages.data.length" class="text-sm text-zinc-600">
            {{ tr('No pages configured.') }}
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
                        <span v-if="page.header_menu">{{ tr('Main menu') }}</span>
                        <span v-if="page.footer_menu">{{ tr('Footer menu') }}</span>
                        <span>{{ tr('Position') }} {{ page.sort_order }}</span>
                    </p>
                </div>
                <Badge :variant="page.published ? 'cielo' : 'sabbia'">
                    {{ page.published ? tr('Published') : tr('Draft') }}
                </Badge>
            </li>
        </ul>
        <CatalogPager :page="pages" :label="tr('Store page pagination')" :locale="locale" />
    </Card>
</template>
