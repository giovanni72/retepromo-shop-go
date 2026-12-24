<script setup lang="ts">
import { ref } from 'vue';
import { jsonRequest } from '../../types/requests';
import Button from '../Button.vue';
import Alert from '../Alert.vue';
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messages from '../../../translations/ui/adminPanel.json';
const tr = useInterfaceLanguage(messages);
type Result = { error?: string; fingerprint?: string; info?: string };
const open = ref(false),
    busy = ref(false),
    error = ref(''),
    password = ref(''),
    secret = ref(''),
    confirmed = ref(false);
const target = ref({ ip: '', user: 'root', port: 22 });
const fingerprint = ref(''),
    info = ref('');
function reset() {
    fingerprint.value = '';
    confirmed.value = false;
    info.value = '';
    password.value = '';
    secret.value = '';
    error.value = '';
}
async function submit() {
    if (busy.value) return;
    const action = fingerprint.value ? 'inspect' : 'identify';
    busy.value = true;
    error.value = '';
    try {
        const result = await jsonRequest<Result>('/admin/shops/installations', 'post', {
            password: password.value,
            request: { action, ...target.value, fingerprint: fingerprint.value, secret: secret.value },
        });
        if (result.error) {
            const failures: Record<string, string> = {
                unavailable: tr('Installer unavailable'),
                target: tr('Target not allowed'),
                auth: tr('Check SSH access and fingerprint'),
                check: tr('Check sudo, free ports and Ubuntu 24.04'),
            };
            error.value = failures[result.error] ?? tr('Unconfirmed operation.');
        } else if (result.fingerprint) fingerprint.value = result.fingerprint;
        else info.value = result.info ?? '';
    } catch (e) {
        error.value = e instanceof Error ? e.message : tr('Unconfirmed operation.');
    } finally {
        busy.value = false;
        password.value = '';
        secret.value = '';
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
        <form v-if="open" class="mt-3 grid gap-3 rounded-lg border border-zinc-200 p-4" @submit.prevent="submit">
            <fieldset :disabled="busy || !!fingerprint" class="grid gap-3 sm:grid-cols-3">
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
                    >{{ tr('SSH password or private key')
                    }}<textarea
                        v-model="secret"
                        class="form-field"
                        autocomplete="off"
                        required
                        spellcheck="false"
                        style="-webkit-text-security: disc"
                    ></textarea>
                </label>
            </template>
            <p v-if="info" role="status">{{ info }}</p>
            <label
                >{{ tr("Owner's password")
                }}<input class="form-field" type="password" v-model="password" autocomplete="off" required
            /></label>
            <Alert v-if="error" tone="error">{{ error }}</Alert>
            <button type="submit" class="justify-self-start rounded bg-mare-800 px-3 py-2 text-white" :disabled="busy">
                {{ fingerprint ? tr('Check VPS') : tr('Read SSH fingerprint') }}
            </button>
        </form>
    </div>
</template>
