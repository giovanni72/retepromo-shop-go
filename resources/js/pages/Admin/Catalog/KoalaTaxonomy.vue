<script setup lang="ts">
import Alert from '../../../components/Alert.vue';
import FormCheckbox from '../../../components/FormCheckbox.vue';
import { Head, Link, useForm } from '@inertiajs/vue3';
import ButtonLink from '../../../components/ButtonLink.vue';
import PageNav from '../../../components/PageNav.vue';
import PageHeader from '../../../components/PageHeader.vue';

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
    <PageHeader
        title="Categorie e marchi da Koala"
        description="Importa l’albero delle categorie e i marchi dalla sorgente Koala."
    >
        <template #actions>
            <ButtonLink v-if="can('categories.read')" href="/admin/catalog/categories" variant="secondary"
                >Categorie</ButtonLink
            >
            <ButtonLink v-if="can('brands.read')" href="/admin/catalog/brands" variant="secondary">Marchi</ButtonLink>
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
    <Card v-if="!moduleEnabled" title="Sorgente Koala" icon="box">
        <p class="text-sm text-zinc-700">Abilita il modulo Importazione Koala per leggere la sorgente.</p>
        <Link
            v-if="can('operations.read')"
            href="/admin/modules"
            class="w-fit text-sm font-semibold text-mare-800 hover:underline"
        >
            Vai a Moduli
        </Link>
    </Card>
    <Card v-else-if="!configured" title="Sorgente Koala" icon="box">
        <p class="text-sm text-zinc-700">Configura la sorgente MySQL per importare categorie e marchi.</p>
    </Card>
    <template v-else>
        <Alert v-if="form.errors.kind || form.errors.source_revision" tone="error">
            {{ form.errors.kind || form.errors.source_revision }}
        </Alert>
        <div class="grid grid-cols-1 items-start gap-6 md:grid-cols-2">
            <Card v-if="can('categories.write')" title="Categorie" icon="box">
                <p class="text-sm text-zinc-700">
                    Importa tutto l’albero con gerarchia, ordine, stato e descrizioni disponibili. Le categorie già
                    ricevute mantengono le modifiche locali.
                </p>
                <Button class="self-start" :disabled="form.processing" @click="start('categories')"
                    >Importa categorie</Button
                >
            </Card>
            <Card v-if="can('brands.write')" title="Marchi" icon="box">
                <p class="text-sm text-zinc-700">
                    Aggiunge i marchi mancanti e riusa i marchi locali con un nome corrispondente.
                </p>
                <label v-if="logosAvailable" class="flex items-center gap-2 text-sm font-semibold">
                    <FormCheckbox v-model="form.import_logos" /> Completa i loghi mancanti
                </label>
                <Alert v-if="form.errors.import_logos" tone="error">
                    {{ form.errors.import_logos }}
                </Alert>
                <Button class="self-start" :disabled="form.processing" @click="start('brands')">Importa marchi</Button>
            </Card>
        </div>
    </template>
</template>
