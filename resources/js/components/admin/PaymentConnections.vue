<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue';
import { jsonRequest } from '../../types/requests';
import Button from '../Button.vue';
import Card from '../Card.vue';
import Badge from '../Badge.vue';

type Connection = {
    provider: string;
    mode: string;
    account: string;
    url: string;
    sandboxUrl?: string;
    eventAt: number;
    unavailable: boolean;
    publishable?: boolean;
};
type State = { connections: Connection[]; revision: number; result: string };
const props = defineProps<{ methods: { provider_id?: string; active: boolean }[] }>();
const path = '/admin/payment-connections';
const state = ref<State>();
const selected = ref<Connection>();
const active = (c: Connection) => props.methods.some((m) => m.provider_id === c.provider && m.active);
const label = (c: Connection) => (c.provider === 'stripe' ? 'Stripe' : 'PayPal');
const paypal = computed(() => selected.value?.provider === 'payment-paypal');
const fields = computed(() =>
    paypal.value
        ? { merchant: 'Merchant ID', client: 'Client ID', secret: 'Client Secret', webhook: 'Webhook ID' }
        : {
              account: 'ID conto Stripe',
              secret: 'Chiave segreta',
              webhook: 'Segreto di firma webhook',
              publishable: 'Chiave pubblicabile',
          },
);
const shown = ref<{ field: string; value: string }>();
const pending = ref('');
const passwordInput = ref<HTMLInputElement>();
let timeout: number | undefined;
let disclosure = 0;
function hide() {
    disclosure++;
    window.clearTimeout(timeout);
    shown.value = undefined;
    pending.value = '';
}
function onEscape(event: KeyboardEvent) {
    if (event.key === 'Escape' && selected.value) conceal();
}
function conceal() {
    hide();
    password.value = '';
}
async function reveal(field: string) {
    const c = selected.value;
    if (!c || busy.value) return;
    const same = shown.value?.field === field;
    hide();
    if (same) return;
    error.value = '';
    notice.value = '';
    if (!password.value) {
        pending.value = field;
        await nextTick();
        passwordInput.value?.focus();
        return;
    }
    const current = disclosure;
    busy.value = true;
    try {
        const result = await jsonRequest<{ value: string }>(
            path,
            'post',
            { provider: c.provider, revision: state.value?.revision, password: password.value, reveal: field },
            signal.signal,
        );
        if (current !== disclosure || document.hidden) return;
        shown.value = { field, value: result.value };
        timeout = window.setTimeout(hide, 30000);
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Impossibile mostrare il valore.';
    } finally {
        password.value = '';
        busy.value = false;
    }
}
const stripeEvents = [
    'checkout.session.completed',
    'checkout.session.expired',
    'checkout.session.async_payment_succeeded',
    'checkout.session.async_payment_failed',
    'refund.created',
    'refund.updated',
    'refund.failed',
    'charge.refunded',
];
const paypalEvents = [
    'CHECKOUT.ORDER.APPROVED',
    'CHECKOUT.PAYMENT-APPROVAL.REVERSED',
    'PAYMENT.CAPTURE.COMPLETED',
    'PAYMENT.CAPTURE.PENDING',
    'PAYMENT.CAPTURE.DECLINED',
    'PAYMENT.CAPTURE.REVERSED',
    'PAYMENT.CAPTURE.REFUNDED',
    'PAYMENT.REFUND.PENDING',
    'PAYMENT.REFUND.FAILED',
];
const empty = () => ({ account: '', secret: '', webhook: '', publishable: '', client: '', mode: 'sandbox' });
const keys = ref(empty());
const password = ref('');
const confirmChange = ref(false);
const busy = ref(false);
const notice = ref('');
const error = ref('');
const verified = ref('');
const editing = ref(false);
const signal = new AbortController();
const live = computed(() => (paypal.value ? keys.value.mode === 'live' : keys.value.secret.startsWith('sk_live_')));
const hook = computed(() =>
    paypal.value && !live.value && selected.value?.sandboxUrl ? selected.value.sandboxUrl : selected.value?.url,
);
const ready = computed(
    () => keys.value.account && keys.value.secret && keys.value.webhook && (!paypal.value || keys.value.client),
);
watch(
    keys,
    () => {
        verified.value = '';
        confirmChange.value = false;
    },
    { deep: true },
);
onUnmounted(() => {
    conceal();
    signal.abort();
    document.removeEventListener('visibilitychange', conceal);
    window.removeEventListener('pagehide', conceal);
    window.removeEventListener('keydown', onEscape);
});
async function refresh(operation = '') {
    state.value = await jsonRequest<State>(
        path + (operation ? '?operation=' + operation : ''),
        'get',
        undefined,
        signal.signal,
    );
    return state.value.result;
}
onMounted(async () => {
    document.addEventListener('visibilitychange', conceal);
    window.addEventListener('pagehide', conceal);
    window.addEventListener('keydown', onEscape);
    try {
        await refresh();
    } catch {
        error.value = 'Collegamenti non disponibili. Verifica la consegna del negozio e ricarica la pagina.';
    }
});
async function copyHook() {
    if (!hook.value) return;
    try {
        await navigator.clipboard.writeText(hook.value);
        notice.value = 'URL copiato.';
    } catch {
        notice.value = 'Seleziona e copia il testo dell’indirizzo.';
    }
}
function open(c?: Connection, edit = false) {
    hide();
    selected.value = c;
    editing.value = edit;
    keys.value = empty();
    if (c?.mode === 'live') keys.value.mode = 'live';
    password.value = '';
    confirmChange.value = false;
    error.value = '';
    notice.value = '';
    verified.value = '';
}
async function submit(action: 'verify' | 'save' | 'toggle') {
    const c = selected.value;
    if (!c || !password.value || busy.value) return;
    hide();
    const operation = Array.from(crypto.getRandomValues(new Uint8Array(16)), (b) =>
        b.toString(16).padStart(2, '0'),
    ).join('');
    const { account, client, secret, webhook, mode, publishable } = keys.value;
    busy.value = true;
    error.value = '';
    notice.value = '';
    verified.value = '';
    try {
        await jsonRequest(
            path,
            'post',
            {
                operation,
                provider: c.provider,
                revision: state.value?.revision,
                password: password.value,
                active: action === 'toggle' ? !active(c) : undefined,
                verify: action === 'verify',
                confirmChange: confirmChange.value,
                stripe: editing.value && !paypal.value ? { account, secret, webhook, publishable } : undefined,
                paypal:
                    editing.value && paypal.value ? { merchant: account, mode, client, secret, webhook } : undefined,
            },
            signal.signal,
        );
        password.value = '';
        if (action === 'toggle') {
            window.location.reload();
            return;
        }
        notice.value = 'Verifica in corso. Il negozio potrebbe riavviarsi durante il salvataggio.';
        for (let i = 0; i < 115 && !signal.signal.aborted; i++) {
            await new Promise((resolve) => setTimeout(resolve, i < 5 ? 700 : 2000));
            let result = '';
            try {
                result = await refresh(operation);
            } catch {
                continue;
            }
            if (!result) continue;
            notice.value = '';
            if (result === 'saved') {
                open();
                notice.value = label(c) + ' collegato. Per incassare, apri Gestisci e attiva il metodo al checkout.';
                return;
            }
            if (result === 'verified') {
                verified.value =
                    (paypal.value
                        ? 'Accesso e configurazione del webhook verificati. Il beneficiario viene controllato sull’ordine.'
                        : 'Conto Stripe verificato. La firma richiede un evento valido.') +
                    ' ' +
                    new Date().toLocaleString('it-IT');
                return;
            }
            if (result === 'unknown' || result === 'failed') break;
            throw new Error(result);
        }
        throw new Error('Esito non confermato. Ricarica la pagina e controlla il collegamento prima di riprovare.');
    } catch (e) {
        notice.value = '';
        error.value = e instanceof Error ? e.message : 'Operazione non riuscita.';
    } finally {
        busy.value = false;
        password.value = '';
    }
}
</script>
<template>
    <Card v-if="state?.connections.length || error" title="Conti di pagamento" icon="card">
        <div class="grid gap-3 lg:grid-cols-2">
            <section
                v-for="c in state?.connections"
                :key="c.provider"
                class="grid min-w-0 content-start gap-2 rounded-xl border border-zinc-200 p-4"
            >
                <div class="flex flex-wrap items-center justify-between gap-2">
                    <h3 class="font-semibold">{{ label(c) }}</h3>
                    <Badge :variant="c.account && !c.unavailable ? 'cielo' : 'sabbia'">{{
                        c.unavailable ? 'Non operativo' : c.account ? 'Collegato' : 'Da configurare'
                    }}</Badge>
                </div>
                <p class="text-sm">
                    {{ c.account ? c.account + ' · ' + c.mode + ' · ' : '' }}Checkout
                    {{ active(c) ? 'attivo' : 'sospeso' }}
                </p>
                <p v-if="c.mode && c.mode !== 'live'" class="text-sm text-amber-800">
                    Ambiente di prova · gli incassi sono simulati.
                </p>
                <p v-if="c.account" class="text-sm text-zinc-600">
                    {{
                        c.eventAt
                            ? 'Ultimo evento firmato · ' + new Date(c.eventAt * 1000).toLocaleString('it-IT')
                            : 'Nessun evento firmato ricevuto dall’ultimo avvio.'
                    }}
                </p>
                <Button class="justify-self-start" :disabled="busy" @click="open(c, !c.account)"
                    >{{ c.account ? 'Gestisci' : 'Configura' }} {{ label(c) }}</Button
                >
            </section>
        </div>
        <fieldset
            v-if="selected"
            :disabled="busy"
            class="mt-4 grid min-w-0 gap-3 border-t border-zinc-200 pt-4 text-sm"
        >
            <div class="flex flex-wrap items-center justify-between gap-2">
                <h3 class="font-semibold">{{ label(selected) }} · {{ editing ? 'Collegamento' : 'Gestione' }}</h3>
                <button type="button" class="underline" @click="open()">Chiudi</button>
            </div>
            <div v-if="!editing && selected.account" class="grid min-w-0 gap-3 sm:grid-cols-2">
                <div v-for="(name, field) in fields" :key="field" class="grid min-w-0 gap-1">
                    <label :for="'stored-' + field">{{ name }}</label>
                    <div v-if="field !== 'publishable' || selected.publishable" class="relative min-w-0">
                        <input
                            :id="'stored-' + field"
                            :type="shown?.field === field ? 'text' : 'password'"
                            :value="shown?.field === field ? shown.value : '••••••••••••'"
                            readonly
                            autocomplete="off"
                            spellcheck="false"
                            style="padding-right: 3rem"
                            class="font-mono"
                        />
                        <button
                            type="button"
                            class="absolute inset-y-0 right-0 grid w-11 place-items-center rounded-lg text-zinc-600 hover:bg-zinc-100"
                            :aria-label="(shown?.field === field ? 'Nascondi ' : 'Mostra ') + name"
                            :title="shown?.field === field ? 'Nascondi' : 'Mostra'"
                            :aria-pressed="shown?.field === field"
                            @click="reveal(field)"
                        >
                            <svg
                                aria-hidden="true"
                                width="20"
                                height="20"
                                viewBox="0 0 24 24"
                                fill="none"
                                stroke="currentColor"
                                stroke-width="1.8"
                                stroke-linecap="round"
                            >
                                <path d="M2 12Q12 -4 22 12Q12 28 2 12Z" />
                                <circle cx="12" cy="12" r="3" />
                                <path v-if="shown?.field === field" d="M3 3L21 21" />
                            </svg>
                        </button>
                    </div>
                    <p v-else class="rounded-lg bg-zinc-50 p-3 text-zinc-600">Non configurata</p>
                </div>
                <p class="text-xs text-zinc-600 sm:col-span-2">
                    Conferma la password per mostrare un valore per 30 secondi. Premi di nuovo l’occhio per nasconderlo.
                </p>
            </div>
            <p>Registra questo webhook nel tuo conto {{ label(selected) }}.</p>
            <code class="min-w-0 select-all break-all rounded-lg bg-zinc-100 p-3">{{ hook }}</code>
            <button type="button" class="justify-self-start underline" @click="copyHook">Copia URL webhook</button>
            <details class="min-w-0 rounded-lg bg-zinc-50 p-3">
                <summary class="cursor-pointer font-medium">Dove trovo le chiavi e quali eventi seleziono?</summary>
                <p v-if="paypal" class="my-2">
                    Apri
                    <a
                        href="https://developer.paypal.com/dashboard/applications/"
                        target="_blank"
                        rel="noopener noreferrer"
                        class="underline"
                        >PayPal Developer</a
                    >
                    e scegli l’app REST del venditore nell’ambiente corretto. Copia Client ID e Client Secret, registra
                    l’URL e recupera il Webhook ID. Usa il Merchant ID del venditore.
                </p>
                <p v-else class="my-2">
                    Apri la
                    <a
                        href="https://dashboard.stripe.com/apikeys"
                        target="_blank"
                        rel="noopener noreferrer"
                        class="underline"
                        >sezione chiavi di Stripe</a
                    >
                    e usa lo stesso ambiente del conto. Registra l’URL in Webhook e copia il segreto di firma
                    dell’endpoint. Per il checkout ospitato lascia vuota la chiave pubblicabile.
                </p>
                <p>Seleziona questi eventi per il negozio.</p>
                <ul class="mt-1 grid gap-1 break-all font-mono text-xs">
                    <li v-for="event in paypal ? paypalEvents : stripeEvents" :key="event">{{ event }}</li>
                </ul>
            </details>
            <template v-if="editing">
                <p>
                    Usa un conto dedicato al negozio. Dopo il salvataggio potrai consultare i valori con la tua
                    password.
                </p>
                <div class="grid gap-3 sm:grid-cols-2">
                    <label v-if="paypal"
                        >Ambiente<select v-model="keys.mode">
                            <option value="sandbox">Sandbox</option>
                            <option value="live" :disabled="!selected.url.startsWith('https://')">Live</option>
                        </select></label
                    >
                    <label
                        >{{ paypal ? 'Merchant ID' : 'ID conto Stripe'
                        }}<input autocomplete="off" spellcheck="false" maxlength="160" v-model.trim="keys.account"
                    /></label>
                    <label v-if="paypal"
                        >Client ID<input
                            autocomplete="off"
                            spellcheck="false"
                            maxlength="512"
                            v-model.trim="keys.client"
                    /></label>
                    <label
                        >{{ paypal ? 'Client Secret' : 'Chiave segreta'
                        }}<input type="password" maxlength="512" autocomplete="new-password" v-model.trim="keys.secret"
                    /></label>
                    <label
                        >{{ paypal ? 'Webhook ID' : 'Segreto di firma webhook'
                        }}<input
                            type="password"
                            maxlength="512"
                            autocomplete="new-password"
                            v-model.trim="keys.webhook"
                    /></label>
                    <label v-if="!paypal"
                        >Chiave pubblicabile per Elements (facoltativa)<input
                            maxlength="512"
                            autocomplete="off"
                            v-model.trim="keys.publishable"
                    /></label>
                </div>
                <p class="text-amber-800">
                    {{ live ? 'Live · incassi reali dopo l’attivazione.' : 'Ambiente di prova · pagamenti simulati.' }}
                </p>
                <label v-if="selected.account" class="flex items-start gap-2"
                    ><input type="checkbox" v-model="confirmChange" />Cambio conto o ambiente. Per gli ordini precedenti
                    gestirò i rimborsi direttamente sul conto originale {{ label(selected) }}.</label
                >
            </template>
            <template v-else>
                <p v-if="active(selected)">
                    Sospendi gli incassi prima di sostituire le credenziali. Puoi continuare a gestire gli ordini
                    precedenti.
                </p>
                <button v-else type="button" class="justify-self-start underline" @click="open(selected, true)">
                    Aggiorna credenziali o cambia conto
                </button>
            </template>
            <label
                >Password personale del proprietario<input
                    ref="passwordInput"
                    type="password"
                    @keydown.enter.prevent="pending && reveal(pending)"
                    autocomplete="current-password"
                    maxlength="1024"
                    v-model="password"
            /></label>
            <div v-if="pending" class="flex flex-wrap gap-2">
                <Button :disabled="!password" @click="reveal(pending)">Mostra valore</Button>
                <Button variant="secondary" @click="conceal">Annulla</Button>
            </div>
            <div v-else class="flex flex-wrap gap-2">
                <Button variant="secondary" :disabled="!password || (editing && !ready)" @click="submit('verify')"
                    >Verifica connessione</Button
                >
                <Button v-if="editing" :disabled="!password || !ready" @click="submit('save')"
                    >Salva credenziali</Button
                >
                <Button v-else :disabled="!password" @click="submit('toggle')">{{
                    active(selected) ? 'Sospendi' : 'Attiva al checkout'
                }}</Button>
            </div>
        </fieldset>
        <p v-if="error" class="mt-3 text-sm text-red-700" role="alert">{{ error }}</p>
        <p v-if="notice || verified" class="mt-3 text-sm text-mare-800" role="status">{{ notice || verified }}</p>
    </Card>
</template>
<style scoped>
label:not(.flex) {
    display: grid;
    gap: 0.3rem;
    min-width: 0;
}
input:not([type='checkbox']),
select {
    min-width: 0;
    width: 100%;
    border: 1px solid #d4d4d8;
    border-radius: 0.5rem;
    padding: 0.6rem;
    background: white;
}
</style>
