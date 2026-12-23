<script setup lang="ts">
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';

import Alert from '../Alert.vue';
import FormCheckbox from '../FormCheckbox.vue';
import { useForm } from '@inertiajs/vue3';
import { watch } from 'vue';

import Button from '../Button.vue';
import Card from '../Card.vue';
import FormSelect from '../FormSelect.vue';
import ModelInput from '../catalog/ModelInput.vue';

const tr = useInterfaceLanguage(messagesIT);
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
    { value: 'tls', label: tr('TLS direct') },
    { value: 'local', label: tr('Loopback without TLS') },
];
const sourceLabels: Record<SMTPSettings['source'], string> = {
    panel: tr('Impostazioni del pannello', 'Panel settings'),
    environment: tr('Impostazioni del server', 'Server settings'),
    log: tr('Registro di sviluppo', 'Development log'),
    other: tr('Trasporto configurato dal server', 'Transport configured by the server'),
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
    <Card :title="tr('SMTP transport')" icon="envelope">
        <div class="mb-5 flex flex-wrap items-center gap-x-3 gap-y-1 text-sm">
            <span class="font-semibold text-zinc-900">{{ sourceLabels[settings.source] }}</span>
            <span v-if="settings.enabled" class="rounded bg-emerald-50 px-2 py-1 text-emerald-800">{{
                tr('Active sending')
            }}</span>
            <span v-else-if="settings.source === 'panel'" class="rounded bg-sabbia-100 px-2 py-1">{{
                tr('Suspended shipment')
            }}</span>
        </div>
        <p v-if="settings.source === 'other'" class="text-sm text-zinc-600">
            {{ tr('Active transport is managed by the server configuration.') }}
        </p>
        <form v-else class="grid gap-5" @submit.prevent="save">
            <fieldset :disabled="!writable" class="grid gap-5">
                <label class="flex items-center gap-2 text-sm font-medium">
                    <FormCheckbox v-model="form.enabled" />
                    {{ tr('Enable SMTP sending') }}
                </label>
                <div class="grid gap-4 lg:grid-cols-2">
                    <div
                        class="grid content-start gap-4 border-b border-zinc-200 pb-4 lg:border-r lg:border-b-0 lg:pr-4 lg:pb-0"
                    >
                        <h3 class="font-semibold text-zinc-900">{{ tr('Connection') }}</h3>
                        <ModelInput
                            id="smtp-host"
                            v-model="form.host"
                            :label="tr('SMTP server')"
                            maxlength="253"
                            :required="form.enabled"
                            :error="form.errors.host"
                        />
                        <div class="grid gap-3 sm:grid-cols-2">
                            <ModelInput
                                id="smtp-port"
                                v-model="form.port"
                                :label="tr('Port')"
                                type="number"
                                min="1"
                                max="65535"
                                required
                                :error="form.errors.port"
                            />
                            <FormSelect
                                id="smtp-security"
                                v-model="form.security"
                                :label="tr('Security')"
                                :options="securityOptions"
                                :error="form.errors.security"
                            />
                        </div>
                        <ModelInput
                            id="smtp-timeout"
                            v-model="form.timeout_seconds"
                            :label="tr('Timeout in seconds')"
                            type="number"
                            min="3"
                            max="25"
                            required
                            :error="form.errors.timeout_seconds"
                        />
                        <ModelInput
                            id="smtp-username"
                            v-model="form.username"
                            :label="tr('Username')"
                            maxlength="254"
                            autocomplete="off"
                            :error="form.errors.username"
                        />
                        <ModelInput
                            id="smtp-password"
                            v-model="form.password"
                            type="password"
                            :label="tr('Password SMTP', 'SMTP password')"
                            maxlength="1024"
                            autocomplete="new-password"
                            :disabled="form.clear_password"
                            :hint="settings.has_password ? tr('Configured password. Fill to replace it.') : undefined"
                            :error="form.errors.password"
                        />
                        <label v-if="settings.has_password" class="flex items-center gap-2 text-sm">
                            <FormCheckbox
                                v-model="form.clear_password"
                                @change="form.clear_password && form.reset('password')"
                            />
                            {{ tr('Remove saved password') }}
                        </label>
                    </div>
                    <div class="grid content-start gap-4">
                        <h3 class="font-semibold text-zinc-900">{{ tr('Mindful and Answers') }}</h3>
                        <ModelInput
                            id="smtp-sender-name"
                            v-model="form.sender_name"
                            :label="tr('Name of the sender')"
                            maxlength="120"
                            :error="form.errors.sender_name"
                        />
                        <ModelInput
                            id="smtp-sender-email"
                            v-model="form.sender_email"
                            :label="tr('Email of the sender')"
                            type="email"
                            maxlength="254"
                            :required="form.enabled"
                            :error="form.errors.sender_email"
                        />
                        <ModelInput
                            id="smtp-reply-to"
                            v-model="form.reply_to"
                            :label="tr('Address for answers')"
                            type="email"
                            maxlength="254"
                            :error="form.errors.reply_to"
                        />
                    </div>
                </div>
            </fieldset>
            <Alert v-if="form.errors.revision" tone="error">{{ form.errors.revision }}</Alert>
            <Alert v-if="check.errors.connection" tone="error">
                {{ check.errors.connection }}
            </Alert>
            <div v-if="writable" class="flex flex-wrap gap-3">
                <Button type="submit" :disabled="form.processing || check.processing">{{
                    tr('Save SMTP settings')
                }}</Button>
                <Button
                    type="button"
                    variant="secondary"
                    :disabled="!settings.enabled || form.isDirty || check.processing"
                    @click="checkConnection"
                >
                    {{ tr('Secure connection verification') }}
                </Button>
            </div>
        </form>
    </Card>
</template>
