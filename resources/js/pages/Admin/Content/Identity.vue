<script setup lang="ts">
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import messagesIT from '../../../../translations/ui/adminContent.json';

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
import { storeLogoLabel } from '../../../components/catalog/photos';
import { mediaRef } from '../../../types/media';

const tr = useInterfaceLanguage(messagesIT);
type Identity = {
    name: string;
    legal_name: string;
    vat_number: string;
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
    { value: '', label: tr('No country') },
    ...props.countries
        .map((value) => ({ value, label: names.of(value) ?? value }))
        .sort((a, b) => a.label.localeCompare(b.label, 'it')),
];
const fields = [
    { key: 'legal_name', label: tr('Social reasons'), max: 160 },
    { key: 'vat_number', label: tr('VAT registration number'), max: 32 },
    { key: 'contact_email', label: tr('Contact Email'), max: 254, type: 'email' },
    { key: 'phone', label: tr('Phone'), max: 40, type: 'tel' },
    { key: 'address', label: tr('Address'), max: 160 },
    { key: 'postal_code', label: 'CAP', max: 20 },
    { key: 'city', label: tr('City'), max: 80 },
    { key: 'region', label: tr('Province or region'), max: 80 },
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
    <Head :title="tr('Identity of the store')" />
    <PageHeader
        :title="tr('Identity of the store')"
        :description="tr('Name, logo, icon and public contacts displayed in the showcase, in emails and documents.')"
    />
    <form class="grid gap-6" @submit.prevent="save">
        <Card :title="tr('Brand')" icon="box">
            <ModelInput
                id="store-name"
                v-model="form.name"
                :label="tr('Store name')"
                :placeholder="defaultName"
                maxlength="80"
                :error="form.errors.name"
            />
            <div class="grid gap-4 sm:grid-cols-2">
                <ImageField v-model="logo" :label="storeLogoLabel()" :error="form.errors.logo_media_id" />
                <ImageField v-model="favicon" :label="tr('Icon of the card')" :error="form.errors.favicon_media_id" />
            </div>
        </Card>
        <Card :title="tr('Public contacts')" icon="users">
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
                    :label="tr('Country')"
                    :options="countries"
                    :error="form.errors.country"
                />
            </div>
        </Card>
        <Card :title="tr('Visibility of the store')" icon="settings">
            <label class="flex items-start gap-2 text-sm text-zinc-900">
                <FormCheckbox v-model="form.indexing_enabled" class="mt-0.5" />
                {{ tr('Allow search engines to index public pages.') }}
            </label>
            <Alert v-if="form.errors.indexing_enabled" tone="error">
                {{ form.errors.indexing_enabled }}
            </Alert>
            <label class="flex items-start gap-2 text-sm text-zinc-900">
                <FormCheckbox v-model="form.maintenance_enabled" class="mt-0.5" />
                {{ tr('Activate window maintenance. Backoffice remains accessible.') }}
            </label>
        </Card>
        <Alert v-if="form.errors.revision" tone="error">{{ form.errors.revision }}</Alert>
        <FormActionBar
            v-if="canWrite()"
            :message="
                tr(
                    'Salva per aggiornare vetrina, email e documenti.',
                    'Save to update the storefront, emails and documents.',
                )
            "
        >
            <Button type="submit" icon="check" :disabled="form.processing || !form.isDirty">{{
                tr('Save Settings')
            }}</Button>
        </FormActionBar>
    </form>
</template>
