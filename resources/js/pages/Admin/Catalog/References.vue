<script setup lang="ts">
import { Head, Link, setLayoutProps, useForm } from '@inertiajs/vue3';
import { ref } from 'vue';

import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import FormField from '../../../components/FormField.vue';
import FormSelect from '../../../components/FormSelect.vue';
import ModelInput from '../../../components/catalog/ModelInput.vue';
import { choiceOptions, type CatalogReferences } from '../../../types/catalog';

defineProps<{ references: CatalogReferences }>();
setLayoutProps({ title: 'Categorie, marchi e IVA' });
const kind = ref('categories');
const kinds = [
    { value: 'categories', label: 'Categoria' },
    { value: 'brands', label: 'Marchio' },
];
const form = useForm({
    name: '',
    slug: '',
    description: '',
    parent_id: null as number | null,
    sort_order: 0 as number | null,
    logo_key: '',
});

function save() {
    form.post(`/admin/catalog/references/${kind.value}`, { preserveScroll: true, onSuccess: () => form.reset() });
}
</script>

<template>
    <Head title="Categorie, marchi e IVA" />
    <Link href="/admin/catalog/products" class="w-fit text-sm font-semibold text-brand-800 hover:underline"
        >Torna ai prodotti</Link
    >
    <div class="grid max-w-6xl gap-5 lg:grid-cols-[minmax(0,2fr)_minmax(17rem,1fr)]">
        <div class="grid gap-4 sm:grid-cols-2">
            <Card title="Categorie">
                <p v-if="!references.categories.length" class="text-sm text-zinc-600">Nessuna categoria.</p>
                <ul v-else class="divide-y divide-zinc-100 text-sm">
                    <li v-for="choice in references.categories" :key="choice.id" class="py-2">{{ choice.name }}</li>
                </ul>
            </Card>
            <Card title="Marchi">
                <p v-if="!references.brands.length" class="text-sm text-zinc-600">Nessun marchio.</p>
                <ul v-else class="divide-y divide-zinc-100 text-sm">
                    <li v-for="choice in references.brands" :key="choice.id" class="py-2">{{ choice.name }}</li>
                </ul>
            </Card>
            <Card title="Classi fiscali" class="sm:col-span-2">
                <ul class="divide-y divide-zinc-100 text-sm">
                    <li v-for="choice in references.taxClasses" :key="choice.id" class="py-2">{{ choice.name }}</li>
                </ul>
            </Card>
        </div>
        <Card title="Nuova voce" class="self-start">
            <form class="flex flex-col gap-4" @submit.prevent="save">
                <FormSelect id="kind" label="Tipo" v-model="kind" :options="kinds" />
                <ModelInput
                    v-model="form.name"
                    id="name"
                    label="Nome"
                    maxlength="120"
                    :error="form.errors.name"
                    required
                />
                <ModelInput
                    v-model="form.slug"
                    id="slug"
                    label="Slug"
                    hint="Se vuoto viene generato dal nome."
                    maxlength="160"
                    :error="form.errors.slug"
                />
                <FormField
                    id="description"
                    label="Descrizione"
                    :error="form.errors.description"
                    v-slot="{ describedBy }"
                >
                    <textarea
                        id="description"
                        v-model="form.description"
                        rows="3"
                        maxlength="4000"
                        :aria-describedby="describedBy"
                        class="form-field"
                    />
                </FormField>
                <FormSelect
                    v-if="kind === 'categories'"
                    id="parent_id"
                    label="Categoria superiore"
                    :model-value="String(form.parent_id ?? '')"
                    :options="choiceOptions(references.categories, 'Nessuna')"
                    :error="form.errors.parent_id"
                    @update:model-value="form.parent_id = Number($event ?? 0) || null"
                />
                <ModelInput
                    v-else
                    v-model="form.logo_key"
                    id="logo_key"
                    label="Indirizzo del logo"
                    maxlength="2048"
                    :error="form.errors.logo_key"
                />
                <ModelInput
                    v-model="form.sort_order"
                    id="sort_order"
                    label="Ordinamento"
                    min="0"
                    max="999999"
                    type="number"
                    :error="form.errors.sort_order"
                    required
                />
                <Button type="submit" :disabled="form.processing">Crea voce</Button>
            </form>
        </Card>
    </div>
</template>
