<script setup lang="ts">
import { Head, Link, setLayoutProps } from '@inertiajs/vue3';
import { computed } from 'vue';

import Card from '../../../components/Card.vue';
import { useAdminPermissions } from '../../../composables/adminPermissions';
import { koalaImportRoutes } from '../../../types/catalog-import';

setLayoutProps({ title: 'Importazioni Koala' });
const can = useAdminPermissions();
const importTypes = computed(() => {
    const categories = can('categories.write');
    const brands = can('brands.write');
    return [
        {
            available: can('products.write'),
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
        <div class="flex flex-wrap gap-4 text-sm font-medium text-brand-800">
            <Link v-if="can('settings.read')" :href="koalaImportRoutes.settings" class="hover:underline">
                Impostazioni sorgente
            </Link>
            <Link href="/admin/catalog/products/import/jobs" class="hover:underline">Storico importazioni</Link>
        </div>
        <Card title="Scegli cosa importare">
            <ul class="divide-y divide-zinc-100">
                <li v-for="type in importTypes" :key="type.href" class="py-4 first:pt-0 last:pb-0">
                    <Link :href="type.href" class="text-sm font-semibold text-brand-800 hover:underline">
                        {{ type.title }}
                    </Link>
                    <p class="mt-1 text-sm text-zinc-600">{{ type.description }}</p>
                </li>
            </ul>
        </Card>
    </div>
</template>
