<script lang="ts">
export type RemoteAction =
    | 'check'
    | 'history'
    | 'support'
    | 'revoke'
    | 'storefront'
    | 'contract'
    | 'modules'
    | 'restart'
    | 'backup'
    | 'setup'
    | 'handover';
</script>

<script setup lang="ts">
import ShopInvitations from './ShopInvitations.vue';
import { ref, watch } from 'vue';
import { logLine } from '../../composables/shopConsole';
import type { Contract } from '../../composables/shopProvisioning';
import { jsonRequest } from '../../types/requests';
import Button from '../Button.vue';
import PayPalSettings from './PayPalSettings.vue';
import Alert from '../Alert.vue';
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
    contract: Contract;
    modules: string[] | null;
    storefront: string;
    status: string;
};
const props = defineProps<{ shop: Shop; labels: Record<string, string>; available: string[] }>();
const emit = defineEmits<{ changed: []; close: [] }>();
const action = defineModel<RemoteAction>('action', { required: true });
const actions: Record<RemoteAction, string> = {
    check: 'Verifica servizi',
    history: 'Storico e migrazioni',
    support: 'Assistenza in nuova scheda',
    revoke: 'Revoca assistenza',
    storefront: 'Stato vetrina',
    contract: 'Contratto, rinnovo e quota',
    modules: 'Gestisci moduli',
    restart: 'Riavvia negozio',
    backup: 'Backup locale con fermo',
    setup: 'Invito o codice di configurazione',
    handover: 'Consegna al cliente',
};
const password = ref(''),
    reason = ref(''),
    busy = ref(false),
    error = ref(''),
    next = ref(props.shop.storefront),
    renew = ref(false),
    contract = ref({ ...props.shop.contract }),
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
    () => props.shop.contract.version,
    () => {
        contract.value = { ...props.shop.contract };
        renew.value = false;
    },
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
        error.value = 'Consenti le nuove schede per aprire l’assistenza.';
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
                Previous: s.storefront,
                Next: next.value,
                Contract: contract.value,
                Renew: renew.value,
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
        error.value = e instanceof Error ? e.message : 'Operazione non confermata.';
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
                    ><input v-model="sendInvite" type="checkbox" /> Invia email a {{ shop.email }} · Link monouso di 24
                    ore. Deseleziona per il codice manuale. Ogni nuovo codice sostituisce il precedente.</label
                >
                <label v-if="action === 'support'"
                    >Motivo<input v-model.trim="reason" required maxlength="240" class="form-field"
                /></label>
                <label v-if="action === 'storefront'"
                    >Vetrina<select v-model="next" class="form-field">
                        <option value="">Aperta</option>
                        <option value="maintenance">Manutenzione</option>
                        <option value="suspended">Sospesa</option>
                    </select></label
                >
                <template v-if="action === 'contract'">
                    <label>Cliente<input v-model.trim="contract.customer" required class="form-field" /></label>
                    <label
                        >Email<input v-model.trim="contract.contact" type="email" required class="form-field"
                    /></label>
                    <label>Codice<input v-model.trim="contract.code" class="form-field" /></label>
                    <label>Piano<input v-model.trim="contract.plan" required class="form-field" /></label>
                    <label>Inizio<input v-model="contract.starts" type="date" required class="form-field" /></label>
                    <label>Scadenza<input v-model="contract.ends" type="date" class="form-field" /></label>
                    <label
                        >Quota MiB (0 illimitata)<input
                            v-model.number="contract.quotaMiB"
                            required
                            min="0"
                            type="number"
                            class="form-field"
                    /></label>
                    <label><input v-model="contract.trial" type="checkbox" /> Prova</label>
                    <label><input v-model="renew" type="checkbox" /> Rinnovo</label>
                </template>
                <template v-if="action === 'modules'">
                    <label v-for="id in new Set([...available, ...(shop.modules ?? [])])" :key="id"
                        ><input type="checkbox" v-model="modules" :value="id" /> {{ labels[id] || id }}</label
                    >
                </template>
                <template
                    v-if="action === 'modules' && (modules.includes('stripe') || modules.includes('payment-paypal'))"
                >
                    <p>
                        Il proprietario può collegare i conti in Vendite → Pagamenti. Le chiavi conservate vengono
                        ripristinate con la riassegnazione.
                    </p>
                    <label v-if="shop.status === 'assisted'"
                        ><input v-model="assist" type="checkbox" /> Configura durante l’allestimento</label
                    >
                    <div v-if="assist && shop.status === 'assisted' && modules.includes('stripe')" class="grid gap-2">
                        <code class="break-all">{{ shop.url }}/api/payments/stripe/webhook</code>
                        <label>ID account Stripe<input v-model.trim="stripe.account" autocomplete="off" /></label>
                        <label
                            >Chiave segreta<input
                                type="password"
                                v-model.trim="stripe.secret"
                                autocomplete="new-password"
                        /></label>
                        <label
                            >Segreto webhook<input
                                type="password"
                                v-model.trim="stripe.webhook"
                                autocomplete="new-password"
                        /></label>
                        <label
                            >Chiave pubblicabile facoltativa<input v-model.trim="stripe.publishable" autocomplete="off"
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
                <p v-if="['backup', 'restart', 'modules'].includes(action)">
                    Possibile fermo del negozio. Verifica prima ordini, pagamenti e importazioni.
                </p>
                <label
                    >Password del proprietario<input
                        type="password"
                        v-model="password"
                        autocomplete="current-password"
                        required
                        class="form-field"
                /></label>
                <div class="flex flex-wrap gap-2 sm:col-span-2">
                    <Button size="sm" type="submit" :disabled="busy || paypalSettings?.ready === false">{{
                        busy ? 'Attendi…' : actions[action]
                    }}</Button>
                    <Button size="sm" variant="secondary" @click="emit('close')">Chiudi</Button>
                </div>
            </fieldset>
            <Alert v-if="error" tone="error">{{ error }}</Alert>
            <div v-if="result" class="break-all" role="status">
                {{ result.message }} <code>{{ result.code }}</code>
                <p v-for="item in result.activity" :key="item.id">
                    {{ new Date(item.at).toLocaleString('it-IT') }} · {{ item.action }} {{ item.detail }}
                </p>
                <p v-for="item in result.history?.entries" :key="item.id">
                    {{ new Date(item.startedAt).toLocaleString('it-IT') }} · {{ item.release }} {{ item.outcome }}
                </p>
            </div>
        </form>
    </div>
</template>
