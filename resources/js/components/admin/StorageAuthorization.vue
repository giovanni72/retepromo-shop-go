<script setup lang="ts">
import { ref } from 'vue';
import { jsonRequest } from '../../types/requests';
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messages from '../../../translations/ui/adminPanel.json';
import type { AccountStatus } from './StorageFields.vue';
import Button from '../Button.vue';
import Alert from '../Alert.vue';

const tr = useInterfaceLanguage(messages);
const props = defineProps<{ node: string; user: string; publicKey: string; installer?: boolean }>();
const emit = defineEmits<{ verified: [status: AccountStatus] }>();
const busy = defineModel<boolean>('busy', { required: true });
const open = defineModel<boolean>('open', { default: false });
const secret = ref(''),
    owner = ref(''),
    error = ref(''),
    notice = ref('');
function begin() {
    notice.value = error.value = '';
    if (!window.isSecureContext) {
        error.value = tr(
            'Per inserire la password Hetzner apri il centrale in HTTPS o su localhost.',
            'Open the central panel over HTTPS or on localhost to enter the Hetzner password.',
        );
        return;
    }
    open.value = true;
}
function clear() {
    secret.value = owner.value = '';
}
async function authorize() {
    if (busy.value || !secret.value || !owner.value) return;
    busy.value = true;
    error.value = notice.value = '';
    try {
        const pending = jsonRequest<{ result: string; status?: AccountStatus }>(
            '/admin/shops/storage-authorizations',
            'post',
            {
                node: props.node,
                user: props.user,
                publicKey: props.publicKey,
                installer: !!props.installer,
                password: secret.value,
                current_password: owner.value,
            },
        );
        clear();
        const response = await pending;
        if (response.result === 'sftp') {
            error.value = tr(
                'Chiave verificata. SFTP non riuscito sulla VPS. Ripeti il test SFTP.',
                'Key verified. SFTP failed on the VPS. Retry the SFTP test.',
            );
            open.value = false;
        } else if (response.result !== 'ok')
            error.value = tr(
                'Controlla password del subaccount, accesso SSH sulla porta 23 e permessi di scrittura.',
                'Check the subaccount password, SSH access on port 23 and write permissions.',
            );
        else {
            open.value = false;
            if (props.installer)
                notice.value = tr(
                    'Chiave verificata. Riprendi l’installazione per provare SFTP.',
                    'Key verified. Resume installation to test SFTP.',
                );
            else if (response.status) emit('verified', response.status);
        }
    } catch (e) {
        error.value =
            e instanceof Error && e.cause === 409
                ? tr('Profilo cambiato. Ricarica la pagina.', 'The profile changed. Reload this page.')
                : e instanceof Error
                  ? e.message
                  : tr('Unconfirmed operation.');
    } finally {
        clear();
        busy.value = false;
    }
}
</script>
<template>
    <div class="grid gap-3">
        <Button v-if="!open" class="justify-self-start" :disabled="busy" @click="begin">{{
            tr('Autorizza SSH su Hetzner', 'Authorize SSH on Hetzner')
        }}</Button>
        <form
            v-else
            class="grid gap-3 rounded-lg border border-zinc-200 p-3"
            autocomplete="off"
            @submit.prevent="authorize"
        >
            <strong>{{ user }} · SSH</strong>
            <p>
                {{
                    tr(
                        'Il centrale usa la password solo per aggiungere la chiave pubblica. Le chiavi esistenti restano valide.',
                        'The central server uses this password once to add the public key. Existing keys are preserved.',
                    )
                }}
            </p>
            <label class="grid gap-1"
                >{{ tr('Password del subaccount Hetzner', 'Hetzner subaccount password')
                }}<input
                    class="form-field"
                    type="password"
                    v-model="secret"
                    required
                    maxlength="1024"
                    autocomplete="new-password"
                    :disabled="busy"
            /></label>
            <label class="grid gap-1"
                >{{ tr("Owner's password")
                }}<input
                    class="form-field"
                    type="password"
                    v-model="owner"
                    required
                    maxlength="1024"
                    autocomplete="current-password"
                    :disabled="busy"
            /></label>
            <div class="flex flex-wrap gap-2">
                <Button type="submit" :disabled="busy">{{
                    busy
                        ? tr('Elaborazione in corso…', 'Working…')
                        : tr('Aggiungi e verifica chiave', 'Add and verify key')
                }}</Button>
                <Button
                    variant="secondary"
                    :disabled="busy"
                    @click="
                        clear();
                        open = false;
                        error = '';
                    "
                    >{{ tr('Close') }}</Button
                >
            </div>
        </form>
        <Alert v-if="error" tone="error">{{ error }}</Alert>
        <Alert v-if="notice" tone="success">{{ notice }}</Alert>
    </div>
</template>
