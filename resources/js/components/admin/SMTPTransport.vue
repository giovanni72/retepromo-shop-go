<script setup lang="ts">
import { useForm } from '@inertiajs/vue3';
import { watch } from 'vue';

import Button from '../Button.vue';
import Card from '../Card.vue';
import FormSelect from '../FormSelect.vue';
import ModelInput from '../catalog/ModelInput.vue';

export type SMTPSettings = {
    revision: number;
    enabled: boolean;
    source: 'panel' | 'environment' | 'log' | 'other';
    host: string;
    port: number;
    security: string;
    username: string;
    has_password: boolean;
    timeout_seconds: number;
    sender_email: string;
    sender_name: string;
    reply_to: string;
};

const props = defineProps<{ settings: SMTPSettings; writable: boolean }>();
const securityOptions = [
    { value: 'starttls', label: 'STARTTLS' },
    { value: 'tls', label: 'TLS diretto' },
    { value: 'local', label: 'Loopback senza TLS' },
];
const sourceLabels: Record<SMTPSettings['source'], string> = {
    panel: 'Impostazioni del pannello',
    environment: 'Impostazioni del server',
    log: 'Registro di sviluppo',
    other: 'Trasporto configurato dal server',
};

function formValues(settings: SMTPSettings) {
    return {
        revision: settings.revision,
        enabled: settings.enabled,
        host: settings.host,
        port: settings.port as number | null,
        security: settings.security,
        username: settings.username,
        timeout_seconds: settings.timeout_seconds as number | null,
        sender_email: settings.sender_email,
        sender_name: settings.sender_name,
        reply_to: settings.reply_to,
        password: '',
        clear_password: false,
    };
}
const form = useForm(formValues(props.settings));
const check = useForm<{ connection?: string }>({});

watch(
    () => props.settings.revision,
    () => form.defaults(formValues(props.settings)).reset(),
);

function save() {
    check.clearErrors();
    form.put('/admin/settings/email/transport', {
        preserveScroll: true,
        onFinish: () => form.reset('password'),
    });
}

function checkConnection() {
    check.post('/admin/settings/email/check', { preserveScroll: true });
}
</script>

<template>
    <Card title="Trasporto SMTP">
        <div class="mb-5 flex flex-wrap items-center gap-x-3 gap-y-1 text-sm">
            <span class="font-semibold text-zinc-900">{{ sourceLabels[settings.source] }}</span>
            <span v-if="settings.enabled" class="rounded bg-emerald-50 px-2 py-1 text-emerald-800">Invio attivo</span>
            <span v-else-if="settings.source === 'panel'" class="rounded bg-sabbia-100 px-2 py-1">Invio sospeso</span>
        </div>
        <p v-if="settings.source === 'other'" class="text-sm text-zinc-600">
            Il trasporto attivo è gestito dalla configurazione del server.
        </p>
        <form v-else class="grid gap-5" @submit.prevent="save">
            <fieldset :disabled="!writable" class="grid gap-5">
                <label class="flex items-center gap-2 text-sm font-medium">
                    <input v-model="form.enabled" type="checkbox" class="size-4 accent-brand-800" />
                    Abilita l’invio SMTP
                </label>
                <div class="grid gap-4 lg:grid-cols-2">
                    <div
                        class="grid content-start gap-4 border-b border-zinc-200 pb-4 lg:border-r lg:border-b-0 lg:pr-4 lg:pb-0"
                    >
                        <h3 class="font-semibold text-zinc-900">Connessione</h3>
                        <ModelInput
                            id="smtp-host"
                            v-model="form.host"
                            label="Server SMTP"
                            maxlength="253"
                            :required="form.enabled"
                            :error="form.errors.host"
                        />
                        <div class="grid gap-3 sm:grid-cols-2">
                            <ModelInput
                                id="smtp-port"
                                v-model="form.port"
                                label="Porta"
                                type="number"
                                min="1"
                                max="65535"
                                required
                                :error="form.errors.port"
                            />
                            <FormSelect
                                id="smtp-security"
                                v-model="form.security"
                                label="Sicurezza"
                                :options="securityOptions"
                                :error="form.errors.security"
                            />
                        </div>
                        <ModelInput
                            id="smtp-timeout"
                            v-model="form.timeout_seconds"
                            label="Timeout in secondi"
                            type="number"
                            min="3"
                            max="25"
                            required
                            :error="form.errors.timeout_seconds"
                        />
                        <ModelInput
                            id="smtp-username"
                            v-model="form.username"
                            label="Nome utente"
                            maxlength="254"
                            autocomplete="off"
                            :error="form.errors.username"
                        />
                        <ModelInput
                            id="smtp-password"
                            v-model="form.password"
                            type="password"
                            label="Password SMTP"
                            maxlength="1024"
                            autocomplete="new-password"
                            :disabled="form.clear_password"
                            :hint="settings.has_password ? 'Password configurata. Compila per sostituirla.' : undefined"
                            :error="form.errors.password"
                        />
                        <label v-if="settings.has_password" class="flex items-center gap-2 text-sm">
                            <input
                                v-model="form.clear_password"
                                type="checkbox"
                                class="size-4 accent-brand-800"
                                @change="form.clear_password && form.reset('password')"
                            />
                            Rimuovi la password salvata
                        </label>
                    </div>
                    <div class="grid content-start gap-4">
                        <h3 class="font-semibold text-zinc-900">Mittente e risposte</h3>
                        <ModelInput
                            id="smtp-sender-name"
                            v-model="form.sender_name"
                            label="Nome del mittente"
                            maxlength="120"
                            :error="form.errors.sender_name"
                        />
                        <ModelInput
                            id="smtp-sender-email"
                            v-model="form.sender_email"
                            label="Email del mittente"
                            type="email"
                            maxlength="254"
                            :required="form.enabled"
                            :error="form.errors.sender_email"
                        />
                        <ModelInput
                            id="smtp-reply-to"
                            v-model="form.reply_to"
                            label="Indirizzo per le risposte"
                            type="email"
                            maxlength="254"
                            :error="form.errors.reply_to"
                        />
                    </div>
                </div>
            </fieldset>
            <p v-if="form.errors.revision" role="alert" class="text-sm text-red-700">{{ form.errors.revision }}</p>
            <p v-if="check.errors.connection" role="alert" class="text-sm text-red-700">
                {{ check.errors.connection }}
            </p>
            <div v-if="writable" class="flex flex-wrap gap-3">
                <Button type="submit" :disabled="form.processing || check.processing">Salva impostazioni SMTP</Button>
                <Button
                    type="button"
                    variant="sabbia"
                    :disabled="!settings.enabled || form.isDirty || check.processing"
                    @click="checkConnection"
                >
                    Verifica connessione salvata
                </Button>
            </div>
        </form>
    </Card>
</template>
