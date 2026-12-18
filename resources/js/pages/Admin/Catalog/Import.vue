<script setup lang="ts">
import { Head, useForm } from '@inertiajs/vue3';
import PageNav from '../../../components/PageNav.vue';
import PageHeader from '../../../components/PageHeader.vue';
import { computed, ref, watch } from 'vue';

import Badge from '../../../components/Badge.vue';
import Accordion from '../../../components/Accordion.vue';
import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import FormTextarea from '../../../components/FormTextarea.vue';
import ModelInput from '../../../components/catalog/ModelInput.vue';
import { jsonRequest } from '../../../types/requests';
import type { CatalogOption, CatalogReferences } from '../../../types/catalog';

const props = defineProps<{
    priceMode: string;
    currency: string;
    references: CatalogReferences;
    options: CatalogOption[];
}>();
const path = '/admin/catalog/products/import';
const form = useForm({ payload: '', import_token: '', currency: props.currency, source: '' });
const sourceName = computed(() => form.source.trim());
const error = ref('');
const loading = ref(false);
type Result = {
    name: string;
    model: string;
    variants: number;
    source_id?: string;
    state: 'pending' | 'skipped' | 'failed';
    problem?: string;
};
const preview = ref<Result[]>([]);
const example = JSON.stringify(
    [
        {
            name: 'Borraccia',
            model: 'BORRACCIA-01',
            slug: 'borraccia-01',
            price: '12,20',
            stock: 10,
            minimum_quantity: 1,
            packs: 1,
        },
    ],
    null,
    2,
);
watch([() => form.payload, () => form.source], () => {
    form.import_token = '';
    form.clearErrors();
    preview.value = [];
    error.value = '';
});

async function readFile(event: Event) {
    const input = event.target as HTMLInputElement;
    const file = input.files?.[0];
    input.value = '';
    if (!file) return;
    if (file.size > 512 * 1024) {
        error.value = 'Il file supera 512 KiB.';
        return;
    }
    try {
        form.payload = await file.text();
    } catch {
        error.value = 'Impossibile leggere il file.';
    }
}
async function inspect() {
    loading.value = true;
    error.value = '';
    form.clearErrors();
    form.import_token = '';
    preview.value = [];
    const payload = form.payload;
    const source = form.source;
    try {
        const response = await jsonRequest<{ summary: Result[]; token: string }>(path + '/preview', 'post', {
            payload,
            source,
            currency: form.currency,
        });
        if (payload !== form.payload || source !== form.source) return;
        form.import_token = response.token;
        preview.value = response.summary;
    } catch (cause) {
        if (payload === form.payload && source === form.source)
            error.value = cause instanceof Error ? cause.message : 'Anteprima non disponibile.';
    } finally {
        loading.value = false;
    }
}
function commit() {
    if (form.import_token) form.post(path);
}
</script>

