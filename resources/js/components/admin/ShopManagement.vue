<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import Button from '../Button.vue';
import { jsonRequest } from '../../types/requests';

type State = {
    modules: string[];
    revision: number;
    stripeConfigured: boolean;
    stripeUnavailable?: boolean;
    stripePackageBlocked?: boolean;
};
type Change = {
    id: number;
    at: string;
    actor: number;
    added: string[];
    removed: string[];
    credentialsChanged: boolean;
};
const props = defineProps<{
    store: State & { url: string; domain: string; reference: string; removal?: string; status: string };
    available: string[];
    labels: Record<string, string>;
}>();
const emit = defineEmits<{ assigned: [State]; removed: [string] }>();
const options = computed(() => [...new Set([...Object.keys(props.labels), ...props.store.modules])]);
const action = ref<'modules' | 'deletions'>();
const selected = ref<string[]>([]);
const add = computed(() => selected.value.filter((id) => !props.store.modules.includes(id)));
const remove = computed(() => props.store.modules.filter((id) => !selected.value.includes(id)));
function moduleStatus(id: string) {
    if (remove.value.includes(id)) return 'Da disattivare';
    if (add.value.includes(id)) return 'Da attivare';
    const assigned = props.store.modules.includes(id);
    if (!props.available.includes(id)) return assigned ? 'Assegnato · non disponibile' : 'Non disponibile';
    if (!assigned) return 'Inattivo';
    if (props.store.status === 'unavailable') return 'Assegnato';
    if (id === 'stripe' && props.store.stripeUnavailable) return 'Non operativo';
    return 'Attivo';
}
const names = (ids: string[]) => ids.map((id) => props.labels[id] ?? id).join(', ');
const rotate = ref(false);
const needsKeys = computed(() => selected.value.includes('stripe') && (!props.store.stripeConfigured || rotate.value));
const emptyKeys = () => ({ account: '', secret: '', webhook: '', publishable: '' });
const keys = ref(emptyKeys());
watch(needsKeys, (needed) => {
    if (!needed) keys.value = emptyKeys();
});
const keysReady = computed(
    () =>
        !needsKeys.value ||
        (!(keys.value.secret.startsWith('sk_live_') && !props.store.url.startsWith('https://')) &&
            /^acct_[A-Za-z0-9]+$/.test(keys.value.account) &&
            /^(sk_(test|live)|rkcs_test)_[^\s]+$/.test(keys.value.secret) &&
            /^whsec_[^\s]+$/.test(keys.value.webhook)),
);
const history = ref<Change[]>([]);
const more = ref(false);
const showHistory = ref(false);
async function loadHistory(before = 0) {
    busy.value = true;
    error.value = '';
    try {
        const query = new URLSearchParams({
            domain: props.store.domain,
            reference: props.store.reference,
            before: String(before),
        });
        const rows = await jsonRequest<Change[]>('/admin/shops/modules?' + query.toString());
        history.value = before ? [...history.value, ...rows] : rows;
        more.value = rows.length === 20;
        showHistory.value = true;
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Storico non disponibile.';
    } finally {
        busy.value = false;
    }
}
function edit() {
    selected.value = [...props.store.modules];
    action.value = 'modules';
}
const backup = ref('full');
const confirmation = ref('');
const password = ref('');
const error = ref('');
const busy = ref(false);
const notice = ref('');
const choices = [
    ['full', 'Completo', 'Database, configurazione del negozio, media privati e immagini condivise associate.'],
    ['database', 'Solo database', 'Conserva i dati senza i file del sito.'],
    ['none', 'Nessun backup', 'Elimina definitivamente il negozio senza creare una copia.'],
];
function close() {
    action.value = undefined;
    selected.value = [];
    keys.value = emptyKeys();
    rotate.value = false;
    showHistory.value = false;
    history.value = [];
    backup.value = 'full';
    confirmation.value = '';
    password.value = '';
    error.value = '';
}
async function submit() {
    if (!action.value || busy.value || (action.value === 'modules' && !keysReady.value)) return;
    busy.value = true;
    error.value = '';
    notice.value = '';
    const { domain, reference, removal } = props.store;
    const base = { domain, reference, password: password.value };
    try {
        if (action.value === 'modules') {
            const response = await jsonRequest<State>('/admin/shops/modules', 'post', {
                ...base,
                modules: add.value,
                remove: remove.value,
                revision: props.store.revision,
                stripe: needsKeys.value ? keys.value : undefined,
            });
            emit('assigned', response);
            notice.value =
                props.store.status === 'unavailable'
                    ? 'Moduli assegnati. Saranno attivi al prossimo avvio del negozio.'
                    : 'Modifiche ai moduli salvate.';
        } else {
            const result = await jsonRequest<{ backup: string }>('/admin/shops/deletions', 'post', {
                ...base,
                backup: removal ? 'resume' : backup.value,
                confirmation: confirmation.value,
            });
            emit('removed', result.backup);
        }
        close();
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Operazione non riuscita.';
    } finally {
        busy.value = false;
        password.value = '';
        keys.value = emptyKeys();
    }
}
</script>
<template>
    <div class="grid w-full min-w-0 gap-2 text-sm">
        <p v-if="notice && !action" role="status" class="text-green-800">{{ notice }}</p>
        <div v-if="!action" class="flex flex-wrap items-center gap-3">
            <Button v-if="!store.removal" size="sm" variant="secondary" @click="edit">Gestisci moduli</Button>
            <Button size="sm" variant="danger-text" @click="action = 'deletions'">{{
                store.removal ? 'Completa eliminazione' : 'Elimina negozio'
            }}</Button>
        </div>
        <form
            v-else
            class="grid min-w-0 gap-3 rounded-xl border p-4"
            :class="action === 'deletions' ? 'border-red-200 bg-red-50' : 'border-zinc-200'"
            @submit.prevent="submit"
        >
            <fieldset v-if="action === 'modules'" class="grid min-w-0 gap-3" :disabled="busy">
                <legend class="mb-2 break-all font-semibold">Moduli di {{ store.domain }}</legend>
                <p v-if="store.stripePackageBlocked" class="text-red-700">
                    Il pacchetto Stripe è cambiato o non è verificabile. Ripristina la versione approvata o completa
                    l’aggiornamento dal pannello Moduli del centrale.
                </p>
                <p v-else-if="store.stripeUnavailable" class="text-red-700">
                    Stripe non operativo. Controlla pacchetto e credenziali.
                </p>
                <label
                    v-for="id in options"
                    :key="id"
                    class="flex items-center justify-between gap-2 border-b border-zinc-100 pb-2"
                >
                    <span class="flex items-center gap-2"
                        ><input
                            v-model="selected"
                            type="checkbox"
                            :value="id"
                            :disabled="!available.includes(id) && !store.modules.includes(id)"
                        />{{ labels[id] ?? id }}</span
                    >
                    <span
                        class="text-xs font-medium"
                        :class="
                            add.includes(id) || remove.includes(id)
                                ? 'text-amber-800'
                                : moduleStatus(id) === 'Attivo'
                                  ? 'text-green-800'
                                  : 'text-zinc-500'
                        "
                    >
                        {{ moduleStatus(id) }}
                    </span></label
                >
                <div v-if="selected.includes('stripe')" class="grid min-w-0 gap-2 rounded-lg bg-zinc-50 p-3">
                    <p class="text-xs">
                        Usa un account dedicato a questo negozio. Configura il webhook su
                        <code class="select-all break-all">{{ store.url }}/api/payments/stripe/webhook</code>. Abilita
                        poi il metodo di pagamento nel negozio.
                    </p>
                    <label v-if="store.stripeConfigured" class="flex items-center gap-2"
                        ><input v-model="rotate" type="checkbox" />Aggiorna credenziali dello stesso account</label
                    >
                    <template v-if="needsKeys">
                        <label class="grid gap-1"
                            >ID account Stripe<textarea
                                rows="1"
                                spellcheck="false"
                                autocapitalize="none"
                                v-model.trim="keys.account"
                                required
                                autocomplete="off"
                                placeholder="acct_…"
                                class="min-w-0 rounded-lg border border-zinc-300 px-3 py-2"
                            />
                        </label>
                        <label class="grid gap-1"
                            >Chiave segreta<input
                                v-model.trim="keys.secret"
                                type="password"
                                required
                                autocomplete="new-password"
                                class="min-w-0 rounded-lg border border-zinc-300 px-3 py-2"
                        /></label>
                        <label class="grid gap-1"
                            >Segreto webhook<input
                                v-model.trim="keys.webhook"
                                type="password"
                                required
                                autocomplete="new-password"
                                class="min-w-0 rounded-lg border border-zinc-300 px-3 py-2"
                        /></label>
                        <label class="grid gap-1"
                            >Chiave pubblicabile per Elements (facoltativa)<textarea
                                rows="1"
                                spellcheck="false"
                                autocapitalize="none"
                                v-model.trim="keys.publishable"
                                autocomplete="off"
                                class="min-w-0 rounded-lg border border-zinc-300 px-3 py-2"
                            />
                        </label>
                        <p
                            v-if="keys.secret.startsWith('sk_live_') && !store.url.startsWith('https://')"
                            role="alert"
                            class="text-xs text-red-700"
                        >
                            Per le chiavi live serve HTTPS. In locale usa chiavi di test.
                        </p>
                        <p v-else-if="!keysReady" class="text-xs text-zinc-600">
                            Per salvare servono ID account, chiave segreta e segreto webhook.
                        </p>
                    </template>
                </div>
                <p class="text-xs">
                    {{
                        store.status === 'unavailable'
                            ? 'Le modifiche saranno attive al prossimo avvio.'
                            : 'Al salvataggio si riavvierà soltanto questo negozio.'
                    }}
                    La disattivazione conserva dati e impostazioni.
                </p>
                <p v-if="remove.includes('central-catalog')" class="text-xs">
                    I prodotti e le immagini importati resteranno disponibili.
                </p>
                <Button
                    size="sm"
                    variant="text"
                    class="justify-self-start"
                    @click="showHistory ? (showHistory = false) : loadHistory()"
                    >{{ showHistory ? 'Nascondi storico' : 'Storico moduli' }}</Button
                >
                <div v-if="showHistory" class="grid max-h-56 gap-2 overflow-auto text-xs">
                    <p v-if="!history.length">Nessuna variazione registrata.</p>
                    <div v-for="row in history" :key="row.id" class="border-b border-zinc-100 pb-2">
                        <p class="text-zinc-500">
                            {{ new Date(row.at).toLocaleString('it-IT') }} ·
                            {{ row.actor ? 'Proprietario #' + row.actor : 'Configurazione iniziale' }}
                        </p>
                        <p v-if="row.added.length">Attivati · {{ names(row.added) }}</p>
                        <p v-if="row.removed.length">Disattivati · {{ names(row.removed) }}</p>
                        <p v-if="row.credentialsChanged">Credenziali Stripe salvate</p>
                    </div>
                    <Button v-if="more" size="sm" variant="text" @click="loadHistory(history[history.length - 1].id)"
                        >Precedenti</Button
                    >
                </div>
            </fieldset>
            <template v-else>
                <strong class="break-all text-red-800">Eliminazione definitiva di {{ store.domain }}</strong>
                <p>Verranno cancellati il database e i file privati. Le immagini condivise resteranno nel centrale.</p>
                <p v-if="store.removal" class="break-all">
                    {{
                        store.removal === 'none'
                            ? 'Eliminazione già avviata senza backup.'
                            : 'Backup già creato in SHOPS_ROOT/deleted-backups/' + store.removal
                    }}
                </p>
                <fieldset v-else class="grid gap-2" :disabled="busy">
                    <legend class="mb-2 font-semibold">Backup prima di eliminare</legend>
                    <label v-for="[value, title, description] in choices" :key="value" class="flex items-start gap-2">
                        <input
                            v-model="backup"
                            type="radio"
                            :name="'backup-' + store.reference"
                            :value="value"
                            class="mt-1"
                        />
                        <span><strong>{{ title }}</strong><span class="block text-xs">{{ description }}</span></span>
                    </label>
                </fieldset>
                <label class="grid gap-1 break-all"
                    >Digita {{ store.domain }} per confermare
                    <textarea
                        rows="1"
                        spellcheck="false"
                        autocapitalize="none"
                        v-model="confirmation"
                        required
                        autocomplete="off"
                        :disabled="busy"
                        class="min-w-0 rounded-lg border border-zinc-300 bg-white px-3 py-2"
                    />
                </label>
            </template>
            <label class="grid gap-1"
                >Password del proprietario centrale
                <input
                    v-model="password"
                    required
                    type="password"
                    autocomplete="current-password"
                    :disabled="busy"
                    class="min-w-0 rounded-lg border border-zinc-300 bg-white px-3 py-2"
            /></label>
            <p v-if="error" role="alert" class="text-red-700">{{ error }}</p>
            <div class="flex flex-wrap gap-2">
                <Button
                    v-if="action === 'modules'"
                    size="sm"
                    type="submit"
                    :disabled="busy || !keysReady || (!add.length && !remove.length && !needsKeys) || !password"
                    >{{ busy ? 'Salvataggio…' : 'Salva modifiche' }}</Button
                >
                <button
                    v-else
                    type="submit"
                    class="rounded-lg bg-red-700 px-3 py-2 text-xs font-semibold text-white disabled:opacity-50"
                    :disabled="busy || confirmation !== store.domain || !password"
                >
                    {{
                        busy
                            ? 'Operazione in corso…'
                            : store.removal
                              ? 'Completa eliminazione'
                              : backup === 'none'
                                ? 'Elimina senza backup'
                                : 'Crea backup ed elimina'
                    }}
                </button>
                <Button size="sm" variant="secondary" :disabled="busy" @click="close">Annulla</Button>
            </div>
        </form>
    </div>
</template>
