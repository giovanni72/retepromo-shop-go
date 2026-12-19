<script setup lang="ts">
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
    { value: '', label: 'Seleziona' },
    { value: 'exclusive', label: 'IVA esclusa' },
    { value: 'inclusive', label: 'IVA inclusa' },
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
        error.value = cause instanceof Error ? cause.message : 'Impossibile leggere i marchi da Koala.';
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
    <Head title="Importazione da Koala" />
    <PageHeader
        title="Importazione da Koala"
        description="Importa in bozza i prodotti di un marchio dalla sorgente Koala."
    >
        <template #actions>
            <ButtonLink href="/admin/catalog/products/import/jobs" variant="secondary">Storico importazioni</ButtonLink>
        </template>
        <template #nav>
            <PageNav
                label="Importazione Koala"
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
    <Card title="Importa i prodotti di un marchio" icon="box">
        <p v-if="!moduleEnabled" class="text-sm text-zinc-700">
            Abilita il modulo Importazione Koala per leggere la sorgente.
            <Link
                v-if="allowed('operations.read')"
                href="/admin/modules"
                class="font-semibold text-mare-800 hover:underline"
            >
                Vai a Moduli
            </Link>
        </p>
        <p v-else-if="!configured" class="text-sm text-zinc-700">Configura la sorgente Koala per leggere i marchi.</p>
        <Alert v-else-if="!currencyMatches" tone="error">
            La valuta Koala ({{ sourceCurrency }}) deve coincidere con quella del negozio ({{ currency }}).
        </Alert>
        <template v-else>
            <div class="flex flex-wrap items-center gap-3">
                <Button type="button" variant="secondary" :disabled="loading || form.processing" @click="readBrands">
                    {{ loading ? 'Lettura in corso…' : 'Leggi marchi da Koala' }}
                </Button>
                <Alert v-if="error" tone="error">{{ error }}</Alert>
                <p
                    v-else-if="form.source_revision !== null && !brands.length"
                    role="status"
                    class="text-sm text-zinc-700"
                >
                    Nessun marchio disponibile nella sorgente.
                </p>
            </div>
            <form v-if="brands.length" class="grid max-w-xl gap-4" @submit.prevent="start">
                <FormSelect
                    id="koala-source-brand"
                    v-model="form.brand_id"
                    label="Marchio Koala"
                    :options="options(brands, 'Seleziona')"
                    :error="form.errors.brand_id"
                    required
                />
                <FormSelect
                    id="koala-target-brand"
                    v-model="form.target_brand_id"
                    label="Marchio nel negozio"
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
                    label="Categoria nel negozio"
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
                    label="Classe IVA"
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
                    label="Prezzi nella sorgente Koala"
                    :options="priceModes"
                    :error="form.errors.source_price_mode"
                    required
                />
                <p class="text-sm text-zinc-700">
                    I nuovi prodotti saranno creati in bozza. Prezzi nel negozio
                    {{ priceMode === 'inclusive' ? 'IVA inclusa' : 'IVA esclusa' }}.
                </p>
                <div v-if="imagesAvailable" class="grid gap-1">
                    <label class="flex items-center gap-2 text-sm font-semibold">
                        <FormCheckbox v-model="form.import_images" />
                        Importa immagine principale, galleria e foto delle varianti
                    </label>
                    <Alert v-if="form.errors.import_images" tone="error">
                        {{ form.errors.import_images }}
                    </Alert>
                </div>
                <Button type="submit" class="justify-self-start" :disabled="form.processing">Avvia importazione</Button>
            </form>
        </template>
    </Card>
</template>
