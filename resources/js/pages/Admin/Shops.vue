<script setup lang="ts">
import { Head, setLayoutProps } from '@inertiajs/vue3';
import { computed, nextTick, onUnmounted, ref, watch } from 'vue';
import ShopManagement from '../../components/admin/ShopManagement.vue';

import ShopDatabaseHistory from '../../components/admin/ShopDatabaseHistory.vue';
import Card from '../../components/Card.vue';
import Button from '../../components/Button.vue';
import { jsonRequest } from '../../types/requests';

type Store = {
    smtpReady: boolean;
    revision: number;
    stripeConfigured: boolean;
    stripeUnavailable?: boolean;
    stripePackageBlocked?: boolean;
    reference: string;
    removal?: string;
    status: 'setup' | 'assisted' | 'active' | 'unavailable';
    domain: string;
    url: string;
    name: string;
    email: string;
    modules: string[];
    database: {
        checkedAt: string;
        applied: number;
        added: number;
        failure?: string;
        next?: string;
        backup?: string;
    };
};
const props = defineProps<{
    stores: Store[];
    creations: { domain: string; state: 'failed' | 'queued' | 'running' | 'interrupted' }[];
    available: string[];
    stripeAvailable: boolean;
    release: string;
    target: number;
    centralReady: boolean;
}>();
setLayoutProps({ title: 'Gestione negozi' });
const stores = ref([...props.stores]);
const historyDomain = ref<string>();
const failed = computed(() => stores.value.filter((store) => store.database.failure).length);
const upgraded = computed(
    () => stores.value.filter((store) => !store.database.failure && store.database.added > 0).length,
);
const filter = ref<'all' | 'failed' | 'upgraded'>('all');
const visible = computed(() =>
    stores.value.filter(({ database }) => {
        if (filter.value === 'failed') return !!database.failure;
        if (filter.value === 'upgraded') return !database.failure && database.added > 0;
        return true;
    }),
);
function checkedAt(value: string) {
    return new Date(value).toLocaleString('it-IT', { dateStyle: 'short', timeStyle: 'short', timeZone: 'Europe/Rome' });
}
const labels: Record<string, string> = {
    stripe: 'Stripe',
    'central-catalog': 'Catalogo centrale',
    'koala-import': 'Importazione Koala',
    'product-configurator': 'Configuratore prodotti',
};
const blank = () => ({
    name: '',
    domain: '',
    email: '',
    modules: [] as string[],
    assisted: false,
    owner_name: '',
    primary: 'it',
    bilingual: false,
    demo: false,
});
const form = ref(blank());
const password = ref('');
const restarting = ref(false);
const progress = ref('');
const abort = new AbortController();
onUnmounted(() => abort.abort());
const creationLabels = {
    queued: 'In coda',
    running: 'Creazione in corso',
    failed: 'Creazione non riuscita',
    interrupted: 'Creazione interrotta. Verifica le risorse prima di riprovare.',
};
type Provision = {
    state: keyof typeof creationLabels | 'completed';
    store?: Store;
    code?: string;
    initialPassword?: string;
};
async function waitForStore(token: string) {
    while (!abort.signal.aborted) {
        const res = await jsonRequest<Provision>('/admin/shops/progress', 'post', { token }, abort.signal);
        if (res.state === 'completed') {
            if (!res.store || !(res.code || res.initialPassword))
                throw new Error('Negozio creato. Aggiorna l’elenco per recuperare l’accesso.');
            return { ...res, store: res.store, code: res.initialPassword || res.code || '' };
        }
        if (res.state === 'failed' || res.state === 'interrupted') throw new Error(creationLabels[res.state]);
        progress.value = creationLabels[res.state];
        await new Promise((resolve) => setTimeout(resolve, 1500));
    }
    throw new Error('Verifica interrotta.');
}
const renew = ref<Store>();
const accessMode = ref(false);
const replace = ref(false);
const actionLabel = computed(() => {
    if (restarting.value) return 'Riavvia negozio';
    if (accessMode.value) return replace.value ? 'Sostituisci e mostra credenziali' : 'Mostra credenziali';
    if (renew.value) return renew.value.status === 'assisted' ? 'Genera codice di consegna' : 'Rigenera codice';
    return form.value.assisted ? 'Crea e configura' : 'Crea negozio';
});
const busy = ref(false);
const error = ref('');
const setup = ref<{ store: Store; url: string; code: string; kind: 'setup' | 'login' | 'handover' }>();
const editor = ref<HTMLFormElement>();
const resultBox = ref<HTMLElement>();
const statuses = {
    setup: 'Da configurare',
    assisted: 'Da consegnare',
    active: 'Configurato',
    unavailable: 'Non disponibile',
};
const titles = {
    setup: 'Configurazione del cliente',
    login: 'Accesso per il setup assistito',
    handover: 'Consegna al cliente',
};
watch(setup, (value, _, onCleanup) => {
    if (value?.kind !== 'login') return;
    const timer = setTimeout(() => {
        setup.value = undefined;
    }, 60000);
    onCleanup(() => clearTimeout(timer));
});
const removalNotice = ref('');
function removed(store: Store, backup: string) {
    stores.value = stores.value.filter((item) => item.reference !== store.reference);
    if (setup.value?.store.reference === store.reference) setup.value = undefined;
    if (renew.value?.reference === store.reference) {
        renew.value = undefined;
        accessMode.value = false;
        password.value = '';
        replace.value = false;
    }
    removalNotice.value =
        store.domain +
        ' eliminato. ' +
        (backup ? 'Backup salvato sul server in SHOPS_ROOT/' + backup : 'Nessun backup creato.');
}
function choose(shop?: Store, access = false, restart = false) {
    restarting.value = restart;
    accessMode.value = access;
    replace.value = false;
    renew.value = shop;
    error.value = '';
    password.value = '';
    setup.value = undefined;
    void nextTick(() => editor.value?.scrollIntoView({ block: 'start' }));
}
async function submit() {
    if (busy.value) return;
    busy.value = true;
    error.value = '';
    setup.value = undefined;
    try {
        const current = renew.value;
        if (current && restarting.value) {
            await jsonRequest('/admin/shops/restarts', 'post', {
                domain: current.domain,
                reference: current.reference,
                password: password.value,
            });
            window.location.reload();
            return;
        }
        if (current && accessMode.value) {
            const result = await jsonRequest<{ needsReplacement: true } | { email: string; initialPassword: string }>(
                '/admin/shops/setup-access',
                'post',
                {
                    domain: current.domain,
                    reference: current.reference,
                    password: password.value,
                    replace: replace.value,
                },
            );
            if ('needsReplacement' in result) {
                replace.value = true;
                return;
            }
            setup.value = {
                store: { ...current, email: result.email },
                kind: 'login',
                url: current.url + '/admin/login',
                code: result.initialPassword,
            };
            renew.value = undefined;
            accessMode.value = false;
            replace.value = false;
        } else if (current) {
            const handover = current.status === 'assisted';
            const result = await jsonRequest<{ code: string }>(
                handover ? '/admin/shops/handovers' : '/admin/shops/setup-codes',
                'post',
                {
                    domain: current.domain,
                    reference: current.reference,
                    password: password.value,
                },
            );
            setup.value = {
                store: current,
                kind: handover ? 'handover' : 'setup',
                url: current.url + (handover ? '/admin/reset' : '/setup'),
                code: result.code,
            };
            renew.value = undefined;
        } else {
            const ticket = await jsonRequest<{ token: string }>('/admin/shops', 'post', {
                ...form.value,
                password: password.value,
            });
            password.value = '';
            progress.value = 'Preparazione del negozio…';
            const result = await waitForStore(ticket.token);
            stores.value.unshift(result.store);
            filter.value = 'all';
            historyDomain.value = undefined;
            setup.value = {
                store: result.store,
                kind: result.initialPassword ? 'login' : 'setup',
                url: result.store.url + (result.initialPassword ? '/admin/login' : '/setup'),
                code: result.initialPassword ?? result.code,
            };
            form.value = blank();
        }
        await nextTick();
        resultBox.value?.focus();
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Operazione non riuscita.';
    } finally {
        progress.value = '';
        password.value = '';
        busy.value = false;
    }
}
</script>
<template>
    <Head title="Gestione negozi" />
    <div class="grid items-start gap-5 text-sm xl:grid-cols-[minmax(20rem,26rem)_1fr]">
        <Card
            :title="
                restarting
                    ? 'Riavvia negozio'
                    : accessMode
                      ? 'Accesso al pannello'
                      : renew?.status === 'assisted'
                        ? 'Consegna al cliente'
                        : renew
                          ? 'Rigenera codice'
                          : 'Nuovo negozio'
            "
        >
            <form ref="editor" class="grid scroll-mt-24 gap-4" @submit.prevent="submit">
                <fieldset :disabled="busy" class="grid min-w-0 gap-4">
                    <template v-if="!renew">
                        <label
                            >Nome del negozio<input
                                v-model.trim="form.name"
                                required
                                maxlength="80"
                                class="form-field mt-1"
                        /></label>
                        <label
                            >Dominio o sottodominio<input
                                v-model.trim="form.domain"
                                required
                                maxlength="253"
                                placeholder="negozio.esempio.it"
                                class="form-field mt-1"
                                autocapitalize="off"
                        /></label>
                        <label
                            >Email del proprietario<input
                                v-model.trim="form.email"
                                type="email"
                                required
                                maxlength="255"
                                class="form-field mt-1"
                        /></label>
                        <fieldset class="grid gap-2">
                            <legend class="mb-2 font-semibold">Chi configura il negozio?</legend>
                            <label
                                v-for="option in [false, true]"
                                :key="String(option)"
                                class="flex cursor-pointer items-start gap-3 rounded-lg border p-3"
                                :class="form.assisted === option ? 'border-mare-600 bg-mare-50' : 'border-zinc-200'"
                            >
                                <input
                                    v-model="form.assisted"
                                    type="radio"
                                    name="mode"
                                    :value="option"
                                    class="mt-1 accent-mare-700"
                                />
                                <span
                                    ><strong>{{ option ? 'Noi per il cliente' : 'Il cliente' }}</strong
                                    ><span class="mt-1 block text-xs text-zinc-600">{{
                                        option
                                            ? 'Accedi al pannello e prepara il negozio. Consegna l’accesso quando è pronto.'
                                            : 'Consegna al cliente il link e il codice per il setup autonomo.'
                                    }}</span></span
                                >
                            </label>
                        </fieldset>
                        <div v-if="form.assisted" class="grid gap-3">
                            <label
                                >Nome del proprietario<input
                                    v-model.trim="form.owner_name"
                                    required
                                    maxlength="255"
                                    class="form-field mt-1"
                            /></label>
                            <label
                                >Lingua principale<select v-model="form.primary" class="form-field mt-1">
                                    <option value="it">Italiano</option>
                                    <option value="en">Inglese</option>
                                </select></label
                            >
                            <label
                                ><input v-model="form.bilingual" type="checkbox" /> Abilita anche
                                {{ form.primary === 'it' ? 'l’inglese' : 'l’italiano' }}</label
                            >
                            <label><input v-model="form.demo" type="checkbox" /> Carica il catalogo dimostrativo</label>
                        </div>
                        <fieldset class="grid gap-2 rounded-lg bg-zinc-50 p-4">
                            <legend class="sr-only">Moduli</legend>
                            <strong>Moduli aggiuntivi</strong>
                            <p class="text-zinc-600">Senza moduli aggiuntivi resta disponibile la vendita ordinaria.</p>
                            <label v-for="id in available" :key="id" class="flex items-center gap-2"
                                ><input v-model="form.modules" type="checkbox" :value="id" />{{
                                    labels[id] ?? id
                                }}</label
                            >
                            <p v-if="stripeAvailable" class="text-xs">
                                Puoi attivare Stripe dopo la creazione in Gestisci moduli.
                            </p>
                            <p v-if="!available.length && !stripeAvailable">
                                Nessun modulo assegnabile attivo nel centrale.
                            </p>
                        </fieldset>
                        <p class="text-xs text-zinc-600">
                            Configura DNS e HTTPS per il dominio. Link e codici vanno comunicati a mano.
                        </p>
                    </template>
                    <p v-else-if="restarting">
                        Conferma il riavvio di <strong>{{ renew.domain }}</strong>. Solo questo negozio sarà brevemente
                        indisponibile.
                    </p>
                    <div v-else-if="accessMode" class="grid gap-2">
                        <strong class="break-all">{{ renew.domain }}</strong>
                        <span class="break-all">{{ renew.email }}</span>
                        <p v-if="replace" role="alert" class="rounded-lg bg-amber-50 p-3 text-amber-900">
                            La password iniziale di questo negozio non è recuperabile. Conferma di nuovo per
                            sostituirla. La vecchia password smetterà di funzionare. Il codice di consegna resta valido.
                        </p>
                        <p v-else>Conferma la tua identità per vedere la password iniziale del negozio.</p>
                    </div>
                    <p v-else-if="renew.status === 'assisted'">
                        Genera un codice per <strong>{{ renew.email }}</strong> su <strong>{{ renew.domain }}</strong>.
                        Sostituirà eventuali codici precedenti. Quando il cliente imposta la password, il tuo accesso
                        iniziale termina.
                    </p>
                    <p v-else>Il codice precedente di <strong>{{ renew.domain }}</strong> smetterà di funzionare.</p>
                    <label
                        >La tua password di amministratore<input
                            v-model="password"
                            type="password"
                            required
                            autocomplete="current-password"
                            class="form-field mt-1"
                    /></label>
                    <p v-if="progress" role="status" class="text-mare-800">
                        {{ progress }} · Puoi lasciare la pagina e controllare l’esito in Negozi.
                    </p>
                    <p v-if="error" role="alert" class="text-red-700">{{ error }}</p>
                    <div class="flex flex-wrap gap-2">
                        <Button type="submit">{{ busy ? 'Attendi…' : actionLabel }}</Button>
                        <Button v-if="renew" variant="secondary" @click="choose()">Annulla</Button>
                    </div>
                </fieldset>
            </form>
        </Card>
        <div class="grid min-w-0 gap-5">
            <Card v-if="creations?.length" title="Creazioni recenti">
                <p v-for="(creation, i) in creations" :key="i" class="break-all">
                    {{ creation.domain }} · {{ creationLabels[creation.state] }}
                </p>
                <a href="/admin/shops" class="text-mare-800 underline">Aggiorna elenco</a>
            </Card>
            <Card v-if="setup" :title="titles[setup.kind]">
                <div
                    ref="resultBox"
                    tabindex="-1"
                    class="grid min-w-0 scroll-mt-24 gap-3 break-words outline-none"
                    role="status"
                >
                    <strong>{{ setup.store.name }} · {{ setup.store.domain }}</strong>
                    <div v-if="setup.kind === 'login'" class="grid gap-2">
                        <span class="text-xs text-zinc-600">Email di accesso</span>
                        <strong class="select-all break-all">{{ setup.store.email }}</strong>
                        <span class="text-xs text-zinc-600">Password iniziale</span>
                        <code class="select-all rounded-lg bg-zinc-100 p-3 break-all">{{ setup.code }}</code>
                        <p class="text-xs text-zinc-600">
                            La password si nasconde dopo un minuto. Le nuove credenziali iniziali scadono dopo 24 ore o
                            quando il cliente sceglie la propria password.
                        </p>
                    </div>
                    <p v-else-if="setup.kind === 'handover'">
                        Comunica al cliente il link e il codice monouso tramite un canale riservato. Ha 30 minuti per
                        scegliere la sua password. Potrà poi accedere da {{ setup.store.url }}/admin/login.
                    </p>
                    <p v-else>Consegna al proprietario il link e il codice monouso. Il codice vale un’ora.</p>
                    <strong v-if="setup.kind !== 'login'" class="break-all">{{ setup.store.email }}</strong>
                    <a
                        :href="setup.url"
                        target="_blank"
                        rel="noreferrer"
                        class="break-all font-semibold text-mare-800 underline"
                        >{{ setup.kind === 'login' ? 'Apri pannello di amministrazione ↗' : setup.url }}</a
                    >
                    <code v-if="setup.kind !== 'login'" class="select-all rounded-lg bg-zinc-100 p-3 break-all">{{
                        setup.code
                    }}</code>
                    <Button variant="secondary" class="w-fit" @click="setup = undefined">Nascondi</Button>
                </div>
            </Card>
            <Card title="Aggiornamento database">
                <template #actions><span class="text-xs text-zinc-600">{{ release }}</span></template>
                <div class="flex flex-wrap items-center justify-between gap-2 text-xs">
                    <span :class="centralReady ? 'text-green-800' : 'text-red-700'">{{
                        centralReady ? 'Centrale aggiornato' : 'Verifica il database centrale'
                    }}</span>
                    <span class="text-zinc-600">{{ target }} migrazioni previste per database</span>
                </div>
                <div class="grid grid-cols-3 gap-2">
                    <button
                        v-for="item in [
                            { id: 'all', label: 'Negozi', count: stores.length },
                            { id: 'upgraded', label: 'Aggiornati all’avvio', count: upgraded },
                            { id: 'failed', label: 'Con errori', count: failed },
                        ] as const"
                        :key="item.id"
                        type="button"
                        class="rounded-lg border p-2 text-left sm:p-3"
                        :class="filter === item.id ? 'border-mare-600 bg-mare-50' : 'border-zinc-200 hover:bg-zinc-50'"
                        :aria-pressed="filter === item.id"
                        @click="
                            filter = item.id;
                            historyDomain = undefined;
                        "
                    >
                        <span
                            class="block text-xl font-semibold tabular-nums"
                            :class="item.id === 'failed' && failed ? 'text-red-700' : 'text-zinc-900'"
                            >{{ item.count }}</span
                        >
                        <span class="text-xs">{{ item.label }}</span>
                    </button>
                </div>
                <p class="text-xs text-zinc-600">
                    Database già in linea o appena creati · {{ stores.length - upgraded - failed }}. Il controllo si
                    ripete a ogni avvio del servizio.
                </p>
                <p v-if="failed" class="text-xs text-red-700">
                    I negozi con errori restano sospesi. Dopo la correzione, riavvia il servizio per riprovare.
                </p>
                <Button v-if="historyDomain === undefined" variant="secondary" class="w-fit" @click="historyDomain = ''"
                    >Storico aggiornamenti</Button
                >
            </Card>
            <ShopDatabaseHistory
                v-if="historyDomain !== undefined"
                :initial-domain="historyDomain"
                :domains="stores.map((store) => store.domain)"
                @close="historyDomain = undefined"
            />
            <Card v-else :title="'Negozi creati (' + visible.length + ')'">
                <p v-if="removalNotice" role="status" class="break-all text-green-800">{{ removalNotice }}</p>
                <p v-if="stores.length && !visible.length" class="text-zinc-600">Nessun negozio con questo filtro.</p>
                <p v-if="!stores.length" class="text-zinc-600">
                    Crea il primo negozio per assegnargli un dominio e un database indipendente.
                </p>
                <article
                    v-for="store in visible"
                    :key="store.reference"
                    class="flex flex-wrap items-center justify-between gap-3 border-b border-zinc-100 pb-4 last:border-0 last:pb-0"
                >
                    <div class="grid min-w-0 gap-1 break-words">
                        <strong>{{ store.name }}</strong>
                        <span
                            class="text-xs font-medium"
                            :class="store.status === 'active' ? 'text-green-700' : 'text-amber-800'"
                            >{{ store.removal ? 'Eliminazione in sospeso' : statuses[store.status] }}</span
                        >
                        <a
                            :href="store.url"
                            target="_blank"
                            rel="noreferrer"
                            class="break-all text-mare-800 underline"
                            >{{ store.domain }}</a
                        >
                        <span class="break-all">{{ store.email }}</span>
                        <span class="text-xs text-zinc-500">{{
                            store.modules.map((id) => labels[id] ?? id).join(' · ') || 'Solo funzioni base'
                        }}</span>
                    </div>
                    <div v-if="store.status === 'setup' || store.status === 'assisted'" class="flex flex-wrap gap-2">
                        <Button
                            v-if="store.status === 'assisted'"
                            size="sm"
                            :disabled="busy"
                            @click="choose(store, true)"
                            >Mostra credenziali</Button
                        >
                        <Button variant="secondary" size="sm" :disabled="busy" @click="choose(store)">{{
                            store.status === 'assisted' ? 'Consegna al cliente' : 'Rigenera codice'
                        }}</Button>
                    </div>
                    <Button
                        v-if="!store.removal"
                        variant="secondary"
                        size="sm"
                        :disabled="busy"
                        @click="choose(store, false, true)"
                        >Riavvia negozio</Button
                    >
                    <p
                        v-if="!store.removal && ['active', 'assisted'].includes(store.status)"
                        class="w-full text-xs"
                        :class="store.smtpReady ? 'text-zinc-600' : 'text-amber-800'"
                    >
                        {{
                            store.smtpReady
                                ? 'SMTP configurato. Prima della consegna verifica l’invio.'
                                : 'Invio email da configurare. Prima della consegna attiva SMTP e invia una prova.'
                        }}
                        <a
                            :href="store.url + '/admin/settings/email'"
                            target="_blank"
                            rel="noreferrer"
                            class="underline"
                            >Impostazioni email ↗</a
                        >
                    </p>
                    <ShopManagement
                        :store="store"
                        :available="stripeAvailable ? [...available, 'stripe'] : available"
                        :labels="labels"
                        @assigned="Object.assign(store, $event)"
                        @removed="removed(store, $event)"
                    />
                    <div
                        v-if="!store.removal"
                        class="grid w-full min-w-0 gap-1 rounded-lg bg-zinc-50 px-3 py-2 text-xs"
                    >
                        <div class="flex flex-wrap items-center justify-between gap-1">
                            <span
                                class="font-medium"
                                :class="store.database.failure ? 'text-red-700' : 'text-green-800'"
                            >
                                {{
                                    store.database.failure
                                        ? 'Verifica richiesta'
                                        : store.database.added
                                          ? 'Aggiornato all’avvio'
                                          : 'In linea'
                                }}
                                <span v-if="!store.database.failure || store.database.applied">
                                    · {{ store.database.applied }}/{{ target }} migrazioni</span
                                >
                                <span v-if="store.database.added"> (+{{ store.database.added }})</span>
                            </span>
                            <div class="flex items-center gap-2">
                                <time class="text-zinc-500" :datetime="store.database.checkedAt">{{
                                    checkedAt(store.database.checkedAt)
                                }}</time
                                ><Button
                                    variant="text"
                                    size="sm"
                                    :aria-label="'Storico di ' + store.domain"
                                    @click="historyDomain = store.domain"
                                    >Storico</Button
                                >
                            </div>
                        </div>
                        <p v-if="store.database.failure" class="text-red-700">{{ store.database.failure }}</p>
                        <p v-if="store.database.next" class="break-all">Da applicare · {{ store.database.next }}</p>
                        <p v-if="store.database.backup" class="break-all text-zinc-600">
                            Backup verificato · {{ store.database.backup }}
                        </p>
                    </div>
                </article>
            </Card>
        </div>
    </div>
</template>
