<script setup lang="ts">
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import messagesIT from '../../../../translations/ui/adminSettings.json';

import Alert from '../../../components/Alert.vue';
import { Head, useForm } from '@inertiajs/vue3';
import { koalaImportRoutes } from '../../../types/catalog-import';
import PageNav from '../../../components/PageNav.vue';
import PageHeader from '../../../components/PageHeader.vue';

import Badge from '../../../components/Badge.vue';
import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import FormSelect from '../../../components/FormSelect.vue';
import KoalaFTP, { type KoalaFTPSettings } from '../../../components/admin/KoalaFTP.vue';
import ModelInput from '../../../components/catalog/ModelInput.vue';
import { useAdminPermissions } from '../../../composables/adminPermissions';

const tr = useInterfaceLanguage(messagesIT);
type SourceSettings = {
    revision: number;
    host: string;
    port: number | null;
    database: string;
    username: string;
    tls_mode: string;
    language_id: number | null;
    currency: string;
    configured: boolean;
};

const props = defineProps<{ settings: SourceSettings; ftp: KoalaFTPSettings }>();
const allowed = useAdminPermissions();
const form = useForm({ ...props.settings, password: '' });
const tlsModes = [
    { value: 'verify_identity', label: tr('TLS with server verification') },
    { value: 'required', label: tr('TLS without server verification') },
    { value: 'disabled', label: tr('Connection without TLS') },
];

function save() {
    form.put('/admin/settings/koala', {
        preserveScroll: true,
        onSuccess: (page) => {
            form.defaults({ ...(page.props.settings as SourceSettings), password: '' });
            form.reset();
        },
        onFinish: () => form.reset('password'),
    });
}
</script>

<template>
    <Head :title="tr('Source Koala')" />
    <PageHeader
        :title="tr('Source Koala')"
        :description="tr('Read-only connection to the Koala database and FTP access to images.')"
    >
        <template #nav>
            <PageNav
                :label="tr('Koala import')"
                :items="[
                    { label: tr('Panoramica', 'Overview'), href: koalaImportRoutes.index, exact: true },
                    { label: tr('Prodotti', 'Products'), href: koalaImportRoutes.products },
                    ...(allowed('categories.write', 'brands.write')
                        ? [
                              {
                                  label: tr('Categorie e marchi', 'Categories and brands'),
                                  href: koalaImportRoutes.taxonomy,
                              },
                          ]
                        : []),
                    { label: tr('Impostazioni sorgente', 'Source settings'), href: koalaImportRoutes.settings },
                ]"
            />
        </template>
    </PageHeader>
    <Card :title="tr('MySQL connection')" icon="settings">
        <Badge class="w-fit" :variant="settings.configured ? 'cielo' : 'sabbia'">
            {{ settings.configured ? tr('Configured') : tr('To set up') }}
        </Badge>
        <p class="text-sm text-zinc-700">
            {{ tr('Use a MySQL user with read-only permissions on the Koala database.') }}
        </p>
        <form class="grid max-w-xl gap-4" @submit.prevent="save">
            <fieldset :disabled="!allowed('integrations.write') || form.processing" class="grid gap-4">
                <div class="grid gap-4 sm:grid-cols-[minmax(0,1fr)_8rem]">
                    <ModelInput
                        id="koala-host"
                        v-model="form.host"
                        label="Host"
                        maxlength="253"
                        :error="form.errors.host"
                        required
                    />
                    <ModelInput
                        id="koala-port"
                        v-model="form.port"
                        :label="tr('Port')"
                        type="number"
                        min="1"
                        max="65535"
                        :error="form.errors.port"
                        required
                    />
                </div>
                <ModelInput
                    id="koala-database"
                    v-model="form.database"
                    label="Database"
                    maxlength="64"
                    :error="form.errors.database"
                    required
                />
                <ModelInput
                    id="koala-username"
                    v-model="form.username"
                    :label="tr('User MySQL')"
                    autocomplete="off"
                    maxlength="64"
                    :error="form.errors.username"
                    required
                />
                <ModelInput
                    id="koala-password"
                    v-model="form.password"
                    :label="tr('MySQL')"
                    type="password"
                    autocomplete="new-password"
                    maxlength="1024"
                    :required="!settings.configured"
                    :error="form.errors.password"
                    :hint="
                        settings.configured
                            ? tr('Leave empty to keep the password of the saved connection.')
                            : undefined
                    "
                />
                <FormSelect
                    id="koala-tls"
                    v-model="form.tls_mode"
                    :label="tr('Security of connection')"
                    :options="tlsModes"
                    :error="form.errors.tls_mode"
                />
                <div class="grid gap-4 sm:grid-cols-2">
                    <ModelInput
                        id="koala-language"
                        v-model="form.language_id"
                        :label="tr('Language ID in Koala')"
                        :hint="tr('Use an Italian or English ID present in Koala.')"
                        type="number"
                        min="1"
                        :error="form.errors.language_id"
                        required
                    />
                    <ModelInput
                        id="koala-currency"
                        v-model="form.currency"
                        :label="tr('Rate of source')"
                        maxlength="3"
                        :error="form.errors.currency"
                        required
                    />
                </div>
            </fieldset>
            <Alert v-if="form.errors.revision" tone="error">{{ form.errors.revision }}</Alert>
            <Button
                v-if="allowed('integrations.write')"
                type="submit"
                class="justify-self-start"
                :disabled="form.processing"
            >
                {{ tr('Save Source') }}
            </Button>
        </form>
    </Card>
    <KoalaFTP :settings="ftp" />
</template>
