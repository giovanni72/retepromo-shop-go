<script setup lang="ts">
import FleetDirectory from '../../components/admin/FleetDirectory.vue';
import NetworkNodes, { type NodeInfo, type Move } from '../../components/admin/NetworkNodes.vue';
import Alert from '../../components/Alert.vue';
import { type Store, creationLabels, useShopProvisioning } from '../../composables/shopProvisioning';
import { Head } from '@inertiajs/vue3';
import PageHeader from '../../components/PageHeader.vue';
import { computed, nextTick, ref, watch } from 'vue';
import NetworkMediaSpace from '../../components/admin/NetworkMediaSpace.vue';
import NetworkBackup from '../../components/admin/NetworkBackup.vue';
import ShopContract from '../../components/admin/ShopContract.vue';
import StorefrontState from '../../components/admin/StorefrontState.vue';
import NetworkActivity from '../../components/admin/NetworkActivity.vue';
import ShopManagement from '../../components/admin/ShopManagement.vue';

import ShopDatabaseHistory from '../../components/admin/ShopDatabaseHistory.vue';
import Card from '../../components/Card.vue';
import Badge from '../../components/Badge.vue';
import Button from '../../components/Button.vue';
import FormCheckbox from '../../components/FormCheckbox.vue';
import Icon from '../../components/Icon.vue';
import { jsonRequest } from '../../types/requests';

