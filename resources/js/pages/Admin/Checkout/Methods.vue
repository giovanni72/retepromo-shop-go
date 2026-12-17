<script setup lang="ts">
import FormCheckbox from '../../../components/FormCheckbox.vue';
import { useAdminPermissions } from '../../../composables/adminPermissions';
import { Head, Link, setLayoutProps, useForm } from '@inertiajs/vue3';
import { watch } from 'vue';

import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import FormMultiSelect from '../../../components/FormMultiSelect.vue';
import { countryOptions, type MethodSettings } from '../../../types/checkout-methods';

const props = defineProps<{
    countries: string[];
    settings: MethodSettings;
    checkoutSettings: {
        guest_enabled: boolean;
    };
    enabledCountries: string[];
}>();
setLayoutProps({ title: 'Impostazioni checkout' });
const path = '/admin/catalog/checkout-methods';
function configurationSnapshot() {
    return {
        guest_enabled: props.checkoutSettings.guest_enabled,
        countries: [...props.enabledCountries],
        fiscal_revision: props.settings.revision,
    };
}
const destinations = countryOptions(props.countries);
const config = useForm(configurationSnapshot());
function resetConfiguration() {
    config.defaults(configurationSnapshot()).reset();
}
watch(
    () => props.settings.revision,
    () => {
        if (!config.isDirty && !config.processing) resetConfiguration();
    },
);
const allowed = useAdminPermissions();
const canWrite = () => allowed('settings.write');
</script>

<template>
    <Head title="Impostazioni checkout" />
    <nav aria-label="Configurazione checkout" class="flex flex-wrap gap-4 text-sm font-semibold text-brand-800">
        <Link href="/admin/settings/shipping" class="hover:underline">Spedizioni</Link>
        <Link href="/admin/settings/payments" class="hover:underline">Pagamenti</Link>
        <Link href="/admin/settings/countries" class="hover:underline">Paesi abilitati</Link>
    </nav>
    <Link
        v-if="allowed('taxes.read')"
        href="/admin/catalog/taxes"
        class="w-fit text-sm font-medium text-brand-800 hover:underline"
        >Gestisci classi fiscali</Link
    >
    <Link href="/admin/settings/order-statuses" class="w-fit text-sm font-medium text-brand-800 hover:underline"
        >Gestisci stati ordine</Link
    >
    <Card title="Destinazioni e accesso al checkout">
        <form
            class="grid max-w-xl gap-3"
            @submit.prevent="config.put(path + '/settings', { preserveScroll: true, onSuccess: resetConfiguration })"
        >
            <FormMultiSelect
                id="enabled-countries"
                label="Paesi abilitati agli ordini"
                :error="config.errors.countries"
                v-model="config.countries"
                :options="destinations"
                size="5"
            />
            <label class="flex items-center gap-2 text-sm"
                ><FormCheckbox v-model="config.guest_enabled" /> Consenti ordini senza account</label
            >
            <div v-if="config.errors.fiscal_revision" role="alert" class="text-sm text-red-700">
                <p>{{ config.errors.fiscal_revision }}</p>
                <Link :href="path" class="mt-1 inline-block font-semibold underline">Ricarica configurazione</Link>
            </div>
            <Link
                v-if="allowed('email.read')"
                href="/admin/settings/email"
                class="w-fit text-sm font-medium text-brand-800 hover:underline"
            >
                Configura le notifiche email
            </Link>
            <Button v-if="canWrite()" type="submit" class="justify-self-start" :disabled="config.processing"
                >Salva impostazioni</Button
            >
        </form>
    </Card>
</template>
