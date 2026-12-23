<script setup lang="ts">
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import messagesIT from '../../../../translations/ui/adminCatalog.json';

import { Head, Link } from '@inertiajs/vue3';
import ButtonLink from '../../../components/ButtonLink.vue';
import PageNav from '../../../components/PageNav.vue';
import PageHeader from '../../../components/PageHeader.vue';

import Badge from '../../../components/Badge.vue';
import Card from '../../../components/Card.vue';
import CatalogPager from '../../../components/catalog/CatalogPager.vue';
import { useAdminPermissions } from '../../../composables/adminPermissions';
import { useRegionalDate } from '../../../composables/regionalDate';
import { jobStates, type ImportJob } from '../../../types/catalog-import';
import type { Page } from '../../../types/catalog';

const tr = useInterfaceLanguage(messagesIT);
defineProps<{ jobs: Page<ImportJob> }>();
const date = useRegionalDate();
const can = useAdminPermissions();
</script>

<template>
    <Head :title="tr('Imports [2]')" />
    <PageHeader
        :title="tr('Imports [2]')"
        :description="tr('Import claims in progress and concluded, with their outcome.')"
    >
        <template #actions>
            <ButtonLink
                v-if="$page.props.koalaEnabled && can('categories.write', 'brands.write')"
                href="/admin/catalog/references/import/koala"
                variant="secondary"
                >{{ tr('Import categories and trademarks') }}</ButtonLink
            >
        </template>
        <template #nav>
            <PageNav
                :label="tr('Imports')"
                :items="[
                    {
                        label: tr('Importa prodotti', 'Import products'),
                        href: '/admin/catalog/products/import',
                        exact: true,
                    },
                    {
                        label: tr('Storico importazioni', 'Import history'),
                        href: '/admin/catalog/products/import/jobs',
                    },
                    ...($page.props.koalaEnabled
                        ? [
                              {
                                  label: tr('Importa da Koala', 'Import from Koala'),
                                  href: '/admin/catalog/products/import/koala',
                              },
                          ]
                        : []),
                ]"
            />
        </template>
    </PageHeader>
    <Card :title="tr('Import charges')" icon="list">
        <p v-if="!jobs.data.length" class="text-sm text-zinc-600">{{ tr('No lot available.') }}</p>
        <ul v-else class="divide-y divide-zinc-100">
            <li
                v-for="job in jobs.data"
                :key="job.id"
                class="flex flex-wrap items-center justify-between gap-3 py-3 text-sm"
            >
                <div>
                    <Link
                        :href="`/admin/catalog/products/import/jobs/${job.id}`"
                        class="font-semibold text-mare-800 hover:underline"
                    >
                        {{ job.source_label || job.source }} · Lotto {{ job.id }}
                    </Link>
                    <p class="mt-1 text-zinc-600">{{ date(job.updated_at) }}</p>
                </div>
                <Badge :variant="job.state === 'completed' ? 'cielo' : 'sabbia'">{{ jobStates[job.state] }}</Badge>
            </li>
        </ul>
        <CatalogPager :page="jobs" :label="tr('Pages of imports')" />
    </Card>
</template>
