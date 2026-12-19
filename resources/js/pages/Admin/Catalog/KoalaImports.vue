<script setup lang="ts">
import { Head, Link } from '@inertiajs/vue3';
import ButtonLink from '../../../components/ButtonLink.vue';
import PageNav from '../../../components/PageNav.vue';
import PageHeader from '../../../components/PageHeader.vue';
import { computed } from 'vue';

import Card from '../../../components/Card.vue';
import { useAdminPermissions } from '../../../composables/adminPermissions';
import { koalaImportRoutes } from '../../../types/catalog-import';

const can = useAdminPermissions();
const importTypes = computed(() => {
    const categories = can('categories.write');
    const brands = can('brands.write');
    return [
        {
            available: can('products.import'),
            title: 'Prodotti e immagini',
            description: 'Importa i prodotti di un marchio e le relative immagini, se il trasferimento è configurato.',
            href: koalaImportRoutes.products,
        },
        {
            available: categories || brands,
            title: categories && brands ? 'Categorie e marchi' : categories ? 'Categorie' : 'Marchi',
            description:
                categories && brands
                    ? 'Importa l’albero delle categorie o i marchi con i relativi loghi, se disponibili.'
                    : categories
                      ? 'Importa l’albero delle categorie con gerarchia e descrizioni.'
                      : 'Importa i marchi e completa i loghi mancanti, se disponibili.',
            href: koalaImportRoutes.taxonomy,
        },
    ].filter((type) => type.available);
});
</script>

<template>
    <Head title="Importazioni Koala" />
    <div class="grid grid-cols-1 gap-6">
        <PageHeader title="Importazioni Koala" description="Importa prodotti, categorie e marchi dalla sorgente Koala.">
            <template #actions>
                <ButtonLink href="/admin/catalog/products/import/jobs" variant="secondary"
                    >Storico importazioni</ButtonLink
                >
            </template>
            <template #nav>
                <PageNav
                    label="Importazione Koala"
                    :items="[
                        { label: 'Panoramica', href: koalaImportRoutes.index, exact: true },
                        { label: 'Prodotti', href: koalaImportRoutes.products },
                        ...(can('categories.write', 'brands.write')
                            ? [{ label: 'Categorie e marchi', href: koalaImportRoutes.taxonomy }]
                            : []),
                        ...(can('integrations.read')
                            ? [{ label: 'Impostazioni sorgente', href: koalaImportRoutes.settings }]
                            : []),
                    ]"
                />
            </template>
        </PageHeader>
        <Card title="Scegli cosa importare" icon="box">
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
