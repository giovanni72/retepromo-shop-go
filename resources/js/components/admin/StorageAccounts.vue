<script setup lang="ts">
import { computed, ref, useTemplateRef } from 'vue';
import { router } from '@inertiajs/vue3';
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messages from '../../../translations/ui/adminPanel.json';
import { jsonRequest } from '../../types/requests';
import type { NodeInfo } from './NetworkNodes.vue';
import StorageFields, { type Account, type AccountStatus } from './StorageFields.vue';
import Alert from '../Alert.vue';
import Card from '../Card.vue';
import StorageKit from './StorageKit.vue';
import StorageAuthorization from './StorageAuthorization.vue';
import Button from '../Button.vue';
const tr = useInterfaceLanguage(messages);
const props = defineProps<{ recipient?: string; invalid?: boolean; nodes: NodeInfo[] }>();
const advanced = ref(false),
    boxPassword = ref('');
const authorizing = ref(false);
function verified(status: AccountStatus) {
    current.value = status;
    error.value = password.value = '';
    message.value = tr(
        'Scrittura, lettura e rimozione del file di prova riuscite.',
        'Probe file written, read and removed.',
    );
    router.reload({ only: ['nodes', 'storageRecipient', 'storageRecipientInvalid'] });
}
const selected = ref(''),
    password = ref(''),
    busy = ref(false),
    message = ref(''),
    error = ref('');
