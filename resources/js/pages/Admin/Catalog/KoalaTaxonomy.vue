<script setup lang="ts">
import FormCheckbox from '../../../components/FormCheckbox.vue';
import { Head, Link, setLayoutProps, useForm } from '@inertiajs/vue3';

import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import { useAdminPermissions } from '../../../composables/adminPermissions';
import { koalaImportRoutes } from '../../../types/catalog-import';

const props = defineProps<{
    configured: boolean;
    moduleEnabled: boolean;
    sourceRevision: number;
    logosAvailable: boolean;
}>();
setLayoutProps({ title: 'Categorie e marchi da Koala' });
const can = useAdminPermissions();
const form = useForm({ kind: '', source_revision: props.sourceRevision, import_logos: props.logosAvailable });
function start(kind: 'categories' | 'brands') {
    form.clearErrors();
    form.kind = kind;
    form.post(koalaImportRoutes.taxonomy);
}
</script>

<template>
    <Head title="Categorie e marchi da Koala" />
    <div class="flex flex-wrap gap-4 text-sm font-medium text-brand-800">
        <Link :href="koalaImportRoutes.index" class="hover:underline">Importazioni Koala</Link>
        <Link v-if="can('categories.read')" href="/admin/catalog/categories" class="hover:underline">Categorie</Link>
        <Link v-if="can('brands.read')" href="/admin/catalog/brands" class="hover:underline">Marchi</Link>
        <Link href="/admin/catalog/products/import/jobs" class="hover:underline">Storico importazioni</Link>
        <Link v-if="can('settings.read')" :href="koalaImportRoutes.settings" class="hover:underline"
            >Impostazioni sorgente</Link
        >
    </div>
    <Card v-if="!moduleEnabled" title="Sorgente Koala">
        <p class="text-sm text-zinc-700">Abilita il modulo Importazione Koala per leggere la sorgente.</p>
        <Link
            v-if="can('operations.read')"
            href="/admin/modules"
            class="w-fit text-sm font-semibold text-brand-800 hover:underline"
        >
            Vai a Moduli
        </Link>
    </Card>
    <Card v-else-if="!configured" title="Sorgente Koala">
        <p class="text-sm text-zinc-700">Configura la sorgente MySQL per importare categorie e marchi.</p>
    </Card>
    <template v-else>
        <p v-if="form.errors.kind || form.errors.source_revision" role="alert" class="text-sm text-red-700">
            {{ form.errors.kind || form.errors.source_revision }}
        </p>
        <div class="grid grid-cols-1 items-start gap-6 md:grid-cols-2">
            <Card v-if="can('categories.write')" title="Categorie">
                <p class="text-sm text-zinc-700">
                    Importa tutto l’albero con gerarchia, ordine, stato e descrizioni disponibili. Le categorie già
                    ricevute mantengono le modifiche locali.
                </p>
                <Button class="self-start" :disabled="form.processing" @click="start('categories')"
                    >Importa categorie</Button
                >
            </Card>
            <Card v-if="can('brands.write')" title="Marchi">
                <p class="text-sm text-zinc-700">
                    Aggiunge i marchi mancanti e riusa i marchi locali con un nome corrispondente.
                </p>
                <label v-if="logosAvailable" class="flex items-center gap-2 text-sm font-semibold">
                    <FormCheckbox v-model="form.import_logos" /> Completa i loghi mancanti
                </label>
                <p v-if="form.errors.import_logos" role="alert" class="text-sm text-red-700">
                    {{ form.errors.import_logos }}
                </p>
                <Button class="self-start" :disabled="form.processing" @click="start('brands')">Importa marchi</Button>
            </Card>
        </div>
    </template>
</template>
