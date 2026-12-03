<script setup lang="ts">
import { Head, setLayoutProps, useForm } from '@inertiajs/vue3';

import Button from '../../components/Button.vue';
import Card from '../../components/Card.vue';
import FormSelect from '../../components/FormSelect.vue';
import { customerTypes, type CustomerField, type CustomerFieldChoices } from '../../types/customer-fields';

const props = defineProps<{
    revision: number;
    sections: { title: string; fields: CustomerField[] }[];
    choices: CustomerFieldChoices;
}>();

setLayoutProps({ title: 'Campi cliente' });

const form = useForm({
    revision: props.revision,
    choices: { private: { ...props.choices.private }, business: { ...props.choices.business } },
});

const modes = [
    { value: 'hidden', label: 'Nascosto' },
    { value: 'optional', label: 'Facoltativo' },
    { value: 'required', label: 'Obbligatorio' },
];

function save() {
    form.put('/admin/settings/customer-fields', {
        preserveScroll: true,
        onSuccess: () => {
            form.revision = props.revision;
            form.defaults();
        },
    });
}
</script>

<template>
    <Head title="Campi cliente" />

    <form class="flex w-full max-w-4xl flex-col gap-5" @submit.prevent="save">
        <div class="flex flex-wrap items-center justify-between gap-3">
            <p class="max-w-xl text-sm text-zinc-700">
                Imposta quali campi mostrare e quali richiedere ai clienti privati e alle aziende.
            </p>
            <Button type="submit" :disabled="form.processing || !form.isDirty">Salva impostazioni</Button>
        </div>
        <p v-if="form.errors.choices || form.errors.revision" role="alert" class="text-sm text-red-700">
            {{ form.errors.choices || form.errors.revision }}
        </p>

        <Card v-for="section in sections" :key="section.title" :title="section.title">
            <fieldset
                v-for="field in section.fields"
                :key="field.name"
                class="grid min-w-0 gap-2 border-b border-zinc-100 pb-3 last:border-0 last:pb-0 sm:grid-cols-2"
            >
                <legend class="mb-1 text-sm font-semibold text-zinc-900">{{ field.label }}</legend>
                <p v-if="field.locked" class="text-sm text-zinc-600 sm:col-span-2">Sempre obbligatorio</p>
                <template v-else>
                    <FormSelect
                        v-for="kind in customerTypes"
                        :id="`${field.name}-${kind.value}`"
                        :key="kind.value"
                        :label="kind.label"
                        :options="modes"
                        :model-value="form.choices[kind.value][field.name]"
                        @update:model-value="form.choices[kind.value][field.name] = $event ?? 'required'"
                    />
                </template>
            </fieldset>
        </Card>
        <div v-if="form.isDirty" class="flex justify-end">
            <Button type="submit" :disabled="form.processing">Salva impostazioni</Button>
        </div>
    </form>
</template>
