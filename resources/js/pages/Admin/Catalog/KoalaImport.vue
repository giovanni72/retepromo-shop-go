<script setup lang="ts">
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import messagesIT from '../../../../translations/ui/adminCatalog.json';

import Alert from '../../../components/Alert.vue';
import FormCheckbox from '../../../components/FormCheckbox.vue';
import { Head, Link, useForm } from '@inertiajs/vue3';
import ButtonLink from '../../../components/ButtonLink.vue';
import PageNav from '../../../components/PageNav.vue';
import PageHeader from '../../../components/PageHeader.vue';
import { computed, ref } from 'vue';

import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import FormSelect from '../../../components/FormSelect.vue';
import { useAdminPermissions } from '../../../composables/adminPermissions';
import { koalaImportRoutes } from '../../../types/catalog-import';
import type { CatalogReferences } from '../../../types/catalog';
import { jsonRequest } from '../../../types/requests';

const tr = useInterfaceLanguage(messagesIT);
type SourceBrand = { id: number; name: string };
const props = defineProps<{
    configured: boolean;
    moduleEnabled: boolean;
    references: CatalogReferences;
    currency: string;
    sourceCurrency: string;
    priceMode: string;
    defaultTaxClass: number | null;
    imagesAvailable: boolean;
}>();
const path = koalaImportRoutes.products;
const allowed = useAdminPermissions();
const form = useForm({
    brand_id: '',
    target_brand_id: '',
    category_id: '',
    tax_class_id: props.defaultTaxClass?.toString() ?? '',
    source_price_mode: '',
    source_revision: null as number | null,
    import_images: props.imagesAvailable,
});
const loading = ref(false);
const error = ref('');
const brands = ref<SourceBrand[]>([]);
const currencyMatches = computed(() => props.sourceCurrency === props.currency);
const options = (items: { id: number; name: string }[], label: string) => [
    { value: '', label },
    ...items.map(({ id, name }) => ({ value: String(id), label: name })),
];
const priceModes = [
    { value: '', label: tr('Select') },
    { value: 'exclusive', label: tr('Excluding VAT') },
    { value: 'inclusive', label: tr('Including VAT') },
];

async function readBrands() {
    form.reset('brand_id', 'source_revision');
    form.clearErrors('brand_id');
    brands.value = [];
    error.value = '';
    loading.value = true;
    try {
        const result = await jsonRequest<{ brands: SourceBrand[]; revision: number }>(path + '/brands', 'post', {});
        brands.value = result.brands;
        form.source_revision = result.revision;
    } catch (cause) {
        error.value = cause instanceof Error ? cause.message : tr("Can't read the brands from Koala.");
    } finally {
        loading.value = false;
    }
}

function start() {
    if (!currencyMatches.value || form.source_revision === null) return;
    form.transform((data) => ({
        ...data,
        brand_id: Number(data.brand_id),
        target_brand_id: Number(data.target_brand_id),
        category_id: data.category_id ? Number(data.category_id) : null,
        tax_class_id: Number(data.tax_class_id),
    })).post(path);
}
</script>

<template>
    <Head :title="tr('Import by Koala')" />
    <PageHeader
        :title="tr('Import by Koala')"
        :description="tr('Imports in draft the products of a brand from the Koala source.')"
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
                    { label: 'Panoramica', href: koalaImportRoutes.index, exact: true },
                    { label: 'Prodotti', href: koalaImportRoutes.products },
                    ...(allowed('categories.write', 'brands.write')
                        ? [{ label: 'Categorie e marchi', href: koalaImportRoutes.taxonomy }]
                        : []),
                    ...(allowed('integrations.read')
                        ? [{ label: 'Impostazioni sorgente', href: koalaImportRoutes.settings }]
                        : []),
                ]"
            />
        </template>
    </PageHeader>
    <Card :title="tr('Imports the products of a trademark')" icon="box">
        <p v-if="!moduleEnabled" class="text-sm text-zinc-700">
            {{ tr('Enable the Koala Import module to read the source.') }}
            <Link
                v-if="allowed('operations.read')"
                href="/admin/modules"
                class="font-semibold text-mare-800 hover:underline"
            >
                {{ tr('Go to Modules') }}
            </Link>
        </p>
        <p v-else-if="!configured" class="text-sm text-zinc-700">
            {{ tr('Configure the Koala source to read the brands.') }}
        </p>
        <Alert v-else-if="!currencyMatches" tone="error">
            {{ tr('The currency Koala (') }}{{ sourceCurrency }}{{ tr(') must coincide with that of the store (')
            }}{{ currency }}).
        </Alert>
        <template v-else>
            <div class="flex flex-wrap items-center gap-3">
                <Button type="button" variant="secondary" :disabled="loading || form.processing" @click="readBrands">
                    {{ loading ? tr('Reading in progress…') : tr('Read trademarks from Koala') }}
                </Button>
                <Alert v-if="error" tone="error">{{ error }}</Alert>
                <p
                    v-else-if="form.source_revision !== null && !brands.length"
                    role="status"
                    class="text-sm text-zinc-700"
                >
                    {{ tr('No brand available in the source.') }}
                </p>
            </div>
            <form v-if="brands.length" class="grid max-w-xl gap-4" @submit.prevent="start">
                <FormSelect
                    id="koala-source-brand"
                    v-model="form.brand_id"
                    :label="tr('Brand Koala')"
                    :options="options(brands, 'Seleziona')"
                    :error="form.errors.brand_id"
                    required
                />
                <FormSelect
                    id="koala-target-brand"
                    v-model="form.target_brand_id"
                    :label="tr('Brand in store')"
                    :options="
                        options(
                            references.brands.filter((item) => item.active),
                            'Seleziona',
                        )
                    "
                    :error="form.errors.target_brand_id"
                    required
                />
                <FormSelect
                    id="koala-category"
                    v-model="form.category_id"
                    :label="tr('Category in the store')"
                    :options="
                        options(
                            references.categories.filter((item) => item.active),
                            'Nessuna categoria',
                        )
                    "
                    :error="form.errors.category_id"
                />
                <FormSelect
                    id="koala-tax-class"
                    v-model="form.tax_class_id"
                    :label="tr('VAT class')"
                    :options="
                        options(
                            references.taxClasses.filter((item) => item.active),
                            'Seleziona',
                        )
                    "
                    :error="form.errors.tax_class_id"
                    required
                />
                <FormSelect
                    id="koala-price-mode"
                    v-model="form.source_price_mode"
                    :label="tr('Prices in source Koala')"
                    :options="priceModes"
                    :error="form.errors.source_price_mode"
                    required
                />
                <p class="text-sm text-zinc-700">
                    {{ tr('The new products will be created in draft. Prices in the store') }}
                    {{ priceMode === 'inclusive' ? tr('Including VAT') : tr('Excluding VAT') }}.
                </p>
                <div v-if="imagesAvailable" class="grid gap-1">
                    <label class="flex items-center gap-2 text-sm font-semibold">
                        <FormCheckbox v-model="form.import_images" />
                        {{ tr('Import main image, gallery and photos of variants') }}
                    </label>
                    <Alert v-if="form.errors.import_images" tone="error">
                        {{ form.errors.import_images }}
                    </Alert>
                </div>
                <Button type="submit" class="justify-self-start" :disabled="form.processing">{{
                    tr('Starting import')
                }}</Button>
            </form>
        </template>
    </Card>
</template>
