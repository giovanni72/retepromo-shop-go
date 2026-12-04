<script setup lang="ts">
import { ref } from 'vue';

import Button from '../Button.vue';
import Card from '../Card.vue';
import FormField from '../FormField.vue';
import { jsonRequest } from '../../types/requests';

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
        error.value = cause instanceof Error ? cause.message : 'Impossibile aggiornare il registro dei firmatari.';
    } finally {
        password.value = '';
        saving.value = false;
    }
}
</script>

<template>
    <Card title="Firmatari dei moduli">
        <p v-if="!fingerprints.length" class="text-sm text-zinc-600">Nessun firmatario autorizzato.</p>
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
                    variant="sabbia"
                    :aria-label="`Revoca firmatario ${fingerprint}`"
                    :disabled="saving"
                    @click="choose(fingerprint)"
                >
                    Revoca
                </Button>
            </li>
        </ul>
        <Button v-if="editable && !selected" type="button" class="w-fit" @click="choose()">Autorizza firmatario</Button>

        <form v-if="editable && selected" class="grid max-w-xl gap-3" @submit.prevent="submit">
            <div v-if="selected.fingerprint" class="grid gap-1">
                <p class="text-sm text-zinc-700">
                    La revoca blocca l’uso di questa firma per i pacchetti da installare.
                </p>
                <code class="text-xs break-all text-zinc-700">{{ selected.fingerprint }}</code>
            </div>
            <FormField v-else id="module-publisher-key" label="Chiave pubblica Ed25519 in formato PEM">
                <textarea
                    id="module-publisher-key"
                    v-model="key"
                    class="form-field min-h-24 font-mono"
                    spellcheck="false"
                    maxlength="4096"
                    required
                />
            </FormField>
            <FormField id="module-publisher-password" label="Conferma con la tua password">
                <input
                    id="module-publisher-password"
                    v-model="password"
                    class="form-field"
                    type="password"
                    autocomplete="current-password"
                    required
                />
            </FormField>
            <p v-if="error" role="alert" class="text-sm text-red-700">{{ error }}</p>
            <div class="flex flex-wrap gap-2">
                <Button type="submit" :disabled="saving">{{
                    selected.fingerprint ? 'Conferma revoca' : 'Conferma autorizzazione'
                }}</Button>
                <Button type="button" variant="sabbia" :disabled="saving" @click="cancel">Annulla</Button>
            </div>
        </form>
    </Card>
</template>