const props = defineProps<{
    nodes: NodeInfo[];
    moves: Move[];
    fleet: boolean;
    stores: Store[];
    creations: { domain: string; state: 'failed' | 'queued' | 'running' | 'interrupted' }[];
    available: string[];
    labels: Record<string, string>;
    stripeAvailable: boolean;
    release: string;
    target: number;
    centralReady: boolean;
}>();
type Finding = { id: string; domain: string; step: string; issues: string[] };
const findings = ref<Finding[]>();
const inspecting = ref(false);
const inspectionError = ref(false);
async function inspectNetwork() {
    inspecting.value = true;
    inspectionError.value = false;
    findings.value = undefined;
    try {
        findings.value = await jsonRequest<Finding[]>('/admin/shops/integrity');
    } catch {
        inspectionError.value = true;
    } finally {
        inspecting.value = false;
    }
}
const stores = ref([...props.stores]);
watch(
    () => props.stores,
    (value) => {
        stores.value = [...value];
    },
);
const historyDomain = ref<string>();
const failed = computed(() => stores.value.filter((store) => store.database.failure).length);
const upgraded = computed(
    () => stores.value.filter((store) => !store.database.failure && store.database.added > 0).length,
);
const filter = ref<'all' | 'failed' | 'upgraded'>('all');
const tiles = computed(() => [
    {
        id: 'all' as const,
        icon: 'home' as const,
        label: 'Negozi',
        count: stores.value.length,
        surface: 'border-mare-600/20 from-mare-500/20 to-mare-500/5',
        chip: 'bg-mare-600',
    },
    {
        id: 'upgraded' as const,
        icon: 'refresh' as const,
        label: 'Aggiornati all’avvio',
        count: upgraded.value,
        surface: 'border-cielo-700/20 from-cielo-200 to-cielo-200/25',
        chip: 'bg-cielo-700',
    },
    {
        id: 'failed' as const,
        icon: 'warning' as const,
        label: 'Con errori',
        count: failed.value,
        surface: failed.value
            ? 'border-corallo-600/30 from-corallo-200 to-corallo-200/30'
            : 'border-zinc-200 from-white to-white',
        chip: failed.value ? 'bg-corallo-600' : 'bg-zinc-400',
    },
]);
const dueOnly = ref(false);
const due = (s: Store) => ['Scaduto', 'In scadenza'].includes(s.commercial);
const dueCount = computed(() => stores.value.filter(due).length);
watch(dueOnly, () => {
    page.value = 1;
});
const visible = computed(() =>
    stores.value
        .filter((s) => !dueOnly.value || due(s))
        .filter(({ database }) => {
            if (filter.value === 'failed') return !!database.failure;
            if (filter.value === 'upgraded') return !database.failure && database.added > 0;
            return true;
        }),
);
const page = ref(1);
const pages = computed(() => Math.max(1, Math.ceil(visible.value.length / 20)));
watch(filter, () => {
    page.value = 1;
});
watch(pages, (count) => {
    page.value = Math.min(count, page.value);
});
const currentStores = computed(() => visible.value.slice((page.value - 1) * 20, page.value * 20));
async function manageStore(reference: string) {
    historyDomain.value = undefined;
    dueOnly.value = false;
    filter.value = 'all';
    await nextTick();
    const index = visible.value.findIndex((store) => store.reference === reference);
    if (index < 0) return;
    page.value = Math.floor(index / 20) + 1;
    await nextTick();
    const article = document.getElementById('shop-' + reference);
    article?.focus({ preventScroll: true });
    article?.scrollIntoView({ block: 'start' });
}
const checking = ref('');
const checkError = ref('');
async function refresh(store: Store) {
    if (checking.value) return;
    checking.value = store.reference;
    checkError.value = '';
    try {
        const value = await jsonRequest<Store>('/admin/shops/health', 'post', { reference: store.reference });
        if (value.revision === store.revision) Object.assign(store, value);
    } catch {
        checkError.value = store.reference;
    } finally {
        checking.value = '';
    }
}
function checkedAt(value: string) {
    return new Date(value).toLocaleString('it-IT', { dateStyle: 'short', timeStyle: 'short', timeZone: 'Europe/Rome' });
}
const blank = () => ({
    node: 'auto',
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
const { progress, waitForStore } = useShopProvisioning();
const renew = ref<Store>();
const creating = ref(!props.fleet && !props.stores.length);
const formTitle = computed(() => {
    if (!renew.value) return 'Nuovo negozio';
    if (assistance.value) return assistance.value === 'open' ? 'Entra in assistenza' : 'Revoca assistenza';
    if (restarting.value) return 'Riavvia negozio';
    if (accessMode.value) return 'Accesso al pannello';
    return renew.value.status === 'assisted' ? 'Consegna al cliente' : 'Rigenera codice';
});
const accessMode = ref(false);
const replace = ref(false);
const actionLabel = computed(() => {
    if (assistance.value) return formTitle.value;
    if (restarting.value) return 'Riavvia negozio';
    if (accessMode.value) return replace.value ? 'Sostituisci e mostra credenziali' : 'Mostra credenziali';
    if (renew.value) return renew.value.status === 'assisted' ? 'Genera codice di consegna' : 'Rigenera codice';
    return form.value.assisted ? 'Crea e configura' : 'Crea negozio';
});
const busy = ref(false);
const assistance = ref<'open' | 'revoke'>();
const reason = ref('');
const supportNotice = ref('');
async function enterShop(store: Store) {
    const revoke = assistance.value === 'revoke';
    const tab = revoke ? null : window.open('about:blank', '_blank');
    if (!revoke && !tab) {
        error.value = 'Consenti le nuove schede per entrare in assistenza.';
        return;
    }
    if (tab) tab.opener = null;
    busy.value = true;
    error.value = '';
    try {
        const result = await jsonRequest<{ target: string }>('/admin/shops/support', 'post', {
            domain: store.domain,
            reference: store.reference,
            password: password.value,
            reason: reason.value,
            revoke,
        });
        if (tab && !tab.closed) tab.location.replace(result.target);
        choose();
        supportNotice.value = revoke
            ? 'Assistenza revocata su ' + store.domain
            : 'Assistenza autorizzata su ' + store.domain;
    } catch (e) {
        tab?.close();
        error.value = e instanceof Error ? e.message : 'Operazione non riuscita.';
    } finally {
        password.value = '';
        busy.value = false;
    }
}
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
    assistance.value = undefined;
    reason.value = '';
    supportNotice.value = '';
    restarting.value = restart;
    accessMode.value = access;
    replace.value = false;
    renew.value = shop;
    error.value = '';
    password.value = '';
    setup.value = undefined;
    creating.value = false;
    if (shop) reveal();
}
function create() {
    choose();
    creating.value = true;
    reveal();
}
function reveal() {
    void nextTick(() => {
        editor.value?.scrollIntoView({ block: 'center' });
        editor.value?.querySelector<HTMLInputElement>('input')?.focus({ preventScroll: true });
    });
}
async function submit() {
    if (busy.value) return;
    if (assistance.value && renew.value) return enterShop(renew.value);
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
            const ticket = await jsonRequest<
                { token: string } | { store: Store; code?: string; initialPassword?: string }
            >('/admin/shops', 'post', {
                ...form.value,
                password: password.value,
            });
            password.value = '';
            progress.value = 'Preparazione del negozio…';
            const result = 'token' in ticket ? await waitForStore(ticket.token) : ticket;
            if (result.store.nodeId === 'local') stores.value.unshift(result.store);
            filter.value = 'all';
            historyDomain.value = undefined;
            setup.value = {
                store: result.store,
                kind: result.initialPassword ? 'login' : 'setup',
                url: result.store.url + (result.initialPassword ? '/admin/login' : '/setup'),
                code: result.initialPassword || result.code || '',
            };
            form.value = blank();
            creating.value = false;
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
    <PageHeader
        title="Gestione negozi"
        description="Negozi della rete: creazione, accesso al pannello e codici di consegna."
    >
        <template #actions>
            <Button :disabled="inspecting" @click="inspectNetwork">{{
                inspecting ? 'Verifica in corso…' : 'Verifica integrità rete'
            }}</Button>
            <Button v-if="!creating" icon="plus" :disabled="busy" @click="create">Nuovo negozio</Button>
        </template>
    </PageHeader>
    <FleetDirectory v-if="fleet" :available="available" :nodes="nodes" :labels="labels" />
    <NetworkNodes :nodes="nodes" :moves="moves" :fleet="fleet" :local="stores.map((s) => s.domain)" />
    <NetworkActivity />
    <NetworkBackup :stores="stores" />
    <p v-if="supportNotice" role="status">{{ supportNotice }}</p>
    <Alert v-if="inspectionError" tone="error">Verifica non completata. Riprova tra poco.</Alert>
    <Card v-if="findings" title="Integrità rete" icon="list" class="text-sm">
        <p v-if="!findings.length">Nessuna anomalia rilevata.</p>
        <p v-else>
            Controlla le risorse segnalate anche negli altri registri del cluster. Nessuna risorsa è stata modificata.
        </p>
        <div v-for="row in findings" :key="row.id" class="border-t py-2 break-all">
            <strong>{{ row.domain }} {{ row.id }}</strong> {{ row.step }} · {{ row.issues.join(', ') }}
        </div>
    </Card>

    <div class="grid gap-4 sm:grid-cols-3 xl:grid-cols-[repeat(3,minmax(0,1fr))_minmax(0,1.6fr)]">
        <button
            v-for="item in tiles"
            :key="item.id"
            type="button"
            class="flex items-center gap-4 rounded-xl border bg-white bg-linear-to-br p-5 text-left shadow-xs transition-shadow hover:shadow-md focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-mare-600"
            :class="[item.surface, filter === item.id ? 'ring-2 ring-mare-600' : '']"
            :aria-pressed="filter === item.id"
            @click="
                filter = item.id;
                historyDomain = undefined;
            "
        >
            <span
                class="grid size-10 shrink-0 place-items-center rounded-xl text-white shadow-sm sm:max-lg:hidden"
                :class="item.chip"
            >
                <Icon :name="item.icon" />
            </span>
            <span class="min-w-0">
                <span class="block text-3xl font-semibold tracking-tight text-zinc-950">{{ item.count }}</span>
                <span class="text-sm text-zinc-700">{{ item.label }}</span>
            </span>
        </button>
        <section
            class="grid content-center gap-2 rounded-xl border border-sabbia-700/25 bg-white bg-linear-to-br from-sabbia-200 to-sabbia-200/25 p-5 text-sm shadow-xs sm:col-span-3 xl:col-span-1"
        >
            <div class="flex flex-wrap items-center justify-between gap-2">
                <h2 class="font-semibold text-zinc-900">Database</h2>
                <span
                    class="inline-flex items-center gap-1 text-xs font-semibold"
                    :class="centralReady ? 'text-green-800' : 'text-red-700'"
                >
                    <Icon :name="centralReady ? 'check' : 'warning'" size="sm" />
                    {{ centralReady ? 'Centrale aggiornato' : 'Verifica il database centrale' }}
                </span>
            </div>
            <p class="text-xs text-zinc-700">
                Versione {{ release }} · {{ target }} migrazioni previste. Il controllo si ripete a ogni avvio del
                servizio.
            </p>
            <Button v-if="historyDomain === undefined" variant="text" class="w-fit" @click="historyDomain = ''"
                >Storico aggiornamenti</Button
            >
        </section>
    </div>

    <NetworkMediaSpace v-if="stores.length" :stores="stores" @manage="manageStore" />
    <Alert v-if="failed" tone="error">
        I negozi con errori restano sospesi. Dopo la correzione, riavvia il servizio per riprovare.
    </Alert>
    <Alert v-if="removalNotice" tone="success"><span class="break-all">{{ removalNotice }}</span></Alert>

    <Card v-if="creating || renew" :title="formTitle" :icon="renew ? 'settings' : 'plus'" class="text-sm">
        <form ref="editor" class="scroll-mt-24" @submit.prevent="submit">
            <fieldset :disabled="busy" class="grid min-w-0 gap-6">
                <div v-if="!renew" class="grid items-start gap-6 lg:grid-cols-2 lg:gap-8">
                    <div class="grid gap-4">
                        <label class="grid gap-1.5 font-medium text-zinc-900" v-if="fleet"
                            >Server di destinazione<select v-model="form.node" class="form-field">
                                <option value="auto">Automatico</option>
                                <option
                                    v-for="n in nodes.filter((n) => n.online && n.status === 'active')"
                                    :key="n.id"
                                    :value="n.id"
                                >
                                    {{ n.name }}
                                </option>
                            </select></label
                        >
                        <label class="grid gap-1.5 font-medium text-zinc-900"
                            >Nome del negozio<input
                                v-model.trim="form.name"
                                required
                                maxlength="80"
                                class="form-field font-normal"
                        /></label>
                        <label class="grid gap-1.5 font-medium text-zinc-900"
                            >Dominio o sottodominio<input
                                v-model.trim="form.domain"
                                required
                                maxlength="253"
                                placeholder="negozio.esempio.it"
                                class="form-field font-normal"
                                autocapitalize="off"
                                aria-describedby="shop-domain-hint"
                            /><span id="shop-domain-hint" class="text-xs font-normal text-zinc-600"
                                >Configura DNS e HTTPS per il dominio. Link e codici vanno comunicati a mano.</span
                            ></label
                        >
                        <label class="grid gap-1.5 font-medium text-zinc-900"
                            >Email del proprietario<input
                                v-model.trim="form.email"
                                type="email"
                                required
                                maxlength="255"
                                class="form-field font-normal"
                        /></label>
                        <fieldset class="grid gap-2 rounded-xl border border-zinc-200 bg-zinc-50 p-4">
                            <legend class="sr-only">Moduli</legend>
                            <strong class="font-semibold text-zinc-900">Moduli aggiuntivi</strong>
                            <p class="text-xs text-zinc-600">
                                Senza moduli aggiuntivi resta disponibile la vendita ordinaria.
                            </p>
                            <label
                                v-for="id in available"
                                :key="id"
                                class="flex min-h-8 cursor-pointer items-center gap-2"
                                ><FormCheckbox v-model="form.modules" :value="id" />{{ labels[id] ?? id }}</label
                            >
                            <p v-if="stripeAvailable" class="text-xs text-zinc-600">
                                Puoi attivare Stripe dopo la creazione in Gestisci moduli.
                            </p>
                            <p v-if="!available.length && !stripeAvailable" class="text-zinc-600">
                                Nessun modulo assegnabile attivo nel centrale.
                            </p>
                        </fieldset>
                    </div>
                    <div class="grid gap-4">
                        <fieldset class="grid gap-2">
                            <legend class="mb-2 font-semibold text-zinc-900">Chi configura il negozio?</legend>
                            <label
                                v-for="option in [false, true]"
                                :key="String(option)"
                                class="flex cursor-pointer items-start gap-3 rounded-xl border p-4 transition-colors"
                                :class="
                                    form.assisted === option
                                        ? 'border-mare-600 bg-mare-500/10'
                                        : 'border-zinc-200 hover:bg-zinc-50'
                                "
                            >
                                <input
                                    v-model="form.assisted"
                                    type="radio"
                                    name="mode"
                                    :value="option"
                                    class="mt-1 accent-mare-600"
                                />
                                <span
                                    ><strong class="font-semibold text-zinc-900">{{
                                        option ? 'Noi per il cliente' : 'Il cliente'
                                    }}</strong
                                    ><span class="mt-1 block text-xs text-zinc-600">{{
                                        option
                                            ? 'Accedi al pannello e prepara il negozio. Consegna l’accesso quando è pronto.'
                                            : 'Consegna al cliente il link e il codice per il setup autonomo.'
                                    }}</span></span
                                >
                            </label>
                        </fieldset>
                        <div v-if="form.assisted" class="grid gap-4">
                            <label class="grid gap-1.5 font-medium text-zinc-900"
                                >Nome del proprietario<input
                                    v-model.trim="form.owner_name"
                                    required
                                    maxlength="255"
                                    class="form-field font-normal"
                            /></label>
                            <label class="grid gap-1.5 font-medium text-zinc-900"
                                >Lingua principale<select v-model="form.primary" class="form-field font-normal">
                                    <option value="it">Italiano</option>
                                    <option value="en">Inglese</option>
                                </select></label
                            >
                            <label class="flex cursor-pointer items-center gap-2"
                                ><FormCheckbox v-model="form.bilingual" /> Abilita anche
                                {{ form.primary === 'it' ? 'l’inglese' : 'l’italiano' }}</label
                            >
                            <label class="flex cursor-pointer items-center gap-2"
                                ><FormCheckbox v-model="form.demo" /> Carica il catalogo dimostrativo</label
                            >
                        </div>
                    </div>
                </div>
                <div v-else-if="assistance" class="grid gap-3">
                    <strong>{{ renew.domain }}</strong>
                    <label v-if="assistance === 'open'" class="grid gap-2"
                        >Motivo dell’intervento (senza dati riservati)
                        <input v-model.trim="reason" maxlength="240" required class="form-field" />
                        La sessione dura al massimo 45 minuti. Un nuovo accesso sostituisce il precedente.
                    </label>
                    <p v-else>
                        Alla prossima richiesta verranno bloccati il codice e la sessione di assistenza di questo
                        negozio.
                    </p>
                </div>
                <p v-else-if="restarting">
                    Conferma il riavvio di <strong>{{ renew.domain }}</strong>. Solo questo negozio sarà brevemente
                    indisponibile.
                </p>
                <div v-else-if="accessMode" class="grid gap-2">
                    <strong class="break-all">{{ renew.domain }}</strong>
                    <span class="break-all">{{ renew.email }}</span>
                    <Alert v-if="replace" tone="warning">
                        La password iniziale di questo negozio non è recuperabile. Conferma di nuovo per sostituirla. La
                        vecchia password smetterà di funzionare. Il codice di consegna resta valido.
                    </Alert>
                    <p v-else>Conferma la tua identità per vedere la password iniziale del negozio.</p>
                </div>
                <p v-else-if="renew.status === 'assisted'">
                    Genera un codice per <strong>{{ renew.email }}</strong> su <strong>{{ renew.domain }}</strong>.
                    Sostituirà eventuali codici precedenti. Quando il cliente imposta la password, il tuo accesso
                    iniziale termina.
                </p>
                <p v-else>Il codice precedente di <strong>{{ renew.domain }}</strong> smetterà di funzionare.</p>

                <div class="grid gap-4 border-t border-zinc-100 pt-5">
                    <p v-if="progress" role="status" class="text-mare-800">
                        {{ progress }} · Puoi lasciare la pagina e controllare l’esito in Negozi.
                    </p>
                    <Alert v-if="error" tone="error">{{ error }}</Alert>
                    <div class="flex flex-wrap items-end gap-3">
                        <label class="grid w-full gap-1.5 font-medium text-zinc-900 sm:w-80"
                            >La tua password di amministratore<input
                                v-model="password"
                                type="password"
                                required
                                autocomplete="current-password"
                                class="form-field font-normal"
                        /></label>
                        <Button type="submit">{{ busy ? 'Attendi…' : actionLabel }}</Button>
                        <Button v-if="fleet || renew || stores.length" variant="secondary" @click="choose()"
                            >Annulla</Button
                        >
                    </div>
                </div>
            </fieldset>
        </form>
    </Card>

    <Card v-if="setup" :title="titles[setup.kind]" icon="login" class="text-sm">
        <div
            ref="resultBox"
            tabindex="-1"
            class="grid min-w-0 scroll-mt-24 gap-3 break-words outline-none"
            role="status"
        >
            <strong>{{ setup.store.name }} · {{ setup.store.domain }}</strong>
            <p v-if="setup.kind === 'handover'">
                Comunica al cliente il link e il codice monouso tramite un canale riservato. Ha 30 minuti per scegliere
                la sua password. Potrà poi accedere da {{ setup.store.url }}/admin/login.
            </p>
            <p v-else-if="setup.kind === 'setup'">
                Consegna al proprietario il link e il codice monouso. Il codice vale un’ora.
            </p>
            <dl class="grid gap-4 rounded-xl border border-mare-600/20 bg-mare-500/10 p-4 sm:grid-cols-2">
                <div class="min-w-0">
                    <dt class="text-xs text-zinc-700">
                        {{ setup.kind === 'login' ? 'Email di accesso' : 'Email del proprietario' }}
                    </dt>
                    <dd class="mt-1 font-semibold break-all select-all">{{ setup.store.email }}</dd>
                </div>
                <div class="min-w-0">
                    <dt class="text-xs text-zinc-700">
                        {{ setup.kind === 'login' ? 'Password iniziale' : 'Codice monouso' }}
                    </dt>
                    <dd class="mt-1">
                        <code class="text-base font-semibold break-all select-all">{{ setup.code }}</code>
                    </dd>
                </div>
            </dl>
            <p v-if="setup.kind === 'login'" class="text-xs text-zinc-600">
                La password si nasconde dopo un minuto. Le nuove credenziali iniziali scadono dopo 24 ore o quando il
                cliente sceglie la propria password.
            </p>
            <a
                :href="setup.url"
                target="_blank"
                rel="noreferrer"
                class="w-fit font-semibold break-all text-mare-800 underline"
                >{{ setup.kind === 'login' ? 'Apri pannello di amministrazione ↗' : setup.url }}</a
            >
            <Button variant="secondary" class="w-fit" @click="setup = undefined">Nascondi</Button>
        </div>
    </Card>

    <Card v-if="creations?.length" title="Creazioni recenti" icon="list" class="text-sm">
        <template #actions>
            <a href="/admin/shops" class="font-semibold whitespace-nowrap text-mare-800 hover:underline"
                >Aggiorna elenco</a
            >
        </template>
        <ul class="divide-y divide-zinc-100">
            <li
                v-for="(creation, i) in creations"
                :key="i"
                class="flex flex-wrap items-center justify-between gap-2 py-2"
            >
                <strong class="break-all">{{ creation.domain }}</strong>
                <span :class="['failed', 'interrupted'].includes(creation.state) ? 'text-red-700' : 'text-zinc-700'">{{
                    creationLabels[creation.state]
                }}</span>
            </li>
        </ul>
    </Card>

    <ShopDatabaseHistory
        v-if="historyDomain !== undefined"
        :initial-domain="historyDomain"
        :domains="stores.map((store) => store.domain)"
        class="text-sm"
        @close="historyDomain = undefined"
    />
    <section v-else class="grid gap-4 text-sm" aria-labelledby="shops-title">
        <label class="flex items-center gap-2"
            ><FormCheckbox v-model="dueOnly" />Solo contratti scaduti o in scadenza entro 30 giorni ({{
                dueCount
            }})</label
        >
        <h2 id="shops-title" class="text-base font-semibold text-zinc-900">
            {{ fleet ? 'Negozi sul nodo locale' : 'Negozi creati' }}
            <span class="font-normal text-zinc-600">({{ visible.length }})</span>
        </h2>
        <p v-if="stores.length && !visible.length" class="surface-frame p-6 text-center text-zinc-600">
            Nessun negozio con questo filtro.
        </p>
        <p v-if="!stores.length" class="surface-frame p-6 text-center text-zinc-600">
            Crea il primo negozio per assegnargli un dominio e un database indipendente.
        </p>
        <nav v-if="pages > 1" class="flex items-center gap-3" aria-label="Pagine dei negozi">
            <Button size="sm" :disabled="page === 1" @click="page--">Precedente</Button> {{ page }} / {{ pages }}
            <Button size="sm" :disabled="page === pages" @click="page++">Successiva</Button>
        </nav>
        <article
            v-for="store in currentStores"
            :key="store.reference"
            :id="'shop-' + store.reference"
            tabindex="-1"
            class="surface-frame scroll-mt-24 overflow-hidden"
        >
            <header class="flex flex-wrap items-center gap-x-4 gap-y-3 p-5">
                <span
                    aria-hidden="true"
                    class="grid size-11 shrink-0 place-items-center rounded-xl bg-mare-600 text-lg font-semibold text-white"
                    >{{ [...store.name][0]?.toUpperCase() }}</span
                >
                <div class="min-w-0 grow">
                    <h3 class="text-base font-semibold break-words text-zinc-950">{{ store.name }}</h3>
                    <a
                        :href="store.url"
                        target="_blank"
                        rel="noreferrer"
                        class="inline-flex items-center gap-1 break-all text-mare-800 hover:underline"
                        >{{ store.domain }} <Icon name="external" size="sm"
                    /></a>
                    <p class="text-xs text-zinc-600">
                        {{ nodes.find((n) => n.id === store.nodeId)?.name ?? store.nodeId }}
                    </p>
                </div>
                <Button
                    v-if="!store.removal && (store.status === 'active' || store.status === 'assisted')"
                    icon="external"
                    size="sm"
                    :disabled="busy"
                    :aria-label="'Entra in assistenza in ' + store.name + ' (nuova scheda)'"
                    @click="
                        choose(store);
                        assistance = 'open';
                    "
                    >Entra in assistenza</Button
                >
                <Button
                    v-if="!store.removal && (store.status === 'active' || store.status === 'assisted')"
                    size="sm"
                    variant="secondary"
                    :disabled="busy"
                    @click="
                        choose(store);
                        assistance = 'revoke';
                    "
                    >Revoca assistenza</Button
                >
                <Badge
                    dot
                    :variant="
                        store.removal || store.status === 'setup' || store.status === 'assisted'
                            ? 'sabbia'
                            : store.status === 'active'
                              ? 'primary'
                              : 'secondary'
                    "
                    >{{ store.removal ? 'Eliminazione in sospeso' : statuses[store.status] }}</Badge
                >
            </header>
            <dl
                class="grid gap-x-6 gap-y-5 border-y border-zinc-100 bg-zinc-50/70 px-5 py-4 sm:grid-cols-2 xl:grid-cols-4"
            >
                <div class="min-w-0">
                    <dt class="text-xs text-zinc-600">Proprietario</dt>
                    <dd class="mt-1 font-medium break-all text-zinc-900">{{ store.email }}</dd>
                </div>
                <div class="min-w-0">
                    <dt class="text-xs text-zinc-600">Moduli</dt>
                    <dd class="mt-1 flex flex-wrap gap-1.5">
                        <Badge v-for="id in store.modules" :key="id" variant="cielo">{{ labels[id] ?? id }}</Badge>
                        <span v-if="!store.modules.length" class="text-zinc-700">Solo funzioni base</span>
                    </dd>
                </div>
                <div v-if="!store.removal && ['active', 'assisted'].includes(store.status)" class="min-w-0">
                    <dt class="text-xs text-zinc-600">Invio email</dt>
                    <dd class="mt-1 grid justify-items-start gap-1">
                        <span class="font-medium" :class="store.smtpReady ? 'text-green-800' : 'text-amber-800'">{{
                            !store.healthAt ? 'In verifica' : store.smtpReady ? 'SMTP configurato' : 'Da configurare'
                        }}</span>
                        <span class="text-xs text-zinc-600">{{
                            !store.healthAt
                                ? 'Verifica i servizi prima della consegna.'
                                : store.smtpReady
                                  ? 'Prima della consegna verifica l’invio.'
                                  : 'Prima della consegna attiva SMTP e invia una prova.'
                        }}</span>
                        <a
                            :href="store.url + '/admin/settings/email'"
                            target="_blank"
                            rel="noreferrer"
                            class="text-xs font-semibold text-mare-800 hover:underline"
                            >Impostazioni email ↗</a
                        >
                    </dd>
                </div>
                <div v-if="!store.removal" class="min-w-0">
                    <dt class="text-xs text-zinc-600">Database</dt>
                    <dd class="mt-1 grid justify-items-start gap-1">
                        <span class="font-medium" :class="store.database.failure ? 'text-red-700' : 'text-green-800'">{{
                            store.database.failure
                                ? 'Verifica richiesta'
                                : store.database.added
                                  ? 'Aggiornato all’avvio'
                                  : 'In linea'
                        }}</span>
                        <span class="text-xs text-zinc-600">
                            <template v-if="!store.database.failure || store.database.applied"
                                >{{ store.database.applied }}/{{ target }} migrazioni<template
                                    v-if="store.database.added"
                                >
                                    (+{{ store.database.added }})</template
                                >
                                · </template
                            ><time :datetime="store.database.checkedAt">{{ checkedAt(store.database.checkedAt) }}</time>
                        </span>
                        <button
                            type="button"
                            class="text-xs font-semibold text-mare-800 hover:underline"
                            :aria-label="'Storico di ' + store.domain"
                            @click="historyDomain = store.domain"
                        >
                            Storico
                        </button>
                    </dd>
                </div>
                <div
                    v-if="!store.removal && (store.database.failure || store.database.next || store.database.backup)"
                    class="grid gap-1 text-xs sm:col-span-full"
                >
                    <p v-if="store.database.failure" class="text-red-700">{{ store.database.failure }}</p>
                    <p v-if="store.database.next" class="break-all">Da applicare · {{ store.database.next }}</p>
                    <p v-if="store.database.backup" class="break-all text-zinc-600">
                        Backup verificato · {{ store.database.backup }}
                    </p>
                </div>
            </dl>
            <div v-if="store.status !== 'unavailable'" class="flex flex-wrap items-center gap-2 px-5 pb-3 text-xs">
                <Button size="sm" variant="secondary" :disabled="!!checking" @click="refresh(store)"
                    >Verifica servizi</Button
                >
                <span v-if="checkError === store.reference" role="alert">Verifica non riuscita</span>
                <span v-else>{{
                    store.healthAt ? 'Ultima verifica · ' + checkedAt(store.healthAt) : 'Prima verifica in attesa'
                }}</span>
            </div>
            <ShopContract
                v-if="!store.removal"
                :key="store.reference + store.contract.version"
                :store="store"
                :labels="labels"
                :plans="stores.map((s) => s.contract.plan).filter(Boolean)"
            />
            <StorefrontState
                v-if="!store.removal"
                :key="store.storefront"
                :store="store"
                @changed="store.storefront = $event"
            />
            <ShopManagement
                class="px-5 py-4"
                :store="store"
                :available="stripeAvailable ? [...available, 'stripe'] : available"
                :labels="labels"
                @assigned="Object.assign(store, $event)"
                @removed="removed(store, $event)"
            >
                <template v-if="store.status === 'setup' || store.status === 'assisted'">
                    <Button v-if="store.status === 'assisted'" size="sm" :disabled="busy" @click="choose(store, true)"
                        >Mostra credenziali</Button
                    >
                    <Button variant="secondary" size="sm" :disabled="busy" @click="choose(store)">{{
                        store.status === 'assisted' ? 'Consegna al cliente' : 'Rigenera codice'
                    }}</Button>
                </template>
                <Button
                    v-if="!store.removal"
                    variant="secondary"
                    size="sm"
                    :disabled="busy"
                    @click="choose(store, false, true)"
                    >Riavvia negozio</Button
                >
            </ShopManagement>
        </article>
    </section>
</template>
