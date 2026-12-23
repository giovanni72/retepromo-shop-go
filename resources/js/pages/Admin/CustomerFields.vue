<script setup lang="ts">
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';

import Alert from '../../components/Alert.vue';
import { useAdminPermissions } from '../../composables/adminPermissions';
import { Head, Link, useForm } from '@inertiajs/vue3';
import FormActionBar from '../../components/FormActionBar.vue';
import PageHeader from '../../components/PageHeader.vue';

import Button from '../../components/Button.vue';
import Card from '../../components/Card.vue';
import FormSelect from '../../components/FormSelect.vue';
import { customerTypes, type CustomerField, type CustomerFieldChoices } from '../../types/customer-fields';

const tr = useInterfaceLanguage(messagesIT);
const props = defineProps<{
    revision: number;
    sections: { title: string; fields: CustomerField[] }[];
    choices: CustomerFieldChoices;
    registration: { revision: number; mode: 'session' | 'immediate' | 'confirmation' };
}>();

const form = useForm({
    revision: props.revision,
    choices: { private: { ...props.choices.private }, business: { ...props.choices.business } },
});

const modes = [
    { value: 'hidden', label: tr('Hidden') },
    { value: 'optional', label: tr('Optional [2]') },
    { value: 'required', label: tr('Obligation') },
];
const registration = useForm({ revision: props.registration.revision, mode: props.registration.mode as string });
const registrationModes = [
    { value: 'session', label: tr('Email check after login') },
    { value: 'immediate', label: tr('Instant activation') },
    { value: 'confirmation', label: tr('Email confirmation before login') },
];

function saveRegistration() {
    registration.put('/admin/settings/customer-fields/registration', {
        preserveScroll: true,
        onSuccess: () =>
            registration.defaults({ revision: props.registration.revision, mode: props.registration.mode }).reset(),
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
const canWrite = () => allowed('registration.write');
</script>

<template>
    <Head :title="tr('Customer fields [2]')" />
    <PageHeader
        :title="tr('Customer fields [2]')"
        :description="
            tr('Enable accounts and fields required to private individuals and companies in registration and checkout.')
        "
    />

    <Card :title="tr('Customer registration')" icon="list">
        <form class="grid max-w-xl gap-4" @submit.prevent="saveRegistration">
            <fieldset class="grid gap-4" :disabled="!canWrite()">
                <FormSelect
                    id="customer-registration-mode"
                    v-model="registration.mode"
                    :label="tr('Account activation')"
                    :options="registrationModes"
                    :error="registration.errors.mode"
                />
                <Link
                    v-if="registration.mode === 'confirmation' && allowed('email.read')"
                    href="/admin/settings/email?view=transport"
                    class="w-fit text-sm font-medium text-mare-800 hover:underline"
                >
                    {{ tr('SMTP settings') }}
                </Link>
            </fieldset>
            <Alert v-if="registration.errors.revision" tone="error">
                {{ registration.errors.revision }}
            </Alert>
            <Button
                v-if="canWrite()"
                type="submit"
                class="justify-self-start"
                :disabled="registration.processing || !registration.isDirty"
            >
                {{ tr('Save registration') }}
            </Button>
        </form>
    </Card>
    <form class="flex w-full flex-col gap-6" @submit.prevent="save">
        <Alert v-if="form.errors.choices || form.errors.revision" tone="error">
            {{ form.errors.choices || form.errors.revision }}
        </Alert>

        <Card v-for="section in sections" :key="section.title" :title="section.title" icon="users">
            <fieldset
                v-for="field in section.fields"
                :key="field.name"
                class="grid min-w-0 gap-2 border-b border-zinc-100 pb-3 last:border-0 last:pb-0 sm:grid-cols-2"
            >
                <legend class="mb-1 text-sm font-semibold text-zinc-900">{{ field.label }}</legend>
                <p v-if="field.locked" class="text-sm text-zinc-600 sm:col-span-2">{{ tr('Always mandatory') }}</p>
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
        <FormActionBar
            v-if="canWrite()"
            :message="
                form.isDirty
                    ? tr('Ci sono modifiche da salvare.', 'There are unsaved changes.')
                    : tr(
                          'Scegli quali campi mostrare e quali richiedere.',
                          'Choose which fields to show and which to require.',
                      )
            "
        >
            <Button type="submit" icon="check" :disabled="form.processing || !form.isDirty">{{
                tr('Save Settings')
            }}</Button>
        </FormActionBar>
    </form>
</template>
