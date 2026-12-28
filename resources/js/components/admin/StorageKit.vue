<script setup lang="ts">
import { ref, computed } from 'vue';
import type { Account } from './StorageFields.vue';
import Button from '../Button.vue';
import Alert from '../Alert.vue';
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messages from '../../../translations/ui/adminPanel.json';
const tr = useInterfaceLanguage(messages);
const props = defineProps<{ recipient?: string; invalid?: boolean }>();
const account = defineModel<Account>({ required: true });
const password = defineModel<string>('password', { required: true });
const expected = ref(''),
    failed = ref(false),
    busy = ref(false);
const safe = typeof window !== 'undefined' && window.isSecureContext;
const user = computed({
    get: () => account.value.user,
    set: (value: string) => {
        const name = value.trim();
        account.value = {
            user: name,
            host: name + '.your-storagebox.de',
            recipient: props.recipient || account.value.recipient,
        };
    },
});
async function download() {
    busy.value = true;
    failed.value = false;
    account.value.recipient = expected.value = '';
    try {
        const { generateX25519Identity, identityToRecipient } = await import('age-encryption');
        const secret = await generateX25519Identity();
        const recipient = await identityToRecipient(secret);
        const url = URL.createObjectURL(
            new Blob(['# RetePromo Storage Box\n# public key: ' + recipient + '\n' + secret + '\n'], {
                type: 'text/plain',
            }),
        );
        const link = document.createElement('a');
        link.href = url;
        link.download = 'retepromo-' + recipient.slice(0, 17) + '.agekey';
        link.click();
        setTimeout(() => URL.revokeObjectURL(url), 30000);
        expected.value = recipient;
    } catch {
        failed.value = true;
    } finally {
        busy.value = false;
    }
}
async function verify(event: Event) {
    const input = event.target as HTMLInputElement;
    const file = input.files?.[0];
    input.value = '';
    account.value.recipient = '';
    busy.value = true;
    failed.value = true;
    try {
        if (!file || file.size > 4096) return;
        const keys = (await file.text()).split(/\r?\n/).filter((s) => s && !s.startsWith('#'));
        if (keys.length !== 1 || !keys[0].startsWith('AGE-SECRET-KEY-1')) return;
        const { identityToRecipient } = await import('age-encryption');
        if ((await identityToRecipient(keys[0])) !== expected.value) return;
        account.value.recipient = expected.value;
        failed.value = false;
    } catch {
        failed.value = true;
    } finally {
        busy.value = false;
    }
}
</script>
<template>
    <Alert v-if="!safe || invalid" tone="error">{{
        tr(
            'Controlla il kit di recupero e usa HTTPS o localhost.',
            'Check the recovery kit and use HTTPS or localhost.',
        )
    }}</Alert>
    <div v-else class="grid min-w-0 gap-3 text-sm">
        <div class="grid gap-3 sm:grid-cols-2">
            <label
                >{{ tr('Subaccount SFTP Hetzner', 'Hetzner SFTP subaccount')
                }}<input
                    class="form-field"
                    v-model="user"
                    autocomplete="off"
                    required
                    pattern="u[0-9]{1,12}-sub[0-9]{1,8}"
                    placeholder="u123456-sub1"
            /></label>
            <label
                >{{ tr('Password del subaccount Hetzner', 'Hetzner subaccount password')
                }}<input
                    class="form-field"
                    v-model="password"
                    type="password"
                    autocomplete="new-password"
                    required
                    maxlength="1024"
            /></label>
        </div>
        <p>
            {{
                tr(
                    'La password serve una volta per autorizzare SSH. Il nodo prova SFTP e verifica il primo backup della configurazione.',
                    'The password is used once to authorise SSH. The node tests SFTP and verifies the first configuration backup.',
                )
            }}
        </p>
        <p v-if="recipient" class="break-all text-zinc-600">
            {{ tr('Usa la chiave di recupero del centrale', 'Use the central recovery key') }} ·
            {{ recipient.slice(0, 17) }}…
        </p>
        <p v-else-if="account.recipient" role="status" class="text-emerald-800">
            {{ tr('Kit di recupero verificato', 'Recovery kit verified') }}
        </p>
        <div v-else class="grid min-w-0 gap-2 rounded-lg bg-zinc-50 p-3">
            <p>
                {{
                    tr(
                        'Crea il kit di recupero su questo dispositivo. Al server viene inviata solo la chiave pubblica.',
                        'Create the recovery kit on this device. Only the public key is sent to the server.',
                    )
                }}
            </p>
            <Button type="button" class="justify-self-start" variant="secondary" :disabled="busy" @click="download">{{
                tr('Scarica kit di recupero', 'Download recovery kit')
            }}</Button>
            <label v-if="expected" class="min-w-0"
                >{{
                    tr(
                        'Seleziona il file scaricato per verificarlo sul dispositivo. Conservane una copia sicura offline. Senza questo file potresti perdere l’accesso ai backup.',
                        'Select the downloaded file to verify it locally. Keep a safe offline copy. Without this file you may lose access to backups.',
                    )
                }}<input class="mt-2 block w-full min-w-0" type="file" :disabled="busy" @change="verify"
            /></label>
            <Alert v-if="failed && !busy" tone="error">{{
                tr(
                    'Controlla il kit di recupero e usa HTTPS o localhost.',
                    'Check the recovery kit and use HTTPS or localhost.',
                )
            }}</Alert>
        </div>
    </div>
</template>
