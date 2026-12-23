<script setup lang="ts">
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';

import Alert from '../Alert.vue';
import FormCheckbox from '../FormCheckbox.vue';
import { useForm } from '@inertiajs/vue3';

import { useAdminPermissions } from '../../composables/adminPermissions';
import Badge from '../Badge.vue';
import Button from '../Button.vue';
import Card from '../Card.vue';
import FormSelect from '../FormSelect.vue';
import ModelInput from '../catalog/ModelInput.vue';

const tr = useInterfaceLanguage(messagesIT);
export type KoalaFTPSettings = {
    revision: number;
    host: string;
    port: number | null;
    username: string;
    tls_mode: string;
    root_directory: string;
    passive: boolean;
    timeout_seconds: number | null;
    configured: boolean;
};

const props = defineProps<{ settings: KoalaFTPSettings }>();
const allowed = useAdminPermissions();
const form = useForm({ ...props.settings, password: '' });
const tlsModes = [
    { value: 'required', label: tr('FTPS explicit') },
    { value: 'implicit', label: tr('Implied FTPS') },
    { value: 'disabled', label: tr('FTP without TLS') },
];

function save() {
    form.put('/admin/settings/koala/ftp', {
        preserveScroll: true,
        onSuccess: (page) => {
            form.defaults({ ...(page.props.ftp as KoalaFTPSettings), password: '' });
            form.reset();
        },
        onFinish: () => form.reset('password'),
    });
}
</script>

<template>
    <Card :title="tr('Supporting FTP Images')" icon="image">
        <Badge class="w-fit" :variant="settings.configured ? 'cielo' : 'sabbia'">
            {{ settings.configured ? tr('Configured') : tr('Optional') }}
        </Badge>
        <p class="text-sm text-zinc-700">{{ tr('Use an account that can read the Koala image folder files.') }}</p>
        <form class="grid max-w-xl gap-4" @submit.prevent="save">
            <fieldset :disabled="!allowed('integrations.write') || form.processing" class="grid gap-4">
                <div class="grid gap-4 sm:grid-cols-[minmax(0,1fr)_8rem]">
                    <ModelInput
                        id="koala-ftp-host"
                        v-model="form.host"
                        :label="tr('FTP Host')"
                        maxlength="253"
                        :error="form.errors.host"
                        required
                    />
                    <ModelInput
                        id="koala-ftp-port"
                        v-model="form.port"
                        :label="tr('FTP port')"
                        type="number"
                        min="1"
                        max="65535"
                        :error="form.errors.port"
                        required
                    />
                </div>
                <ModelInput
                    id="koala-ftp-username"
                    v-model="form.username"
                    :label="tr('FTP user')"
                    maxlength="128"
                    autocomplete="off"
                    :error="form.errors.username"
                    required
                />
                <ModelInput
                    id="koala-ftp-password"
                    v-model="form.password"
                    :label="tr('Password FTP', 'FTP password')"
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
                <ModelInput
                    id="koala-ftp-root"
                    v-model="form.root_directory"
                    :label="tr('Image folder')"
                    maxlength="512"
                    :error="form.errors.root_directory"
                    :hint="tr('Indicates the folder that contains the recorded image paths in Koala.')"
                    required
                />
                <div class="grid gap-4 sm:grid-cols-[minmax(0,1fr)_10rem]">
                    <FormSelect
                        id="koala-ftp-tls"
                        v-model="form.tls_mode"
                        :label="tr('Security of FTP connection')"
                        :options="tlsModes"
                        :error="form.errors.tls_mode"
                    />
                    <ModelInput
                        id="koala-ftp-timeout"
                        v-model="form.timeout_seconds"
                        :label="tr('Limit time (s)')"
                        type="number"
                        min="1"
                        max="60"
                        :error="form.errors.timeout_seconds"
                        required
                    />
                </div>
                <label class="flex items-center gap-2 text-sm font-semibold">
                    <FormCheckbox v-model="form.passive" /> {{ tr('Passive mode') }}
                </label>
            </fieldset>
            <Alert v-if="form.errors.revision" tone="error">{{ form.errors.revision }}</Alert>
            <Button
                v-if="allowed('integrations.write')"
                type="submit"
                class="justify-self-start"
                :disabled="form.processing"
            >
                {{ tr('Save Source Images') }}
            </Button>
        </form>
    </Card>
</template>
