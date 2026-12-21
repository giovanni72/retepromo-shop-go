<script setup lang="ts">
import FormCheckbox from '../../../components/FormCheckbox.vue';
import { useAdminPermissions } from '../../../composables/adminPermissions';
import { Head, useForm } from '@inertiajs/vue3';
import Alert from '../../../components/Alert.vue';
import FormActionBar from '../../../components/FormActionBar.vue';
import PageHeader from '../../../components/PageHeader.vue';
import { computed } from 'vue';

import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import FormSelect from '../../../components/FormSelect.vue';
import ModelInput from '../../../components/catalog/ModelInput.vue';
import ImageField from '../../../components/media/ImageField.vue';
import { mediaRef } from '../../../types/media';

type Identity = {
    name: string;
    legal_name: string;
    contact_email: string;
    phone: string;
    address: string;
    postal_code: string;
    city: string;
    region: string;
    country: string;
    logo_media_id: number | null;
    favicon_media_id: number | null;
    indexing_enabled: boolean;
    maintenance_enabled: boolean;
    revision: number;
};
const props = defineProps<{ store: Identity; countries: string[]; defaultName: string }>();
const form = useForm({ ...props.store });
const logo = computed({
    get: () => (form.logo_media_id ? mediaRef(form.logo_media_id) : ''),
    set: (value) => {
        form.logo_media_id = value.startsWith('media:') ? Number(value.slice(6)) : null;
    },
});
const favicon = computed({
    get: () => (form.favicon_media_id ? mediaRef(form.favicon_media_id) : ''),
    set: (value) => {
        form.favicon_media_id = value.startsWith('media:') ? Number(value.slice(6)) : null;
    },
});
const names = new Intl.DisplayNames('it', { type: 'region' });
const countries = [
    { value: '', label: 'Nessun paese' },
    ...props.countries
        .map((value) => ({ value, label: names.of(value) ?? value }))
        .sort((a, b) => a.label.localeCompare(b.label, 'it')),
];
const fields = [
    { key: 'legal_name', label: 'Ragione sociale', max: 160 },
    { key: 'contact_email', label: 'Email di contatto', max: 254, type: 'email' },
    { key: 'phone', label: 'Telefono', max: 40, type: 'tel' },
    { key: 'address', label: 'Indirizzo', max: 160 },
    { key: 'postal_code', label: 'CAP', max: 20 },
    { key: 'city', label: 'Comune', max: 80 },
    { key: 'region', label: 'Provincia o regione', max: 80 },
] as const;
function save() {
    form.put('/admin/content/identity', {
        preserveScroll: true,
        onSuccess: () => form.defaults({ ...props.store }).reset(),
    });
}
const allowed = useAdminPermissions();
const canWrite = () => allowed('settings.write');
</script>
<template>
    <Head title="Identità del negozio" />
    <PageHeader
        title="Identità del negozio"
        description="Nome, logo, icona e contatti pubblici mostrati in vetrina, nelle email e nei documenti."
    />
    <form class="grid gap-6" @submit.prevent="save">
        <Card title="Marchio" icon="box">
            <ModelInput
                id="store-name"
                v-model="form.name"
                label="Nome del negozio"
                :placeholder="defaultName"
                maxlength="80"
                :error="form.errors.name"
            />
            <div class="grid gap-4 sm:grid-cols-2">
                <ImageField
                    v-model="logo"
                    label="Logo (dimensioni consigliate: 288 × 108 px)"
                    :error="form.errors.logo_media_id"
                />
                <ImageField v-model="favicon" label="Icona della scheda" :error="form.errors.favicon_media_id" />
            </div>
        </Card>
        <Card title="Contatti pubblici" icon="users">
            <div class="grid gap-3 sm:grid-cols-2">
                <ModelInput
                    v-for="field in fields"
                    :key="field.key"
                    :id="'store-' + field.key"
                    v-model="form[field.key]"
                    :label="field.label"
                    :type="'type' in field ? field.type : 'text'"
                    :maxlength="field.max"
                    :error="form.errors[field.key]"
                />
                <FormSelect
                    id="store-country"
                    v-model="form.country"
                    label="Paese"
                    :options="countries"
                    :error="form.errors.country"
                />
            </div>
        </Card>
        <Card title="Visibilità del negozio" icon="settings">
            <label class="flex items-start gap-2 text-sm text-zinc-900">
                <FormCheckbox v-model="form.indexing_enabled" class="mt-0.5" />
                Consenti ai motori di ricerca di indicizzare le pagine pubbliche.
            </label>
            <Alert v-if="form.errors.indexing_enabled" tone="error">
                {{ form.errors.indexing_enabled }}
            </Alert>
            <label class="flex items-start gap-2 text-sm text-zinc-900">
                <FormCheckbox v-model="form.maintenance_enabled" class="mt-0.5" />
                Attiva la manutenzione della vetrina. Il backoffice resta accessibile.
            </label>
        </Card>
        <Alert v-if="form.errors.revision" tone="error">{{ form.errors.revision }}</Alert>
        <FormActionBar v-if="canWrite()" message="Salva per aggiornare vetrina, email e documenti.">
            <Button type="submit" icon="check" :disabled="form.processing || !form.isDirty">Salva impostazioni</Button>
        </FormActionBar>
    </form>
</template>
