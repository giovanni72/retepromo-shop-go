<script setup lang="ts">
import FormCheckbox from '../../components/FormCheckbox.vue';
import { useAdminPermissions } from '../../composables/adminPermissions';
import { Head, Link, setLayoutProps, useForm } from '@inertiajs/vue3';

import Button from '../../components/Button.vue';
import Card from '../../components/Card.vue';
import FormSelect from '../../components/FormSelect.vue';
import { customerTypes, type CustomerField, type CustomerFieldChoices } from '../../types/customer-fields';

const props = defineProps<{
    revision: number;
    sections: { title: string; fields: CustomerField[] }[];
    choices: CustomerFieldChoices;
    registration: { revision: number; mode: 'session' | 'immediate' | 'confirmation'; guest_enabled: boolean };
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
const registration = useForm({ ...props.registration, mode: props.registration.mode as string });
const registrationModes = [
    { value: 'session', label: 'Verifica email dopo l’accesso' },
    { value: 'immediate', label: 'Attivazione immediata' },
    { value: 'confirmation', label: 'Conferma email prima dell’accesso' },
];

function saveRegistration() {
    registration.put('/admin/settings/customer-fields/registration', {
        preserveScroll: true,
        onSuccess: () => registration.defaults(props.registration).reset(),
    });
}

function save() {
    form.put('/admin/settings/customer-fields', {
        preserveScroll: true,
        onSuccess: () => {
            form.revision = props.revision;
            form.defaults();
        },
    });
}
const allowed = useAdminPermissions();
const canWrite = () => allowed('settings.write');
</script>

<template>
    <Head title="Campi cliente" />

    <div class="w-full max-w-4xl">
        <Card title="Registrazione clienti">
            <form class="grid max-w-lg gap-4" @submit.prevent="saveRegistration">
                <fieldset class="grid gap-4" :disabled="!canWrite()">
                    <FormSelect
                        id="customer-registration-mode"
                        v-model="registration.mode"
                        label="Attivazione account"
                        :options="registrationModes"
                        :error="registration.errors.mode"
                    />
                    <Link
                        v-if="registration.mode === 'confirmation' && allowed('email.read')"
                        href="/admin/settings/email?view=transport"
                        class="w-fit text-sm font-medium text-brand-800 hover:underline"
                    >
                        Impostazioni SMTP
                    </Link>
                    <label class="flex items-center gap-2 text-sm text-zinc-900">
                        <FormCheckbox v-model="registration.guest_enabled" />
                        Consenti ordini senza account
                    </label>
                </fieldset>
                <p v-if="registration.errors.revision" role="alert" class="text-sm text-red-700">
                    {{ registration.errors.revision }}
                </p>
                <Button
                    v-if="canWrite()"
                    type="submit"
                    class="justify-self-start"
                    :disabled="registration.processing || !registration.isDirty"
                >
                    Salva registrazione
                </Button>
            </form>
        </Card>
    </div>
    <form class="flex w-full max-w-4xl flex-col gap-5" @submit.prevent="save">
        <div class="flex flex-wrap items-center justify-between gap-3">
            <p class="max-w-xl text-sm text-zinc-700">
                Imposta quali campi mostrare e quali richiedere ai clienti privati e alle aziende.
            </p>
            <Button v-if="canWrite()" type="submit" :disabled="form.processing || !form.isDirty"
                >Salva impostazioni</Button
            >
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
            <Button v-if="canWrite()" type="submit" :disabled="form.processing">Salva impostazioni</Button>
        </div>
    </form>
</template>
