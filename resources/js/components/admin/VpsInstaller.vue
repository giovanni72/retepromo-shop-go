<script setup lang="ts">
import { ref, onUnmounted, watch } from 'vue';
import { jsonRequest } from '../../types/requests';
import Button from '../Button.vue';
import Alert from '../Alert.vue';
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messages from '../../../translations/ui/adminPanel.json';
const tr = useInterfaceLanguage(messages);
type Job = {
    History: string[] | null;
    Retiring: boolean;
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
type Result = { jobs?: Record<string, Job>; error?: string; fingerprint?: string; info?: string };
const open = ref(false),
    busy = ref(false),
    error = ref(''),
    password = ref(''),
    secret = ref(''),
    confirmed = ref(false);
const target = ref({ ip: '', user: 'root', port: 22 });
const fingerprint = ref(''),
    info = ref('');
const emit = defineEmits<{ changed: [] }>();
const pause = ref(''),
    useKey = ref(false);
const retire = ref(''),
    confirmation = ref('');
const jobs = ref<Job[]>([]);
let timer: number | undefined;
async function refresh() {
    try {
        const r = await jsonRequest<Result>('/admin/shops/installations');
        if (r.jobs) {
            const next = Object.values(r.jobs);
            if (
                next.some(
                    (j) => j.State === 'done' && jobs.value.some((old) => old.ID === j.ID && old.State !== 'done'),
                )
            )
                emit('changed');
            jobs.value = next;
        }
    } catch {
        /* The web service can restart during registration. */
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
function resume(j: Job) {
    reset();
    target.value = { ip: j.IP, user: j.User, port: j.Port };
    fingerprint.value = j.Fingerprint;
    info.value = j.ID;
    if (j.Retiring || j.State === 'done') retire.value = j.ID;
}
function reset() {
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
    const action = pause.value
        ? 'pause'
        : retire.value
          ? 'retire'
          : info.value
            ? 'install'
            : fingerprint.value
              ? 'inspect'
              : 'identify';
    busy.value = true;
    error.value = '';
    try {
        const result = await jsonRequest<Result>('/admin/shops/installations', 'post', {
            password: password.value,
            request: {
                action,
                confirm: pause.value || confirmation.value,
                ...target.value,
                fingerprint: fingerprint.value,
                secret: secret.value,
            },
        });
        if (result.error) {
            const failures: Record<string, string> = {
                attached: tr('Disconnect the empty node before retiring it'),
                unavailable: tr('Installer unavailable'),
                target: tr('Target not allowed'),
                auth: tr('Check SSH access and fingerprint'),
                check: tr('Check sudo, free ports and Ubuntu 24.04'),
            };
            error.value = failures[result.error] ?? tr('Unconfirmed operation.');
        } else if (result.fingerprint) fingerprint.value = result.fingerprint;
        else if (action === 'install' || action === 'pause' || action === 'retire') {
            reset();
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
            <div v-for="j in jobs" :key="j.ID" class="rounded border border-zinc-200 p-3">
                <strong>{{ j.ID }} · {{ j.IP }}</strong> · {{ j.Step }} · {{ j.Done }}/{{ j.Total }}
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
                <span v-else>{{ j.State === 'done' ? tr('Completed') : tr('Installation in progress') }}</span>
            </div>
        </div>
        <form v-if="open" class="mt-3 grid gap-3 rounded-lg border border-zinc-200 p-4" @submit.prevent="submit">
            <p v-if="pause">{{ pause }}</p>
            <fieldset v-else :disabled="busy || !!fingerprint" class="grid gap-3 sm:grid-cols-3">
                <label>{{ tr('IP address') }}<input class="form-field" v-model.trim="target.ip" required /></label>
                <label
                    >{{ tr('SSH port')
                    }}<input class="form-field" v-model.number="target.port" type="number" min="1" max="65535" required
                /></label>
                <label
                    >{{ tr('SSH user')
                    }}<input class="form-field" v-model.trim="target.user" autocomplete="off" required
                /></label>
            </fieldset>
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
            <p v-if="info" role="status">{{ info }}</p>
            <label
                >{{ tr("Owner's password")
                }}<input class="form-field" type="password" v-model="password" autocomplete="off" required
            /></label>
            <Alert v-if="error" tone="error">{{ error }}</Alert>
            <button type="submit" class="justify-self-start rounded bg-mare-800 px-3 py-2 text-white" :disabled="busy">
                {{
                    pause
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
