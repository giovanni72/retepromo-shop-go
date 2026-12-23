<script setup lang="ts">
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';

import Alert from '../Alert.vue';
import ModelInput from '../catalog/ModelInput.vue';
import { ref } from 'vue';

import Button from '../Button.vue';
import Card from '../Card.vue';
import FormTextarea from '../FormTextarea.vue';
import { jsonRequest } from '../../types/requests';

const tr = useInterfaceLanguage(messagesIT);
defineProps<{ fingerprints: string[]; editable: boolean }>();
const emit = defineEmits<{ changed: [] }>();

const base = '/admin/modules/publishers';
const selected = ref<{ fingerprint?: string }>();
const key = ref('');
const password = ref('');
const error = ref('');
const saving = ref(false);

function choose(fingerprint?: string) {
    selected.value = { fingerprint };
    key.value = '';
    password.value = '';
    error.value = '';
}

function cancel() {
    selected.value = undefined;
    key.value = '';
    password.value = '';
    error.value = '';
}

async function submit() {
    if (!selected.value || saving.value) return;
    const { fingerprint } = selected.value;
    error.value = '';
    saving.value = true;
    try {
        if (fingerprint) {
            await jsonRequest(`${base}/${fingerprint}`, 'delete', { password: password.value });
        } else {
            await jsonRequest(base, 'post', { public_key: key.value, password: password.value });
        }
        cancel();
        emit('changed');
    } catch (cause) {
        error.value =
            cause instanceof Error ? cause.message : tr('It is impossible to update the register of signatories.');
    } finally {
        password.value = '';
        saving.value = false;
    }
}
</script>

<template>
    <Card :title="tr('Signatories of modules')" icon="box">
        <p v-if="!fingerprints.length" class="text-sm text-zinc-600">{{ tr('No authorized signatories.') }}</p>
        <ul v-else class="grid gap-2">
            <li
                v-for="fingerprint in fingerprints"
                :key="fingerprint"
                class="flex flex-wrap items-center justify-between gap-2"
            >
                <code class="min-w-0 text-xs break-all text-zinc-700">{{ fingerprint }}</code>
                <Button
                    v-if="editable"
                    type="button"
                    size="sm"
                    variant="secondary"
                    :aria-label="tr('Revoca firmatario :a', 'Revoke signer :a', { a: fingerprint })"
                    :disabled="saving"
                    @click="choose(fingerprint)"
                >
                    {{ tr('Revoke') }}
                </Button>
            </li>
        </ul>
        <Button v-if="editable && !selected" type="button" class="w-fit" @click="choose()">{{
            tr('Signatory authorization')
        }}</Button>

        <form v-if="editable && selected" class="grid max-w-xl gap-3" @submit.prevent="submit">
            <div v-if="selected.fingerprint" class="grid gap-1">
                <p class="text-sm text-zinc-700">
                    {{ tr('The revocation blocks the use of this signature for the packages to be installed.') }}
                </p>
                <code class="text-xs break-all text-zinc-700">{{ selected.fingerprint }}</code>
            </div>
            <FormTextarea
                v-else
                id="module-publisher-key"
                :label="tr('Public key Ed25519 in PEM format')"
                v-model="key"
                class="min-h-24 font-mono"
                spellcheck="false"
                maxlength="4096"
                required
            />
            <ModelInput
                id="module-publisher-password"
                :label="tr('Confirm with your password')"
                v-model="password"
                type="password"
                autocomplete="current-password"
                required
            />
            <Alert v-if="error" tone="error">{{ error }}</Alert>
            <div class="flex flex-wrap gap-2">
                <Button type="submit" :disabled="saving">{{
                    selected.fingerprint ? tr('Revocation confirmation') : tr('Confirmation of authorisation')
                }}</Button>
                <Button type="button" variant="secondary" :disabled="saving" @click="cancel">{{ tr('Cancel') }}</Button>
            </div>
        </form>
    </Card>
</template>
