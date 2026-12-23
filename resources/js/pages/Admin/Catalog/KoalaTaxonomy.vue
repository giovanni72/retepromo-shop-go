<script setup lang="ts">
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import messagesIT from '../../../../translations/ui/adminCatalog.json';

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

const tr = useInterfaceLanguage(messagesIT);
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
    <Head :title="tr('Categories and brands from Koala')" />
    <PageHeader
        :title="tr('Categories and brands from Koala')"
        :description="tr('Import the tree of categories and brands from the Koala source.')"
    >
        <template #actions>
            <ButtonLink v-if="can('categories.read')" href="/admin/catalog/categories" variant="secondary">{{
                tr('Categories')
            }}</ButtonLink>
            <ButtonLink v-if="can('brands.read')" href="/admin/catalog/brands" variant="secondary">{{
                tr('Brands')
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
                        ? [{ label: tr('Impostazioni sorgente', 'Source settings'), href: koalaImportRoutes.settings }]
                        : []),
                ]"
            />
        </template>
    </PageHeader>
    <Card v-if="!moduleEnabled" :title="tr('Source Koala')" icon="box">
        <p class="text-sm text-zinc-700">{{ tr('Enable the Koala Import module to read the source.') }}</p>
        <Link
            v-if="can('operations.read')"
            href="/admin/modules"
            class="w-fit text-sm font-semibold text-mare-800 hover:underline"
        >
            {{ tr('Go to Modules') }}
        </Link>
    </Card>
    <Card v-else-if="!configured" :title="tr('Source Koala')" icon="box">
        <p class="text-sm text-zinc-700">{{ tr('Set up the MySQL source to import categories and brands.') }}</p>
    </Card>
    <template v-else>
        <Alert v-if="form.errors.kind || form.errors.source_revision" tone="error">
            {{ form.errors.kind || form.errors.source_revision }}
        </Alert>
        <div class="grid grid-cols-1 items-start gap-6 md:grid-cols-2">
            <Card v-if="can('categories.write')" :title="tr('Categories')" icon="box">
                <p class="text-sm text-zinc-700">
                    {{
                        tr(
                            'Imports the whole tree with hierarchy, order, status and descriptions available. The already received categories keep the local changes.',
                        )
                    }}
                </p>
                <Button class="self-start" :disabled="form.processing" @click="start('categories')">{{
                    tr('Import categories')
                }}</Button>
            </Card>
            <Card v-if="can('brands.write')" :title="tr('Brands')" icon="box">
                <p class="text-sm text-zinc-700">
                    {{ tr('Adds missing trademarks and reuses local brands with a corresponding name.') }}
                </p>
                <label v-if="logosAvailable" class="flex items-center gap-2 text-sm font-semibold">
                    <FormCheckbox v-model="form.import_logos" /> {{ tr('Complete the missing logos') }}
                </label>
                <Alert v-if="form.errors.import_logos" tone="error">
                    {{ form.errors.import_logos }}
                </Alert>
                <Button class="self-start" :disabled="form.processing" @click="start('brands')">{{
                    tr('Import brands')
                }}</Button>
            </Card>
        </div>
    </template>
</template>