const account = ref<Account>({ user: '', host: '', recipient: '' });
const current = ref<AccountStatus>({});
const profiles = useTemplateRef<HTMLFormElement[]>('profiles');
const failures: Record<string, string> = {
    duplicate: tr(
        'Questo subaccount è già assegnato a un’altra VPS.',
        'This subaccount is already assigned to another VPS.',
    ),
    recipient: tr(
        'Controlla il kit di recupero e usa HTTPS o localhost.',
        'Check the recovery kit and use HTTPS or localhost.',
    ),
    authorization: tr(
        'Controlla password del subaccount, accesso SSH sulla porta 23 e permessi di scrittura.',
        'Check the subaccount password, SSH access on port 23 and write permissions.',
    ),
    scratch: tr(
        'Verifica il mount privato /run/rpbackup sulla VPS.',
        'Check the private /run/rpbackup mount on this VPS.',
    ),
    tools: tr('Verifica Restic, age e OpenSSH sulla VPS.', 'Check Restic, age and OpenSSH on this VPS.'),
    profile: tr('Controlla i file del profilo sulla VPS.', 'Check the profile files on the VPS.'),
    sftp: tr(
        'Test SFTP fallito. Controlla chiave autorizzata, porta 23 e permessi di scrittura.',
        'SFTP test failed. Check the authorised key, port 23 and write access.',
    ),
    invalid: tr('Controlla il subaccount e la chiave pubblica age.', 'Check the subaccount and the public age key.'),
    expired: tr('Ripeti il test SFTP prima di attivare.', 'Repeat the SFTP test before activation.'),
    stale: tr('Profilo cambiato. Ricarica la pagina.', 'The profile changed. Reload this page.'),
    repository: tr(
        'Archivio inaccessibile o diverso. Verifica la cartella del subaccount.',
        'Repository unreachable or different. Check the subaccount directory.',
    ),
    receipt: tr('Copia cifrata di recupero non verificata.', 'Encrypted recovery copy not verified.'),
    verify: tr('Verifica del primo backup fallita.', 'First backup verification failed.'),
    busy: tr('Operazione in corso. Riprova tra poco.', 'Operation in progress. Try again shortly.'),
};
const disconnecting = ref(false);
const recovery = computed(
    () => current.value.active?.recipient || current.value.disconnected?.recipient || props.recipient,
);
function changeAccount() {
    toggle();
    if (!advanced.value) {
        account.value.user = '';
        account.value.host = '';
    } else if (current.value.active) {
        const { user, host, recipient } = current.value.active;
        account.value = { user, host, recipient };
    }
}
function edit(n: NodeInfo) {
    disconnecting.value = false;
    authorizing.value = false;
    selected.value = selected.value === n.id ? '' : n.id;
    current.value = n.resources.account ?? {};
    advanced.value =
        !!current.value.active || (!!current.value.pending && current.value.pending.recipient !== recovery.value);
    boxPassword.value = '';
    const a = current.value.active ?? current.value.pending;
    account.value = {
        user: a?.user ?? '',
        host: a?.host ?? '',
        recipient:
            a?.recipient ??
            (recovery.value ||
                props.nodes.find((node) => node.id === 'local')?.resources.account?.active?.recipient ||
                ''),
    };
    password.value = message.value = error.value = '';
}
function toggle() {
    advanced.value = !advanced.value;
    account.value.recipient = recovery.value || '';
    if (current.value.pending) account.value.user = current.value.pending.user;
    password.value = boxPassword.value = error.value = message.value = '';
}
async function connect() {
    const a = account.value;
    if (busy.value || !a.recipient || !boxPassword.value || !password.value || props.invalid || !window.isSecureContext)
        return;
    busy.value = true;
    error.value = message.value = '';
    try {
        const pending = jsonRequest<AccountStatus>('/admin/shops/storage-connections', 'post', {
            node: selected.value,
            replace: current.value.active?.id,
            user: a.user,
            recipient: a.recipient,
            password: boxPassword.value,
            current_password: password.value,
        });
        password.value = boxPassword.value = '';
        const s = await pending;
        if (s.error || !s.active) {
            error.value = failures[s.error ?? ''] ?? tr('Unconfirmed operation.');
            return;
        }
        current.value = s;
        advanced.value = true;
        message.value = tr(
            'Backup attivi. Prima copia verificata e strategia globale applicata.',
            'Backups active. First copy verified and global policy applied.',
        );
    } catch (e) {
        error.value = e instanceof Error ? e.message : tr('Unconfirmed operation.');
    } finally {
        busy.value = false;
        router.reload({ only: ['nodes', 'storageRecipient', 'storageRecipientInvalid'] });
    }
}
async function copy(key: string) {
    try {
        await navigator.clipboard.writeText(key);
        message.value = tr('Chiave copiata', 'Key copied');
    } catch {
        error.value = tr('Seleziona e copia la chiave pubblica.', 'Select and copy the public key.');
    }
}
async function submit(operation: string) {
    if (busy.value || !password.value) return;
    if (operation === 'prepare' && !profiles.value?.[0]?.reportValidity()) return;
    const p = current.value.pending ?? current.value.active;
    busy.value = true;
    error.value = message.value = '';
    try {
        const action = operation === 'prepare' ? { operation, account: account.value } : { operation, id: p?.id };
        const s = await jsonRequest<AccountStatus>('/admin/shops/storage-accounts', 'post', {
            node: selected.value,
            action,
            password: password.value,
        });
        if (s.error) {
            error.value = failures[s.error] ?? tr('Unconfirmed operation.');
            return;
        }
        current.value = s;
        if (s.active) {
            account.value = { user: s.active.user, host: s.active.host, recipient: s.active.recipient };
        }
        if (operation === 'disconnect') {
            disconnecting.value = false;
            advanced.value = false;
            account.value = { user: '', host: '', recipient: s.disconnected?.recipient || '' };
        }
        const notices: Record<string, string> = {
            disconnect: tr('Backup sospesi', 'Backups suspended'),
            prepare: tr(
                'Profilo salvato sulla VPS. Autorizza la chiave pubblica.',
                'Profile saved on the VPS. Authorise the public key.',
            ),
            test: tr(
                'Scrittura, lettura e rimozione del file di prova riuscite.',
                'Probe file written, read and removed.',
            ),
            activate: tr(
                'Backup attivi. Prima copia verificata e strategia globale applicata.',
                'Backups active. First copy verified and global policy applied.',
            ),
            discard: tr('Configurazione in attesa annullata.', 'Pending configuration cancelled.'),
        };
        if (operation === 'discard') {
            advanced.value = !!s.active;
            account.value.recipient = recovery.value || '';
        }
        message.value = notices[operation];
        router.reload({ only: ['nodes', 'storageRecipient', 'storageRecipientInvalid'] });
    } catch (e) {
        error.value = e instanceof Error ? e.message : tr('Unconfirmed operation.');
    } finally {
        busy.value = false;
        password.value = '';
    }
}
</script>
<template>
    <Card title="Hetzner Storage Box" icon="layers">
        <p class="mb-4 text-sm text-zinc-600">
            {{
                tr(
                    'Usa un subaccount e una cartella dedicata per ogni VPS. La chiave privata SSH resta sul nodo.',
                    'Use a separate subaccount and directory per VPS. The private SSH key stays on the node.',
                )
            }}
        </p>
        <div class="divide-y divide-zinc-200">
            <section v-for="n in nodes" :key="n.id" class="py-4 text-sm">
                <div class="flex flex-wrap items-center justify-between gap-3">
                    <div class="min-w-0">
                        <h3 class="font-semibold">
                            {{ n.name }}
                            <span class="text-zinc-500 font-normal"
                                >· {{ n.id === 'local' ? tr('Centrale', 'Central') : n.id }}</span
                            >
                        </h3>
                        <p class="break-all text-zinc-600">
                            {{ n.resources.account?.active?.host ?? n.resources.account?.pending?.host ?? 'SFTP · 23' }}
                        </p>
                    </div>
                    <div class="flex flex-wrap items-center gap-3">
                        <span
                            class="rounded-full bg-zinc-100 px-3 py-1 text-xs font-medium"
                            :class="{
                                'text-emerald-800': n.resources.account?.active && n.online,
                                'text-amber-900': !n.online || n.resources.account?.pending,
                            }"
                        >
                            {{
                                !n.online
                                    ? tr('Unavailable')
                                    : n.resources.account?.error
                                      ? tr('Verifica VPS', 'Check VPS')
                                      : n.resources.account?.pending
                                        ? tr('In configurazione', 'Setup pending')
                                        : n.resources.account?.disconnected
                                          ? tr('Backup sospesi', 'Backups suspended')
                                          : n.resources.box?.state === 'error'
                                            ? tr('Unreachable')
                                            : n.resources.account?.active
                                              ? tr('Attivo', 'Active')
                                              : n.resources.box?.state === 'online'
                                                ? tr('Profilo esterno', 'External profile')
                                                : tr('Non configurato', 'Not configured')
                            }}
                        </span>
                        <Button
                            variant="secondary"
                            size="sm"
                            :disabled="busy || !n.online"
                            :aria-expanded="selected === n.id"
                            @click="edit(n)"
                            >{{ selected === n.id ? tr('Close') : tr('Configura', 'Configure') }}</Button
                        >
                    </div>
                </div>
                <div v-if="selected === n.id" class="mt-4 rounded-lg border border-zinc-200 p-4">
                    <p v-if="!n.resources.account">
                        {{
                            tr(
                                'Il nodo richiede la predisposizione del servizio Storage Box. Verifica versione, mount e profili gestiti da file.',
                                'This node needs Storage Box service setup. Check its version, mount and file-based profiles.',
                            )
                        }}
                    </p>
                    <Alert v-else-if="current.error" tone="error">
                        {{ failures[current.error] ?? tr('Unconfirmed operation.') }}
                    </Alert>
                    <template v-else>
                        <fieldset :disabled="busy" class="grid min-w-0 gap-4">
                            <div v-if="current.active && !current.pending" class="flex flex-wrap gap-2">
                                <Button
                                    v-if="!disconnecting"
                                    type="button"
                                    variant="secondary"
                                    @click="changeAccount"
                                    >{{
                                        advanced ? tr('Cambia subaccount', 'Change subaccount') : tr('Cancel')
                                    }}</Button
                                >
                                <Button
                                    v-if="advanced"
                                    type="button"
                                    variant="secondary"
                                    @click="
                                        disconnecting = !disconnecting;
                                        password = message = error = '';
                                    "
                                    >{{
                                        disconnecting
                                            ? tr('Cancel')
                                            : tr('Scollega subaccount', 'Disconnect subaccount')
                                    }}</Button
                                >
                            </div>
                            <p v-if="current.disconnected || (current.active && !advanced)" class="break-all">
                                {{
                                    current.disconnected
                                        ? tr('Backup sospesi', 'Backups suspended')
                                        : current.active?.user
                                }}
                                · {{ (current.active ?? current.disconnected)?.folder }}/data ·
                                {{
                                    tr(
                                        'Il nuovo subaccount deve accedere allo stesso archivio Restic. Una cartella vuota verrà rifiutata.',
                                        'The new subaccount must have access to the same Restic repository. An empty folder will be rejected.',
                                    )
                                }}
                            </p>
                            <label
                                v-if="!current.active && (!current.pending || current.pending.recipient === recovery)"
                                class="justify-self-start"
                                ><input type="checkbox" :checked="advanced" @change="toggle" />
                                {{ tr('Impostazioni avanzate', 'Advanced settings') }}</label
                            >
                            <form v-if="disconnecting" class="grid gap-3" @submit.prevent="submit('disconnect')">
                                <p class="break-all text-red-800">
                                    {{ current.active?.user }} ·
                                    {{
                                        tr(
                                            'I backup di questa VPS si fermeranno. Gli archivi resteranno su Hetzner. Revoca separatamente la vecchia chiave SSH su Hetzner.',
                                            'Backups will stop on this VPS. Remote archives stay on Hetzner. Revoke the old SSH key separately on Hetzner.',
                                        )
                                    }}
                                </p>
                                <code class="break-all">{{ current.active?.publicKey }}</code>
                                <label
                                    >{{ tr("Owner's password")
                                    }}<input
                                        class="form-field"
                                        v-model="password"
                                        type="password"
                                        required
                                        autocomplete="off"
                                /></label>
                                <Button type="submit" class="justify-self-start" :disabled="!password">{{
                                    tr('Conferma scollegamento', 'Confirm disconnection')
                                }}</Button>
                            </form>
                            <form
                                v-else-if="!advanced"
                                class="grid min-w-0 gap-4"
                                autocomplete="off"
                                @submit.prevent="connect"
                            >
                                <StorageKit
                                    v-model="account"
                                    v-model:password="boxPassword"
                                    :recipient="recovery"
                                    :invalid="invalid"
                                />
                                <label
                                    >{{ tr("Owner's password")
                                    }}<input
                                        class="form-field"
                                        v-model="password"
                                        type="password"
                                        required
                                        autocomplete="off"
                                /></label>
                                <Button
                                    type="submit"
                                    class="justify-self-start"
                                    :disabled="
                                        !account.recipient ||
                                        !boxPassword ||
                                        !password ||
                                        invalid ||
                                        account.user === current.active?.user
                                    "
                                    >{{
                                        current.active
                                            ? tr('Cambia subaccount', 'Change subaccount')
                                            : tr('Collega Storage Box', 'Connect Storage Box')
                                    }}</Button
                                >
                            </form>
                            <template v-else>
                                <div
                                    v-if="current.active"
                                    class="grid gap-1 break-all rounded-lg bg-emerald-50 p-3 text-emerald-950"
                                >
                                    <strong
                                        >{{ tr('Profilo attivo', 'Active profile') }} ·
                                        {{ current.active.user }}</strong
                                    >
                                    <code>{{ current.active.folder }}/data</code>
                                    <p>
                                        {{ tr('Prima copia verificata', 'First verified backup') }} ·
                                        {{ current.active.snapshot?.slice(0, 12) }}
                                    </p>
                                    <details>
                                        <summary>
                                            {{ tr('Chiave pubblica e recupero', 'Public key and recovery') }}
                                        </summary>
                                        <p class="select-all font-mono text-xs">{{ current.active.publicKey }}</p>
                                        <p>{{ current.active.receipt }}</p>
                                    </details>
                                </div>
                                <div v-if="current.pending" class="grid gap-3">
                                    <strong>{{ current.pending.host }} · {{ current.pending.user }}</strong>
                                    <p>
                                        {{
                                            tr(
                                                'Usa il pulsante qui sotto o aggiungi la chiave manualmente su Hetzner. Dopo il test SFTP attiva entro 30 minuti.',
                                                'Use the button below or add this key manually on Hetzner. After the SFTP test, activate within 30 minutes.',
                                            )
                                        }}
                                    </p>
                                    <code class="select-all break-all rounded bg-zinc-100 p-3">{{
                                        current.pending.publicKey
                                    }}</code>
                                    <Button
                                        class="justify-self-start"
                                        variant="secondary"
                                        size="sm"
                                        @click="copy(current.pending.publicKey)"
                                        >{{ tr('Copia chiave pubblica', 'Copy public key') }}</Button
                                    >
                                    <StorageAuthorization
                                        :key="current.pending.id"
                                        :node="n.id"
                                        :user="current.pending.user"
                                        :public-key="current.pending.publicKey"
                                        v-model:busy="busy"
                                        v-model:open="authorizing"
                                        @verified="verified"
                                        @update:open="password = message = error = ''"
                                    />
                                    <p v-if="current.pending.tested">
                                        {{ tr('Ultimo test riuscito', 'Last successful test') }} ·
                                        {{ new Date(current.pending.tested).toLocaleString() }}
                                    </p>
                                </div>
                                <template v-else>
                                    <p v-if="current.active">
                                        {{
                                            tr(
                                                'Per sostituire la chiave, mantieni accessibile lo stesso archivio. Revoca la vecchia chiave su Hetzner solo a verifica completata.',
                                                'To replace the key, keep the same repository accessible. Revoke the old key on Hetzner only after successful verification.',
                                            )
                                        }}
                                    </p>
                                    <!-- Keep the recovery key out of the login form used by password managers. -->
                                    <form ref="profiles" autocomplete="off" @submit.prevent="submit('prepare')">
                                        <StorageFields
                                            v-model="account"
                                            :locked-recipient="!!current.active || !!current.disconnected"
                                        />
                                    </form>
                                </template>
                                <form
                                    v-if="!authorizing"
                                    class="flex flex-wrap items-end gap-3"
                                    @submit.prevent="submit(current.pending ? 'test' : 'prepare')"
                                >
                                    <label class="grid gap-1"
                                        >{{ tr("Owner's password")
                                        }}<input
                                            v-model="password"
                                            class="form-field"
                                            type="password"
                                            required
                                            autocomplete="current-password"
                                    /></label>
                                    <Button v-if="!current.pending" type="submit">{{
                                        current.active
                                            ? tr('Prepara nuova chiave', 'Prepare new key')
                                            : tr('Salva e genera chiave', 'Save and generate key')
                                    }}</Button>
                                    <Button
                                        v-if="current.pending || current.active"
                                        :disabled="!password"
                                        variant="secondary"
                                        @click="submit('test')"
                                        >{{ tr('Test SFTP', 'Test SFTP') }}</Button
                                    >
                                    <Button
                                        v-if="current.pending"
                                        :disabled="!current.pending.tested || !password"
                                        @click="submit('activate')"
                                        >{{ tr('Attiva backup', 'Activate backups') }}</Button
                                    >
                                    <Button
                                        v-if="current.pending"
                                        :disabled="!password"
                                        variant="secondary"
                                        @click="submit('discard')"
                                        >{{ tr('Annulla configurazione', 'Cancel setup') }}</Button
                                    >
                                </form> </template
                            ><Alert v-if="busy || message" :tone="busy ? 'info' : 'success'">
                                {{ busy ? tr('Elaborazione in corso…', 'Working…') : message }}
                            </Alert>
                            <Alert v-if="error" tone="error">{{ error }}</Alert>
                        </fieldset>
                    </template>
                </div>
            </section>
        </div>
        <details class="mt-3 border-t border-zinc-200 pt-3 text-sm">
            <summary class="cursor-pointer font-medium">
                {{ tr('Ripristino a un istante preciso', 'Point-in-time recovery') }} · PostgreSQL / WAL
            </summary>
            <p class="mt-2">
                {{
                    tr(
                        'Pianifica una finestra di manutenzione. Configura pgBackRest in una cartella separata, abilita l’archiviazione WAL e verifica un ripristino isolato prima di abilitare il timer. Controlla lo stato in Monitoraggio.',
                        'Schedule maintenance. Configure pgBackRest in a separate directory, enable WAL archiving and verify an isolated restore before enabling the timer. Check Monitoring for status.',
                    )
                }}
            </p>
        </details>
    </Card>
</template>
