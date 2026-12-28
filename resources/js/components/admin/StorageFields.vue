<script setup lang="ts">
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messages from '../../../translations/ui/adminPanel.json';
export type Account = { user: string; host: string; recipient: string };
export type Profile = Account & {
    id: string;
    publicKey: string;
    folder: string;
    tested?: string;
    activated?: string;
    snapshot?: string;
    receipt?: string;
};
export type AccountStatus = { disconnected?: Profile; active?: Profile; pending?: Profile; error?: string };
const tr = useInterfaceLanguage(messages);
const account = defineModel<Account>({ required: true });
defineProps<{ lockedRecipient?: boolean }>();
function setUser(event: Event) {
    const user = (event.target as HTMLInputElement).value.trim();
    account.value = { ...account.value, user, host: user ? user + '.your-storagebox.de' : '' };
}
</script>
<template>
    <div class="grid gap-3 text-sm sm:grid-cols-2">
        <label class="grid gap-1"
            >{{ tr('Subaccount SFTP Hetzner', 'Hetzner SFTP subaccount') }}
            <input
                class="form-field"
                :value="account.user"
                @input="setUser"
                autocomplete="off"
                placeholder="u123456-sub1"
                required
                pattern="u[0-9]{1,12}-sub[0-9]{1,8}"
        /></label>
        <label class="grid gap-1"
            >{{ tr('Hostname SFTP · porta 23', 'SFTP hostname · port 23') }}
            <input
                class="form-field bg-zinc-50"
                :value="account.host"
                readonly
                placeholder="u123456-sub1.your-storagebox.de"
        /></label>
        <label class="grid gap-1 sm:col-span-2"
            >{{ tr('Chiave pubblica age per il recupero', 'Public age recovery key') }}
            <input
                class="form-field font-mono"
                v-model.trim="account.recipient"
                :readonly="lockedRecipient"
                required
                autocomplete="off"
                placeholder="age1…"
                pattern="age1[023456789acdefghjklmnpqrstuvwxyz]{58}"
        /></label>
        <p class="sm:col-span-2 text-xs text-zinc-600">
            {{
                tr(
                    'Genera la coppia con age-keygen su un dispositivo separato. Conserva la chiave privata offline e inserisci qui solo quella pubblica.',
                    'Run age-keygen on a separate device. Keep the private key offline and enter only the public key here.',
                )
            }}
        </p>
    </div>
</template>
