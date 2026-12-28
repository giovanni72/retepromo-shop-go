<script setup lang="ts">
import { ref, onUnmounted, watch } from 'vue';
import { jsonRequest } from '../../types/requests';
import StorageFields, { type Account } from './StorageFields.vue';
import StorageKit from './StorageKit.vue';
import StorageAuthorization from './StorageAuthorization.vue';
import Button from '../Button.vue';
import Alert from '../Alert.vue';
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messages from '../../../translations/ui/adminPanel.json';
const tr = useInterfaceLanguage(messages);
const props = defineProps<{ invalid?: boolean; recipient?: string }>();
type Job = {
    Storage?: Account;
    StorageKey?: string;
    History: string[] | null;
    Retiring: boolean;
    Tunnel: string;
    ID: string;
    IP: string;
    Port: number;
    User: string;
    Fingerprint: string;
    Step: string;
    Done: number;
    Total: number;
    State: string;
};
type Health = {
    Checked: string;
    Reachable: boolean;
    RepositoryError: boolean;
    PolicyChecked?: boolean;
    BackupIssues?: string[];
    Domain: string;
    Internal: string | null;
    Expires: string | null;
    Escrow: string | null;
    Registry: string | null;
};
type Result = {
    approval?: string;
    health?: Record<string, Health>;
    jobs?: Record<string, Job>;
    error?: string;
    fingerprint?: string;
    info?: string;
};
const open = ref(false),
    busy = ref(false),
    error = ref(''),
    password = ref(''),
    secret = ref(''),
    confirmed = ref(false);
const boxPassword = ref(''),
    advanced = ref(false),
    approval = ref('');
function clearBox() {
    boxPassword.value = '';
    storage.value.recipient = props.recipient || '';
}
const withStorage = ref(false);
const storage = ref<Account>({ user: '', host: '', recipient: '' });
const target = ref({ ip: '', user: 'root', port: 22 });
const fingerprint = ref(''),
    info = ref('');
const emit = defineEmits<{ changed: [] }>();
const operation = ref(''),
    selected = ref<Job>();
function choose(j: Job, op: string) {
    reset();
    selected.value = j;
    operation.value = op;
}
const pause = ref(''),
    useKey = ref(false);
const retire = ref(''),
    confirmation = ref('');
const jobs = ref<(Job & { health?: Health })[]>([]);
const offline = ref(false);
function stamp(value: string | null) {
    return value ? new Date(value).toLocaleString() : tr('Unavailable');
}
function stale(value: string, minutes: number) {
    return Date.now() - Date.parse(value) > minutes * 60000;
}

