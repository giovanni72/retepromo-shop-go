<script setup lang="ts">
import { Form, Head, Link, setLayoutProps, useForm } from '@inertiajs/vue3';

import Badge from '../../../components/Badge.vue';
import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import FormField from '../../../components/FormField.vue';
import FormInput from '../../../components/FormInput.vue';
import ModelInput from '../../../components/catalog/ModelInput.vue';
import type { CatalogOption } from '../../../types/catalog';

defineProps<{ options: CatalogOption[] }>();
setLayoutProps({ title: 'Opzioni prodotto' });
const path = '/admin/catalog/options';
const form = useForm({ name: '', sort_order: 0 as number | null, values: '' });

function create() {
    form.transform((data) => ({
        ...data,
        values: data.values
            .split('\n')
            .map((value) => value.trim())
            .filter(Boolean),
    })).post(path, { preserveScroll: true, onSuccess: () => form.reset() });
}
</script>

<template>
    <Head title="Opzioni prodotto" />
    <Link href="/admin/catalog/products" class="w-fit text-sm font-semibold text-brand-800 hover:underline"
        >Torna ai prodotti</Link
    >
    <div class="grid max-w-6xl gap-5 lg:grid-cols-[minmax(0,2fr)_minmax(17rem,1fr)]">
        <div class="flex flex-col gap-4">
            <p v-if="!options.length" class="text-sm text-zinc-600">
                Crea un’opzione, ad esempio Taglia o Colore, con i valori che userai nelle varianti.
            </p>
            <Card v-for="option in options" :key="option.id" :title="option.name">
                <div class="flex flex-wrap gap-2">
                    <Badge v-for="value in option.values" :key="value.id">{{ value.name }}</Badge>
                </div>
                <Form
                    :action="`${path}/${option.id}/values`"
                    method="post"
                    :options="{ preserveScroll: true }"
                    reset-on-success
                    class="flex flex-wrap items-end gap-3"
                    v-slot="{ errors, processing }"
                >
                    <FormInput
                        :id="`value-${option.id}`"
                        name="value_name"
                        label="Nuovo valore"
                        maxlength="80"
                        :error="errors.value_name"
                        required
                    />
                    <FormInput
                        :id="`order-${option.id}`"
                        name="value_sort_order"
                        label="Posizione"
                        type="number"
                        min="0"
                        max="9999"
                        :value="option.values?.length ?? 0"
                        :error="errors.value_sort_order"
                        required
                    />
                    <Button type="submit" variant="cielo" :disabled="processing">Aggiungi valore</Button>
                </Form>
            </Card>
        </div>
        <Card title="Nuova opzione" class="self-start">
            <form class="flex flex-col gap-4" @submit.prevent="create">
                <ModelInput
                    v-model="form.name"
                    id="name"
                    label="Nome"
                    maxlength="80"
                    :error="form.errors.name"
                    placeholder="Es. Colore"
                    required
                />
                <ModelInput
                    v-model="form.sort_order"
                    id="sort_order"
                    label="Posizione"
                    type="number"
                    min="0"
                    max="9999"
                    :error="form.errors.sort_order"
                    required
                />
                <FormField
                    id="values"
                    label="Valori"
                    hint="Un valore per riga"
                    :error="form.errors.values"
                    v-slot="{ describedBy }"
                >
                    <textarea
                        id="values"
                        v-model="form.values"
                        rows="4"
                        maxlength="8100"
                        :aria-describedby="describedBy"
                        class="form-field"
                        required
                    />
                </FormField>
                <Button type="submit" :disabled="form.processing">Crea opzione</Button>
            </form>
        </Card>
    </div>
</template>
