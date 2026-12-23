<script setup lang="ts">
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import messagesIT from '../../../../translations/ui/adminCatalog.json';

import { Head, Link } from '@inertiajs/vue3';
import ButtonLink from '../../../components/ButtonLink.vue';
import PageNav from '../../../components/PageNav.vue';
import PageHeader from '../../../components/PageHeader.vue';
import { computed } from 'vue';

import Card from '../../../components/Card.vue';
import { useAdminPermissions } from '../../../composables/adminPermissions';
import { koalaImportRoutes } from '../../../types/catalog-import';

const tr = useInterfaceLanguage(messagesIT);
const can = useAdminPermissions();
const importTypes = computed(() => {
    const categories = can('categories.write');
    const brands = can('brands.write');
    return [
        {
            available: can('products.import'),
            title: tr('Products and images'),
            description: tr('Import the products of a brand and its images, if the transfer is configured.'),
            href: koalaImportRoutes.products,
        },
        {
            available: categories || brands,
            title:
                categories && brands
                    ? tr('Categories and brands')
                    : categories
                      ? tr('Categorie', 'Categories')
                      : tr('Marchi', 'Brands'),
            description:
                categories && brands
                    ? tr('Import the tree of categories or brands with its logos, if available.')
                    : categories
                      ? tr('Import the tree of categories with hierarchy and descriptions.')
                      : tr('Import brands and complete the missing logos if available.'),
            href: koalaImportRoutes.taxonomy,
        },
    ].filter((type) => type.available);
});
</script>

<template>
    <Head :title="tr('Imports Koala')" />
    <div class="grid grid-cols-1 gap-6">
        <PageHeader
            :title="tr('Imports Koala')"
            :description="tr('Imports products, categories and brands from the Koala source.')"
        >
            <template #actions>
                <ButtonLink href="/admin/catalog/products/import/jobs" variant="secondary">{{
                    tr('Imports [2]')
                }}</ButtonLink>
            </template>
            <template #nav>
                <PageNav
                    :label="tr('Koala import')"
                    :items="[
                        { label: tr('Panoramica', 'Overview'), href: koalaImportRoutes.index, exact: true },
                        { label: tr('Prodotti', 'Products'), href: koalaImportRoutes.products },
                        ...(can('categories.write', 'brands.write')
                            ? [
                                  {
                                      label: tr('Categorie e marchi', 'Categories and brands'),
                                      href: koalaImportRoutes.taxonomy,
                                  },
                              ]
                            : []),
                        ...(can('integrations.read')
                            ? [
                                  {
                                      label: tr('Impostazioni sorgente', 'Source settings'),
                                      href: koalaImportRoutes.settings,
                                  },
                              ]
                            : []),
                    ]"
                />
            </template>
        </PageHeader>
        <Card :title="tr('Choose what to import')" icon="box">
            <ul class="divide-y divide-zinc-100">
                <li v-for="type in importTypes" :key="type.href" class="py-4 first:pt-0 last:pb-0">
                    <Link :href="type.href" class="text-sm font-semibold text-mare-800 hover:underline">
                        {{ type.title }}
                    </Link>
                    <p class="mt-1 text-sm text-zinc-600">{{ type.description }}</p>
                </li>
            </ul>
        </Card>
    </div>
</template>
