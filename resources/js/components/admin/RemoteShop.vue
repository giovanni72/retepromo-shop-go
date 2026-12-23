<script lang="ts">
export type RemoteAction =
    | 'check'
    | 'history'
    | 'support'
    | 'revoke'
    | 'ssr'
    | 'storefront'
    | 'modules'
    | 'restart'
    | 'backup'
    | 'setup'
    | 'handover';
</script>

<script setup lang="ts">
import { useRegionalFormat } from '../../composables/regionalFormat';
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';

import ShopInvitations from './ShopInvitations.vue';
import { ref, watch } from 'vue';
import { logLine } from '../../composables/shopConsole';
import { jsonRequest } from '../../types/requests';
import Button from '../Button.vue';
import PayPalSettings from './PayPalSettings.vue';
import Alert from '../Alert.vue';
const formats = useRegionalFormat();

const tr = useInterfaceLanguage(messagesIT);
const assist = ref(false);
const stripe = ref({ account: '', secret: '', webhook: '', publishable: '' });
const paypalSettings = ref<InstanceType<typeof PayPalSettings>>();
type Shop = {
    email: string;
    url?: string;
    paypalConfigured?: boolean;
    paypalUnavailable?: boolean;
    paypalPackageBlocked?: boolean;
    domain: string;
    node: string;
    reference: string;
    generation: number;
    revision: number;
    modules: string[] | null;
    ssrMode?: string;
    rendering?: { state: string; meanMS: number; fallbacks: number };
    storefront: string;
    status: string;
};
const props = defineProps<{ shop: Shop; labels: Record<string, string>; available: string[] }>();
const emit = defineEmits<{ changed: []; close: [] }>();
const action = defineModel<RemoteAction>('action', { required: true });
const actions: Record<RemoteAction, string> = {
    check: tr('Verifica servizi', 'Check services'),
    history: tr('Storico e migrazioni', 'History and migrations'),
    support: tr('Assistenza in nuova scheda', 'Support in a new tab'),
    revoke: tr('Revoca assistenza', 'Revoke support access'),
    ssr: tr('Rendering SSR', 'SSR rendering'),
    storefront: tr('Stato vetrina', 'Storefront status'),
    modules: tr('Gestisci moduli', 'Manage modules'),
    restart: tr('Riavvia negozio', 'Restart store'),
    backup: tr('Backup locale con fermo', 'Local backup with downtime'),
    setup: tr('Invito o codice di configurazione', 'Invitation or setup code'),
    handover: tr('Consegna al cliente', 'Handover to customer'),
};
const password = ref(''),
    reason = ref(''),
    busy = ref(false),
    error = ref(''),
    mode = ref(props.shop.ssrMode ?? ''),
    next = ref(props.shop.storefront),
    modules = ref([...(props.shop.modules ?? [])]);