<template>
    <Head title="Importazione prodotti" />
    <PageHeader
        title="Importazione prodotti"
        back-href="/admin/catalog/products"
        back-label="Prodotti"
        description="Importa prodotti in bozza da un file o da una sorgente, verificandoli prima di pubblicarli."
    >
        <template #nav>
            <PageNav
                label="Importazioni"
                :items="[
                    { label: 'Importa prodotti', href: '/admin/catalog/products/import', exact: true },
                    { label: 'Storico importazioni', href: '/admin/catalog/products/import/jobs' },
                    ...($page.props.koalaEnabled
                        ? [{ label: 'Importa da Koala', href: '/admin/catalog/products/import/koala' }]
                        : []),
                ]"
            />
        </template>
    </PageHeader>
    <div class="grid items-start gap-4 lg:grid-cols-[minmax(0,1.3fr)_minmax(0,1fr)]">
        <Card title="Importa prodotti in bozza" icon="box">
            <form class="grid gap-3" @submit.prevent="inspect">
                <ModelInput
                    id="catalog-source"
                    v-model="form.source"
                    maxlength="64"
                    label="Sorgente per importare in background"
                    hint="Facoltativa. Riusa la stessa sorgente per riconoscere gli articoli già importati."
                    :error="form.errors.source"
                />
                <label class="grid gap-1 text-sm font-semibold"
                    >File JSON
                    <input type="file" accept=".json,application/json" class="text-sm font-normal" @change="readFile" />
                </label>
                <FormTextarea
                    id="catalog-payload"
                    label="Contenuto JSON"
                    :error="form.errors.payload || error"
                    v-model="form.payload"
                    class="font-mono text-sm"
                    rows="14"
                    spellcheck="false"
                    required
                />
                <Button
                    type="submit"
                    class="justify-self-start"
                    :disabled="loading || form.processing || !form.payload.trim()"
                    >Verifica importazione</Button
                >
            </form>
            <template v-if="preview.length">
                <ul class="divide-y divide-zinc-100 border-t border-zinc-200" aria-label="Anteprima importazione">
                    <li
                        v-for="row in preview"
                        :key="row.source_id || row.model"
                        class="flex flex-wrap justify-between gap-2 py-2 text-sm"
                    >
                        <div class="min-w-0">
                            <p class="break-words">{{ row.name }} · {{ row.model }}</p>
                            <p v-if="row.problem" class="mt-1 break-words text-red-700">{{ row.problem }}</p>
                        </div>
                        <span v-if="!sourceName">{{ row.variants }} varianti</span>
                        <Badge v-else :variant="row.state === 'pending' ? 'cielo' : 'sabbia'">
                            {{
                                row.state === 'pending'
                                    ? 'Da importare'
                                    : row.state === 'skipped'
                                      ? 'Già ricevuto'
                                      : 'Errore'
                            }}
                        </Badge>
                    </li>
                </ul>
                <Button
                    class="self-start"
                    :disabled="loading || form.processing || !form.import_token"
                    @click="commit"
                    >{{ sourceName ? 'Accoda lotto' : `Crea ${preview.length} bozze` }}</Button
                >
            </template>
        </Card>
        <Card title="Formato" icon="box">
            <p class="text-sm">
                I prezzi sono in {{ currency }}, {{ priceMode === 'inclusive' ? 'IVA inclusa' : 'IVA esclusa' }}. Il
                file può contenere fino a 100 prodotti. Modello, indirizzo e SKU devono essere univoci.
            </p>
            <pre class="overflow-x-auto rounded-lg bg-sabbia-100 p-3 text-xs">{{ example }}</pre>
            <Accordion
                :items="[
                    { id: 'format', title: 'Campi aggiuntivi e varianti' },
                    { id: 'references', title: 'ID utilizzabili' },
                ]"
            >
                <template #item-format>
                    <p class="mt-2">
                        Usa <code>category_id</code>, <code>brand_id</code> e <code>tax_class_id</code> per i
                        riferimenti. <code>image_key</code> e <code>gallery</code> accettano riferimenti alla libreria
                        come <code>media:12</code>.
                    </p>
                    <p class="mt-2">
                        Con una sorgente, ogni prodotto richiede <code>source_id</code>, l’identificativo stabile nel
                        sistema di origine.
                    </p>
                    <p class="mt-2">
                        Per le varianti indica <code>option_ids</code> e un array <code>variants</code>. Ogni riga
                        accetta <code>sku</code>, <code>price</code>, <code>stock</code>, <code>active</code>,
                        <code>value_ids</code> nell’ordine delle opzioni e <code>image_key</code>.
                    </p>
                </template>
                <template #item-references>
                    <dl class="mt-2 grid gap-2">
                        <div>
                            <dt class="font-medium">Categorie</dt>
                            <dd v-for="item in references.categories" :key="item.id">
                                {{ item.id }} · {{ item.name }}
                            </dd>
                        </div>
                        <div>
                            <dt class="font-medium">Marchi</dt>
                            <dd v-for="item in references.brands" :key="item.id">{{ item.id }} · {{ item.name }}</dd>
                        </div>
                        <div>
                            <dt class="font-medium">Classi IVA</dt>
                            <dd v-for="item in references.taxClasses" :key="item.id">
                                {{ item.id }} · {{ item.name }}
                            </dd>
                        </div>
                        <div v-for="option in options" :key="option.id">
                            <dt class="font-medium">Opzione {{ option.id }} · {{ option.name }}</dt>
                            <dd v-for="value in option.values" :key="value.id">{{ value.id }} · {{ value.name }}</dd>
                        </div>
                    </dl>
                </template>
            </Accordion>
        </Card>
    </div>
</template>