let timer: number | undefined;
async function refresh() {
    try {
        const r = await jsonRequest<Result>('/admin/shops/installations');
        offline.value = !!r.error;
        if (r.jobs) {
            const next = Object.values(r.jobs);
            if (
                next.some(
                    (j) => j.State === 'done' && jobs.value.some((old) => old.ID === j.ID && old.State !== 'done'),
                )
            )
                emit('changed');
            jobs.value = next.map((j) => ({ ...j, health: r.health?.[j.ID] }));
        }
    } catch {
        offline.value = true;
    }
}
watch(open, (v) => {
    window.clearInterval(timer);
    if (v) {
        void refresh();
        timer = window.setInterval(refresh, 3500);
    }
});
onUnmounted(() => window.clearInterval(timer));
const resuming = ref<Job>();
function resume(j: Job) {
    reset();
    target.value = { ip: j.IP, user: j.User, port: j.Port };
    fingerprint.value = j.Fingerprint;
    info.value = j.ID;
    if (j.Retiring || j.State === 'done') retire.value = j.ID;
    else if (j.Done < 7) resuming.value = j;
}
function reset() {
    resuming.value = undefined;
    withStorage.value = advanced.value = false;
    boxPassword.value = approval.value = '';
    storage.value = { user: '', host: '', recipient: props.recipient ?? '' };
    operation.value = '';
    selected.value = undefined;
    pause.value = '';
    useKey.value = false;
    retire.value = '';
    confirmation.value = '';
    fingerprint.value = '';
    confirmed.value = false;
    info.value = '';
    password.value = '';
    secret.value = '';
    error.value = '';
}
async function submit() {
    if (busy.value) return;
    const action =
        operation.value ||
        (pause.value
            ? 'pause'
            : retire.value
              ? 'retire'
              : info.value
                ? 'install'
                : fingerprint.value
                  ? 'inspect'
                  : 'identify');
    const auto = action === 'install' && withStorage.value && !advanced.value;
    if (auto && (!boxPassword.value || !storage.value.recipient || props.invalid || !window.isSecureContext)) return;
    busy.value = true;
    error.value = '';
    try {
        const pending = jsonRequest<Result>('/admin/shops/installations', 'post', {
            approval: approval.value,
            current_password: auto ? boxPassword.value : undefined,
            password: password.value,
            request: {
                action,
                confirm: pause.value || confirmation.value || resuming.value?.ID,
                ...target.value,
                fingerprint: selected.value?.Fingerprint ?? fingerprint.value,
                secret: secret.value,
                storage: action === 'install' && withStorage.value ? storage.value : undefined,
            },
        });
        approval.value = password.value = boxPassword.value = '';
        const result = await pending;
        approval.value = result.approval ?? '';
        if (result.error) {
            const failures: Record<string, string> = {
                duplicate: tr(
                    'Questo subaccount è già assegnato a un’altra VPS.',
                    'This subaccount is already assigned to another VPS.',
                ),
                recipient: tr(
                    'Controlla il kit di recupero e usa HTTPS o localhost.',
                    'Check the recovery kit and use HTTPS or localhost.',
                ),
                storage: tr(
                    'Controlla il profilo SFTP e la configurazione VPS_VAULTS.',
                    'Check the SFTP profile and VPS_VAULTS configuration.',
                ),
                attached: tr('Disconnect the empty node before retiring it'),
                unavailable: tr('Installer unavailable'),
                target: tr('Target not allowed'),
                auth: tr('Check SSH access and fingerprint'),
                check: tr('Check sudo, free ports and Ubuntu 24.04'),
            };
            error.value = failures[result.error] ?? tr('Unconfirmed operation.');
        } else if (result.fingerprint) fingerprint.value = result.fingerprint;
        else if (operation.value || action === 'install' || action === 'pause' || action === 'retire') {
            reset();
            emit('changed');
            await refresh();
        } else info.value = result.info ?? '';
    } catch (e) {
        error.value = e instanceof Error ? e.message : tr('Unconfirmed operation.');
    } finally {
        busy.value = false;
        password.value = '';
        if (action !== 'inspect' || error.value) secret.value = '';
    }
}
</script>
<template>
    <div class="mb-3">
        <Button
            size="sm"
            variant="secondary"
            :disabled="busy"
            @click="
                reset();
                open = !open;
            "
            >{{ open ? tr('Close') : tr('Set up a new VPS') }}</Button
        >
        <div v-if="open" class="grid gap-2">
            <Alert v-if="offline" tone="error">{{ tr('Installer unavailable') }}</Alert>
            <div v-for="j in jobs" :key="j.ID" class="rounded border border-zinc-200 p-3">
                <strong>{{ j.ID }} · {{ j.IP }}</strong> · {{ j.Step }} · {{ j.Done }}/{{ j.Total }}
                <div v-if="j.health" class="my-3 text-sm">
                    <p class="mb-1 text-xs text-zinc-500">{{ tr('Last check') }} · {{ stamp(j.health.Checked) }}</p>
                    <p v-if="offline || stale(j.health.Checked, 2)" class="text-amber-700">
                        {{ tr('Outdated check') }}
                    </p>
                    <dl v-else class="grid gap-3 sm:grid-cols-3">
                        <div>
                            <dt>{{ j.Tunnel ? 'WireGuard · ' + j.Tunnel : j.IP }}</dt>
                            <dd :class="j.health.Reachable ? 'text-emerald-700' : 'text-red-700'">
                                {{ j.health.Reachable ? tr('Reachable') : tr('Unavailable') }}
                            </dd>
                        </div>
                        <div>
                            <dt>{{ tr('Internal TLS expiry') }}</dt>
                            <dd
                                :class="
                                    !j.health.Internal || Date.parse(j.health.Internal) - Date.now() < 15 * 86400000
                                        ? 'text-red-700'
                                        : 'text-emerald-700'
                                "
                            >
                                {{ stamp(j.health.Internal) }}
                            </dd>
                        </div>
                        <div v-if="j.health.Domain">
                            <dt>{{ tr('TLS expiry') }} · {{ j.health.Domain }}</dt>
                            <dd
                                :class="
                                    !j.health.Expires || Date.parse(j.health.Expires) - Date.now() < 86400000
                                        ? 'text-red-700'
                                        : 'text-emerald-700'
                                "
                            >
                                {{ stamp(j.health.Expires) }}
                            </dd>
                        </div>
                        <div>
                            <dt>{{ tr('Verified registry backup') }}</dt>
                            <dd
                                :class="
                                    j.health.RepositoryError ||
                                    (!j.health.PolicyChecked && (!j.health.Registry || stale(j.health.Registry, 120)))
                                        ? 'text-red-700'
                                        : 'text-emerald-700'
                                "
                            >
                                {{ stamp(j.health.Registry) }}
                                <span v-if="j.health.BackupIssues?.some((issue) => issue.startsWith('late-'))"
                                    >· {{ tr('Overdue backups') }}</span
                                >
                                <span v-if="j.health.BackupIssues?.includes('integrity')"
                                    >· {{ tr('Storage Box integrity error') }}</span
                                >
                                <span
                                    v-if="
                                        j.health.RepositoryError &&
                                        (!j.health.BackupIssues?.length ||
                                            j.health.BackupIssues.some(
                                                (issue) => issue !== 'integrity' && !issue.startsWith('late-'),
                                            ))
                                    "
                                    >· {{ tr('Backup failed') }}</span
                                >
                            </dd>
                        </div>
                        <div>
                            <dt>{{ tr('Encrypted key copy verified') }}</dt>
                            <dd :class="j.health.Escrow ? 'text-emerald-700' : 'text-red-700'">
                                {{ stamp(j.health.Escrow) }}
                            </dd>
                        </div>
                    </dl>
                </div>
                <div v-if="j.Storage" class="my-3 grid gap-2 rounded-lg bg-zinc-50 p-3 text-sm">
                    <strong>Storage Box · {{ j.Storage.host }} · {{ j.Storage.user }}</strong>
                    <template v-if="j.StorageKey && j.State === 'paused' && j.Done === 4 && !j.Retiring">
                        <p>
                            {{
                                tr(
                                    'Autorizza la chiave qui o manualmente su Hetzner. Riprendi l’installazione per verificare SFTP e il primo backup.',
                                    'Authorize the key here or manually on Hetzner. Resume installation to verify SFTP and the first backup.',
                                )
                            }}
                        </p>
                        <code class="select-all break-all">{{ j.StorageKey }}</code>
                        <StorageAuthorization
                            :key="j.StorageKey"
                            installer
                            :node="j.ID"
                            :user="j.Storage.user"
                            :public-key="j.StorageKey"
                            v-model:busy="busy"
                        />
                    </template>
                </div>
                <details v-if="j.History?.length">
                    <summary>{{ tr('Installation log') }}</summary>
                    <p v-for="(line, index) in j.History" :key="index">{{ line }}</p>
                </details>
                <Button
                    v-if="j.State === 'running' && !j.Retiring"
                    :disabled="busy"
                    size="sm"
                    @click="
                        reset();
                        pause = j.ID;
                    "
                    >{{ tr('Pause after this step') }}</Button
                >
                <progress :max="j.Total" :value="j.Done" class="block w-full"></progress>
                <Button
                    v-if="j.State === 'done' || (j.Retiring && j.State === 'paused')"
                    :disabled="busy"
                    size="sm"
                    variant="secondary"
                    @click="resume(j)"
                    >{{ tr('Retire VPS services') }}</Button
                >
                <span v-else-if="j.State === 'retired'">{{ tr('Services removed') }}</span>
                <Button v-else-if="j.State === 'paused'" :disabled="busy" size="sm" @click="resume(j)">{{
                    tr('Resume installation')
                }}</Button>
                <span v-else-if="['lost', 'cancelled'].includes(j.State)">{{ tr('Local access revoked') }}</span>
                <span v-else>{{ j.State === 'done' ? tr('Completed') : tr('Installation in progress') }}</span>
                <Button v-if="j.State === 'done'" size="sm" variant="secondary" @click="choose(j, 'reconnect')">{{
                    tr('Reconnect node')
                }}</Button>
                <Button
                    v-if="j.State === 'done' || (j.State === 'paused' && !j.Retiring)"
                    size="sm"
                    variant="secondary"
                    @click="choose(j, j.State === 'done' ? 'lost' : 'cancel')"
                    >{{ j.State === 'done' ? tr('Mark node lost') : tr('Cancel installation') }}</Button
                >
            </div>
        </div>
        <form v-if="open" class="mt-3 grid gap-3 rounded-lg border border-zinc-200 p-4" @submit.prevent="submit">
            <label v-if="selected"
                >{{
                    operation === 'reconnect'
                        ? tr('Reconnect node')
                        : operation === 'lost'
                          ? tr(
                                'Stop routing all shops on this node and revoke access. Reservations are retained. Remote services may still be running.',
                            )
                          : tr('Revoke local access only. Remote services may still be running.')
                }}
                {{ selected.ID }}<input v-model="confirmation" class="form-field" :pattern="selected.ID" required
            /></label>
            <p v-else-if="pause">{{ pause }}</p>
            <fieldset v-else :disabled="busy || !!fingerprint" class="grid gap-3 sm:grid-cols-3">
                <label v-if="!resuming"
                    >{{ tr('IP address') }}<input class="form-field" v-model.trim="target.ip" required
                /></label>
                <label
                    >{{ tr('SSH port')
                    }}<input class="form-field" v-model.number="target.port" type="number" min="1" max="65535" required
                /></label>
                <label
                    >{{ tr('SSH user')
                    }}<input class="form-field" v-model.trim="target.user" autocomplete="off" required
                /></label>
            </fieldset>
            <label v-if="resuming"
                >{{ tr('IP address')
                }}<input
                    class="form-field"
                    v-model.trim="target.ip"
                    :disabled="busy"
                    @input="confirmed = false"
                    required
            /></label>
            <template v-if="fingerprint">
                <code class="break-all">{{ fingerprint }}</code>
                <label
                    ><input type="checkbox" v-model="confirmed" required />
                    {{ tr('I verified the fingerprint in the provider console') }}</label
                >
                <label
                    ><input type="checkbox" v-model="useKey" @change="secret = ''" />
                    {{ tr('Use a private key') }}</label
                >
                <label
                    >{{ tr('SSH password or private key')
                    }}<input
                        v-if="!useKey"
                        class="form-field"
                        type="password"
                        v-model="secret"
                        autocomplete="off"
                        required
                    /><textarea
                        v-else
                        v-model="secret"
                        class="form-field"
                        autocomplete="off"
                        required
                        spellcheck="false"
                        style="-webkit-text-security: disc"
                    ></textarea>
                </label>
            </template>
            <label v-if="retire"
                >{{ tr('Confirm the node ID to remove services and revoke access. Data is retained.')
                }}<input class="form-field" v-model="confirmation" required :pattern="retire"
            /></label>
            <div v-if="info && !resuming && !retire" class="grid gap-3 rounded-lg border border-zinc-200 p-3">
                <label
                    ><input v-model="withStorage" @change="clearBox" type="checkbox" :disabled="busy" />
                    {{ tr('Configura lo Storage Box per questa VPS', 'Set up Storage Box for this VPS') }}</label
                >
                <fieldset v-if="withStorage" :disabled="busy" class="grid min-w-0 gap-3">
                    <label
                        ><input type="checkbox" v-model="advanced" @change="clearBox" />
                        {{ tr('Impostazioni avanzate', 'Advanced settings') }}</label
                    >
                    <StorageFields v-if="advanced" v-model="storage" />
                    <StorageKit
                        v-else
                        v-model="storage"
                        v-model:password="boxPassword"
                        :recipient="recipient"
                        :invalid="invalid"
                    />
                </fieldset>
                <p v-else class="text-sm">
                    {{
                        tr(
                            'Puoi collegare il subaccount anche dopo, da Backup → Storage Box.',
                            'You can link the subaccount later under Backup → Storage Box.',
                        )
                    }}
                </p>
            </div>
            <p v-if="info" role="status">{{ info }}</p>
            <label v-if="!approval"
                >{{ tr("Owner's password")
                }}<input class="form-field" type="password" v-model="password" autocomplete="off" required
            /></label>
            <Alert v-if="error" tone="error">{{ error }}</Alert>
            <button
                type="submit"
                class="justify-self-start rounded bg-mare-800 px-3 py-2 text-white"
                :disabled="busy || (withStorage && !advanced && (!storage.recipient || !boxPassword || invalid))"
            >
                {{
                    operation
                        ? operation === 'reconnect'
                            ? tr('Reconnect node')
                            : operation === 'cancel'
                              ? tr('Cancel installation')
                              : tr('Mark node lost')
                        : pause
                          ? tr('Pause after this step')
                          : retire
                            ? tr('Retire VPS services')
                            : info
                              ? tr('Start installation')
                              : fingerprint
                                ? tr('Check VPS')
                                : tr('Read SSH fingerprint')
                }}
            </button>
        </form>
    </div>
</template>