type Result = {
    message: string;
    target?: string;
    code?: string;
    activity?: { id: number; at: string; action: string; detail: string }[];
    history?: { entries: { id: number; startedAt: string; outcome: string; release: string }[] };
};
const sendInvite = ref(true);
const revision = ref(0);
const result = ref<Result>();
watch(assist, () => {
    stripe.value = { account: '', secret: '', webhook: '', publishable: '' };
});
function clear() {
    sendInvite.value = true;
    assist.value = false;
    password.value = '';
    reason.value = '';
    error.value = '';
    result.value = undefined;
}
watch(action, clear);
watch(
    () => props.shop.ssrMode,
    (v) => (mode.value = v ?? ''),
);
watch(
    () => props.shop.revision,
    () => {
        modules.value = [...(props.shop.modules ?? [])];
    },
);
watch(
    () => props.shop.storefront,
    (value) => {
        next.value = value;
    },
);
async function submit(verify = false) {
    if (busy.value) return;
    const s = props.shop;
    const old = s.modules ?? [];
    const tab = action.value === 'support' ? window.open('about:blank', '_blank') : null;
    if (action.value === 'support' && !tab) {
        error.value = tr('Allow new tabs to open support.');
        return;
    }
    if (tab) tab.opener = null;
    busy.value = true;
    error.value = '';
    result.value = undefined;
    try {
        const reply = await jsonRequest<Result>('/admin/shops/remote', 'post', {
            Password: password.value,
            Command: {
                Domain: s.domain,
                stripe:
                    action.value === 'modules' &&
                    assist.value &&
                    s.status === 'assisted' &&
                    modules.value.includes('stripe') &&
                    stripe.value.account
                        ? stripe.value
                        : undefined,
                paypal: action.value === 'modules' ? paypalSettings.value?.credentials : undefined,
                verifyPaypal: verify,
                Reference: s.reference,
                Node: s.node,
                Generation: s.generation,
                Revision: s.revision,
                Action: action.value,
                SendInvite: sendInvite.value && (action.value === 'setup' || action.value === 'handover'),
                Reason: reason.value,
                Previous: action.value === 'ssr' ? (s.ssrMode ?? '') : s.storefront,
                Next: action.value === 'ssr' ? mode.value : next.value,
                Add: modules.value.filter((m) => !old.includes(m)),
                Remove: old.filter((m) => !modules.value.includes(m)),
            },
        });
        if (verify) {
            paypalSettings.value?.verified();
            return;
        }
        if (tab && reply.target) tab.location.replace(reply.target);
        if (action.value === 'modules') {
            paypalSettings.value?.reset();
            assist.value = false;
        }
        result.value = reply;
        logLine('ok', s.domain + ': ' + reply.message);
        revision.value++;
        emit('changed');
    } catch (e) {
        tab?.close();
        error.value = e instanceof Error ? e.message : tr('Unconfirmed operation.');
        logLine('error', s.domain + ': ' + error.value);
    } finally {
        password.value = '';
        busy.value = false;
    }
}
</script>
<template>
    <div>
        <h3 class="mb-3 font-semibold text-zinc-900">{{ actions[action] }}</h3>
        <ShopInvitations
            v-if="action === 'setup' || action === 'handover'"
            class="mb-3"
            :domain="shop.domain"
            :revision="revision"
        />
        <form class="grid gap-3" @submit.prevent="submit()">
            <fieldset :disabled="busy" class="grid gap-2 sm:grid-cols-2">
                <label v-if="action === 'setup' || action === 'handover'"
                    ><input v-model="sendInvite" type="checkbox" /> {{ tr('Send email to') }} {{ shop.email }}
                    {{
                        tr(
                            '· 24 hour disposable link. Uncheck for manual code. Each new code replaces the previous one.',
                        )
                    }}</label
                >
                <label v-if="action === 'support'"
                    >{{ tr('Reason') }}<input v-model.trim="reason" required maxlength="240" class="form-field"
                /></label>
                <label v-if="action === 'ssr'"
                    >{{ tr('The actual change restarts the store on the assigned node.')
                    }}<select class="form-field" v-model="mode">
                        <option value="">{{ tr('Inherit') }}</option>
                        <option value="on">{{ tr('Active') }}</option>
                        <option value="off">{{ tr('Inactive') }}</option>
                    </select></label
                >
                <label v-if="action === 'storefront'"
                    >{{ tr('Storefront')
                    }}<select v-model="next" class="form-field">
                        <option value="">{{ tr('Open [2]') }}</option>
                        <option value="maintenance">{{ tr('Maintenance') }}</option>
                        <option value="suspended">{{ tr('Suspended') }}</option>
                    </select></label
                >
                <template v-if="action === 'modules'">
                    <label v-for="id in new Set([...available, ...(shop.modules ?? [])])" :key="id"
                        ><input type="checkbox" v-model="modules" :value="id" /> {{ labels[id] || id }}</label
                    >
                </template>
                <template
                    v-if="action === 'modules' && (modules.includes('stripe') || modules.includes('payment-paypal'))"
                >
                    <p>
                        {{
                            tr(
                                'The owner can connect the accounts in Sales → Payments. The saved keys are restored with reassignment.',
                            )
                        }}
                    </p>
                    <label v-if="shop.status === 'assisted'"
                        ><input v-model="assist" type="checkbox" /> {{ tr('Set up during the setup') }}</label
                    >
                    <div v-if="assist && shop.status === 'assisted' && modules.includes('stripe')" class="grid gap-2">
                        <code class="break-all">{{ shop.url }}/api/payments/stripe/webhook</code>
                        <label
                            >{{ tr('Stripe account ID') }}<input v-model.trim="stripe.account" autocomplete="off"
                        /></label>
                        <label
                            >{{ tr('Secret key')
                            }}<input type="password" v-model.trim="stripe.secret" autocomplete="new-password"
                        /></label>
                        <label
                            >{{ tr('Secret webhook')
                            }}<input type="password" v-model.trim="stripe.webhook" autocomplete="new-password"
                        /></label>
                        <label
                            >{{ tr('Optional Publishing Key')
                            }}<input v-model.trim="stripe.publishable" autocomplete="off"
                        /></label>
                    </div>
                </template>
                <PayPalSettings
                    v-if="
                        assist &&
                        shop.status === 'assisted' &&
                        action === 'modules' &&
                        modules.includes('payment-paypal') &&
                        shop.url
                    "
                    ref="paypalSettings"
                    :store="{ ...shop, url: shop.url }"
                    :busy="busy"
                    :can-verify="!!password"
                    @verify="submit(true)"
                />
                <p v-if="['backup', 'restart', 'modules', 'ssr'].includes(action)">
                    {{ tr('Possible store stop. Check first orders, payments and imports.') }}
                </p>
                <label
                    >{{ tr("Owner's password")
                    }}<input
                        type="password"
                        v-model="password"
                        autocomplete="current-password"
                        required
                        class="form-field"
                /></label>
                <div class="flex flex-wrap gap-2 sm:col-span-2">
                    <Button
                        size="sm"
                        type="submit"
                        :disabled="
                            busy ||
                            paypalSettings?.ready === false ||
                            (action === 'ssr' && mode === (shop.ssrMode ?? ''))
                        "
                        >{{ busy ? tr('Wait…') : actions[action] }}</Button
                    >
                    <Button size="sm" variant="secondary" @click="emit('close')">{{ tr('Close') }}</Button>
                </div>
            </fieldset>
            <Alert v-if="error" tone="error">{{ error }}</Alert>
            <div v-if="result" class="break-all" role="status">
                {{ result.message }} <code>{{ result.code }}</code>
                <p v-for="item in result.activity" :key="item.id">
                    {{ new Date(item.at).toLocaleString(formats.locale.value, { timeZone: formats.zone.value }) }} ·
                    {{ item.action }} {{ item.detail }}
                </p>
                <p v-for="item in result.history?.entries" :key="item.id">
                    {{
                        new Date(item.startedAt).toLocaleString(formats.locale.value, { timeZone: formats.zone.value })
                    }}
                    · {{ item.release }} {{ item.outcome }}
                </p>
            </div>
        </form>
    </div>
</template>
