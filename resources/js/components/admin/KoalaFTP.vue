<script setup lang="ts">
import Alert from '../Alert.vue';
import FormCheckbox from '../FormCheckbox.vue';
import { useForm } from '@inertiajs/vue3';

import { useAdminPermissions } from '../../composables/adminPermissions';
import Badge from '../Badge.vue';
import Button from '../Button.vue';
import Card from '../Card.vue';
import FormSelect from '../FormSelect.vue';
import ModelInput from '../catalog/ModelInput.vue';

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
    { value: 'required', label: 'FTPS esplicito' },
    { value: 'implicit', label: 'FTPS implicito' },
    { value: 'disabled', label: 'FTP senza TLS' },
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
    <Card title="Sorgente immagini FTP" icon="image">
        <Badge class="w-fit" :variant="settings.configured ? 'cielo' : 'sabbia'">
            {{ settings.configured ? 'Configurata' : 'Facoltativa' }}
        </Badge>
        <p class="text-sm text-zinc-700">Usa un account che possa leggere i file della cartella immagini Koala.</p>
        <form class="grid max-w-xl gap-4" @submit.prevent="save">
            <fieldset :disabled="!allowed('integrations.write') || form.processing" class="grid gap-4">
                <div class="grid gap-4 sm:grid-cols-[minmax(0,1fr)_8rem]">
                    <ModelInput
                        id="koala-ftp-host"
                        v-model="form.host"
                        label="Host FTP"
                        maxlength="253"
                        :error="form.errors.host"
                        required
                    />
                    <ModelInput
                        id="koala-ftp-port"
                        v-model="form.port"
                        label="Porta FTP"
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
                    label="Utente FTP"
                    maxlength="128"
                    autocomplete="off"
                    :error="form.errors.username"
                    required
                />
                <ModelInput
                    id="koala-ftp-password"
                    v-model="form.password"
                    label="Password FTP"
                    type="password"
                    autocomplete="new-password"
                    maxlength="1024"
                    :required="!settings.configured"
                    :error="form.errors.password"
                    :hint="
                        settings.configured
                            ? 'Lascia vuoto per mantenere la password della connessione salvata.'
                            : undefined
                    "
                />
                <ModelInput
                    id="koala-ftp-root"
                    v-model="form.root_directory"
                    label="Cartella immagini"
                    maxlength="512"
                    :error="form.errors.root_directory"
                    hint="Indica la cartella che contiene i percorsi immagine registrati in Koala."
                    required
                />
                <div class="grid gap-4 sm:grid-cols-[minmax(0,1fr)_10rem]">
                    <FormSelect
                        id="koala-ftp-tls"
                        v-model="form.tls_mode"
                        label="Sicurezza della connessione FTP"
                        :options="tlsModes"
                        :error="form.errors.tls_mode"
                    />
                    <ModelInput
                        id="koala-ftp-timeout"
                        v-model="form.timeout_seconds"
                        label="Tempo limite (s)"
                        type="number"
                        min="1"
                        max="60"
                        :error="form.errors.timeout_seconds"
                        required
                    />
                </div>
                <label class="flex items-center gap-2 text-sm font-semibold">
                    <FormCheckbox v-model="form.passive" /> Modalità passiva
                </label>
            </fieldset>
            <Alert v-if="form.errors.revision" tone="error">{{ form.errors.revision }}</Alert>
            <Button
                v-if="allowed('integrations.write')"
                type="submit"
                class="justify-self-start"
                :disabled="form.processing"
            >
                Salva sorgente immagini
            </Button>
        </form>
    </Card>
</template>
