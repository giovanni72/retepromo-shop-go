<script setup lang="ts">
import Icon from '../../components/Icon.vue';
import { buttonBase, buttonClasses } from '../../components/buttonStyles';
import NetworkNodes, { type NodeInfo, type Move } from '../../components/admin/NetworkNodes.vue';
import Alert from '../../components/Alert.vue';
import { type Store, creationLabels, useShopProvisioning } from '../../composables/shopProvisioning';
import { useFleetDirectory } from '../../composables/fleetDirectory';
import {
    backupOutcome,
    nodeIssues,
    readShopsUrl,
    shopEntries,
    shopsUrl,
    type ShopTab,
} from '../../composables/shopNetwork';
import { Head, usePage } from '@inertiajs/vue3';
import PageHeader from '../../components/PageHeader.vue';
import { computed, nextTick, ref, toRef, watch } from 'vue';
import NetworkMediaSpace from '../../components/admin/NetworkMediaSpace.vue';
import NetworkBackup from '../../components/admin/NetworkBackup.vue';
import NetworkActivity from '../../components/admin/NetworkActivity.vue';
import BackupReports from '../../components/admin/BackupReports.vue';
import ShopOverview from '../../components/admin/ShopOverview.vue';
import ShopList from '../../components/admin/ShopList.vue';
import LocalShopDetail, { type ShopAction } from '../../components/admin/LocalShopDetail.vue';
import RemoteShopDetail from '../../components/admin/RemoteShopDetail.vue';
import ShopDatabaseHistory from '../../components/admin/ShopDatabaseHistory.vue';
import Tabs, { type TabItem } from '../../components/Tabs.vue';
import Card from '../../components/Card.vue';
import Button from '../../components/Button.vue';
import FormCheckbox from '../../components/FormCheckbox.vue';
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
    paypalAvailable: boolean;
    release: string;
    target: number;
    centralReady: boolean;
}>();
const assignableModules = computed(() => [
    ...props.available,
    ...(props.stripeAvailable ? ['stripe'] : []),
    ...(props.paypalAvailable ? ['payment-paypal'] : []),
]);
type Finding = { id: string; domain: string; step: string; issues: string[] };
const findings = ref<Finding[]>();
const inspecting = ref(false);
const inspectionError = ref(false);
async function inspectNetwork() {
    tab.value = 'panoramica';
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
const failed = computed(() => stores.value.filter((store) => store.database.failure).length);
const fleetEnabled = toRef(props, 'fleet');
const {
    rows,
    error: directoryError,
    busy: directoryBusy,
    load: loadDirectory,
} = useFleetDirectory(fleetEnabled, toRef(props, 'nodes'));
const entries = computed(() => shopEntries(stores.value, props.fleet ? rows.value : []));
const nodeName = (id: string) =>
    (props.nodes ?? []).find((n) => n.id === id)?.name ?? (id === 'local' ? 'Nodo locale' : id);

const initial = readShopsUrl(usePage().url);
const tab = ref<ShopTab>(initial.tab);
const selected = ref(initial.shop);
const section = ref(initial.section);
const listFilter = ref('');
const visited = ref(new Set<ShopTab>([initial.tab]));
const centralHistory = ref(false);
watch(tab, (value) => visited.value.add(value));
watch([tab, selected, section], () => {
    const url = shopsUrl(window.location.pathname, { tab: tab.value, shop: selected.value, section: section.value });
    if (url !== window.location.pathname + window.location.search)
        window.history.replaceState(window.history.state, '', url);
});
const current = computed(() => (selected.value ? entries.value.find((e) => e.domain === selected.value) : undefined));
const tabs = computed<TabItem[]>(() => {
    const nodes = props.nodes ?? [];
    const overviewErrors =
        !props.centralReady ||
        entries.value.some((entry) => entry.tone === 'error') ||
        nodes.some((node) => nodeIssues(node).some((issue) => issue.tone === 'error'));
    return [
        { id: 'panoramica', label: 'Panoramica', icon: 'dashboard', indicator: overviewErrors ? 'error' : undefined },
        { id: 'negozi', label: 'Negozi', icon: 'home', count: entries.value.length },
        {
            id: 'infrastruttura',
            label: 'Infrastruttura',
            icon: 'layers',
            indicator: nodes.some((node) => !node.online || node.alerts.length) ? 'error' : undefined,
        },
        { id: 'spazio', label: 'Spazio media', icon: 'image', disabled: !stores.value.length },
        {
            id: 'backup',
            label: 'Backup',
            icon: 'refresh',
            indicator: nodes.some((node) => (node.backups ?? []).some((b) => backupOutcome(b) === 'error'))
                ? 'error'
                : undefined,
        },
        { id: 'attivita', label: 'Attività', icon: 'list' },
    ];
});
async function open(domain: string) {
    if (creating.value || (renew.value && renew.value.domain !== domain)) choose();
    tab.value = 'negozi';
    if (selected.value !== domain) section.value = 'generale';
    selected.value = domain;
    await nextTick();
    const reference = current.value?.local?.reference ?? current.value?.remote?.reference;
    const article = reference ? document.getElementById('shop-' + reference) : null;
    article?.focus({ preventScroll: true });
    article?.scrollIntoView({ block: 'start' });
}
function back() {
    if (renew.value) choose();
    selected.value = '';
    section.value = 'generale';
}
function showList(filter: string) {
    listFilter.value = filter;
    selected.value = '';
    tab.value = 'negozi';
}
function manageStore(reference: string) {
    const store = stores.value.find((item) => item.reference === reference);
    if (store) void open(store.domain);
}
function act(store: Store, action: ShopAction) {
    if (action === 'credentials') return choose(store, true);
    if (action === 'restart') return choose(store, false, true);
    choose(store);
    if (action === 'assist-open') assistance.value = 'open';
    if (action === 'assist-revoke') assistance.value = 'revoke';
}
const operationTarget = computed(() => {
    const reference = renew.value?.reference ?? setup.value?.store.reference;
    return !creating.value && reference && current.value?.local?.reference === reference ? reference : '';
});
function showHistory() {
    centralHistory.value = true;
    tab.value = 'attivita';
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
const sendInvite = ref(true);
const invitationNotice = ref('');
const noticeBox = ref<HTMLElement>();
watch(selected, (_, previous) => {
    if (previous) invitationNotice.value = '';
});
const invitationRevision = ref(0);
const creating = ref(!props.fleet && !props.stores.length);
if (creating.value) tab.value = 'negozi';
const formTitle = computed(() => {
    if (!renew.value) return 'Nuovo negozio';
    if (assistance.value) return assistance.value === 'open' ? 'Entra in assistenza' : 'Revoca assistenza';
    if (restarting.value) return 'Riavvia negozio';
    if (accessMode.value) return 'Accesso al pannello';
    return renew.value.status === 'assisted' ? 'Consegna al cliente' : 'Invito alla configurazione';
});
const accessMode = ref(false);
const replace = ref(false);
const actionLabel = computed(() => {
    if (assistance.value) return formTitle.value;
    if (restarting.value) return 'Riavvia negozio';
    if (accessMode.value) return replace.value ? 'Sostituisci e mostra credenziali' : 'Mostra credenziali';
    if (renew.value && sendInvite.value) return 'Invia email';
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
    if (selected.value === store.domain) selected.value = '';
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
    sendInvite.value = true;
    invitationNotice.value = '';
    renew.value = shop;
    error.value = '';
    password.value = '';
    setup.value = undefined;
    creating.value = false;
    if (shop) reveal();
}
function create() {
    choose();
    tab.value = 'negozi';
    selected.value = '';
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
            const result = await jsonRequest<{ code: string; invitation?: string }>(
                handover ? '/admin/shops/handovers' : '/admin/shops/setup-codes',
                'post',
                {
                    sendInvite: sendInvite.value,
                    domain: current.domain,
                    reference: current.reference,
                    password: password.value,
                },
            );
            if (result.invitation) {
                invitationNotice.value = result.invitation;
                invitationRevision.value++;
            } else
                setup.value = {
                    store: current,
                    kind: handover ? 'handover' : 'setup',
                    url: current.url + (handover ? '/admin/reset' : '/setup'),
                    code: result.code,
                };
            renew.value = undefined;
        } else {
            const ticket = await jsonRequest<
                { token: string } | { store: Store; invitation?: string; code?: string; initialPassword?: string }
            >('/admin/shops', 'post', {
                ...form.value,
                sendInvite: sendInvite.value && !form.value.assisted,
                password: password.value,
            });
            password.value = '';
            progress.value = 'Preparazione del negozio…';
            const result = 'token' in ticket ? await waitForStore(ticket.token) : ticket;
            if (result.store.nodeId === 'local') stores.value.unshift(result.store);
            else void loadDirectory();
            if (result.invitation) {
                invitationNotice.value = 'Negozio creato. ' + result.invitation;
                invitationRevision.value++;
            } else
                setup.value = {
                    store: result.store,
                    kind: result.initialPassword ? 'login' : 'setup',
                    url: result.store.url + (result.initialPassword ? '/admin/login' : '/setup'),
                    code: result.initialPassword || result.code || '',
                };
            form.value = blank();
            creating.value = false;
            await open(result.store.domain);
        }
        await nextTick();
        noticeBox.value?.focus();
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
        description="Negozi della rete, infrastruttura, spazio, backup e attività del servizio."
    >
        <template #actions>
            <a
                href="/admin/shops/guide"
                target="_blank"
                rel="noopener noreferrer"
                :class="[buttonBase, buttonClasses('secondary', 'md', false, true)]"
            >
                <Icon name="book-open" /> Guida SaaS <span aria-hidden="true">↗</span>
                <span class="sr-only">(si apre in una nuova finestra)</span>
            </a>
            <Button variant="secondary" :disabled="inspecting" @click="inspectNetwork">{{
                inspecting ? 'Verifica in corso…' : 'Verifica integrità rete'
            }}</Button>
            <Button v-if="!creating" icon="plus" :disabled="busy" @click="create">Nuovo negozio</Button>
        </template>
    </PageHeader>

    <Tabs v-model="tab" label="Sezioni della gestione negozi" :items="tabs">
        <template #panel-panoramica>
            <div class="grid gap-5">
                <Alert v-if="inspectionError" tone="error">Verifica non completata. Riprova tra poco.</Alert>
                <ShopOverview
                    :entries="entries"
                    :nodes="nodes ?? []"
                    :creations="creations ?? []"
                    :central-ready="centralReady"
                    :release="release"
                    :target="target"
                    :findings="findings"
                    @open="open"
                    @filter="showList"
                    @tab="tab = $event"
                    @history="showHistory"
                />
            </div>
        </template>

        <template #panel-negozi>
            <div class="grid gap-5">
                <p
                    ref="noticeBox"
                    v-if="invitationNotice && selected"
                    role="status"
                    tabindex="-1"
                    class="surface-frame px-4 py-3 text-sm"
                >
                    {{ invitationNotice }}
                </p>
                <p v-if="supportNotice" role="status" class="surface-frame px-4 py-3 text-sm text-green-800">
                    {{ supportNotice }}
                </p>
                <Alert v-if="removalNotice" tone="success"><span class="break-all">{{ removalNotice }}</span></Alert>
                <Teleport defer :to="'#shop-operation-' + operationTarget" :disabled="!operationTarget">
                    <Card
                        v-if="creating || renew"
                        :title="formTitle"
                        :icon="renew ? 'settings' : 'plus'"
                        class="text-sm"
                    >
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
                                                >Configura DNS e HTTPS per il dominio. Link e codici vanno comunicati a
                                                mano.</span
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
                                                v-for="id in assignableModules"
                                                :key="id"
                                                class="flex min-h-8 cursor-pointer items-center gap-2"
                                                ><FormCheckbox v-model="form.modules" :value="id" />{{
                                                    labels[id] ?? id
                                                }}</label
                                            >
                                            <p
                                                v-if="
                                                    form.modules.includes('stripe') ||
                                                    form.modules.includes('payment-paypal')
                                                "
                                                class="text-xs text-zinc-600"
                                            >
                                                Dopo la creazione, configura le credenziali del negozio per ricevere i
                                                pagamenti.
                                            </p>
                                            <p v-if="!assignableModules.length" class="text-zinc-600">
                                                Nessun modulo assegnabile attivo nel centrale.
                                            </p>
                                        </fieldset>
                                    </div>
                                    <div class="grid gap-4">
                                        <fieldset class="grid gap-2">
                                            <legend class="mb-2 font-semibold text-zinc-900">
                                                Chi configura il negozio?
                                            </legend>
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
                                                            : 'Il cliente riceve un invito o un codice per il setup autonomo.'
                                                    }}</span></span
                                                >
                                            </label>
                                        </fieldset>
                                        <label v-if="!form.assisted" class="flex items-start gap-2"
                                            ><input
                                                v-model="sendInvite"
                                                type="checkbox"
                                                class="mt-1 accent-mare-600"
                                            /><span
                                                >Invia l’email di configurazione appena il negozio è pronto
                                                <span class="block text-xs text-zinc-600"
                                                    >{{ form.email }} · Link monouso valido 24 ore</span
                                                ></span
                                            ></label
                                        >
                                        <div v-if="form.assisted" class="grid gap-4">
                                            <label class="grid gap-1.5 font-medium text-zinc-900"
                                                >Nome del proprietario<input
                                                    v-model.trim="form.owner_name"
                                                    required
                                                    maxlength="255"
                                                    class="form-field font-normal"
                                            /></label>
                                            <label class="grid gap-1.5 font-medium text-zinc-900"
                                                >Lingua principale<select
                                                    v-model="form.primary"
                                                    class="form-field font-normal"
                                                >
                                                    <option value="it">Italiano</option>
                                                    <option value="en">Inglese</option>
                                                </select></label
                                            >
                                            <label class="flex cursor-pointer items-center gap-2"
                                                ><FormCheckbox v-model="form.bilingual" /> Abilita anche
                                                {{ form.primary === 'it' ? 'l’inglese' : 'l’italiano' }}</label
                                            >
                                            <label class="flex cursor-pointer items-center gap-2"
                                                ><FormCheckbox v-model="form.demo" /> Carica il catalogo
                                                dimostrativo</label
                                            >
                                        </div>
                                    </div>
                                </div>
                                <div v-else-if="assistance" class="grid gap-3">
                                    <strong>{{ renew.domain }}</strong>
                                    <label v-if="assistance === 'open'" class="grid gap-2"
                                        >Motivo dell’intervento (senza dati riservati)
                                        <input v-model.trim="reason" maxlength="240" required class="form-field" />
                                        La sessione dura al massimo 45 minuti. Un nuovo accesso sostituisce il
                                        precedente.
                                    </label>
                                    <p v-else>
                                        Alla prossima richiesta verranno bloccati il codice e la sessione di assistenza
                                        di questo negozio.
                                    </p>
                                </div>
                                <p v-else-if="restarting">
                                    Conferma il riavvio di <strong>{{ renew.domain }}</strong>. Solo questo negozio sarà
                                    brevemente indisponibile.
                                </p>
                                <div v-else-if="accessMode" class="grid gap-2">
                                    <strong class="break-all">{{ renew.domain }}</strong>
                                    <span class="break-all">{{ renew.email }}</span>
                                    <Alert v-if="replace" tone="warning">
                                        La password iniziale di questo negozio non è recuperabile. Conferma di nuovo per
                                        sostituirla. La vecchia password smetterà di funzionare. Il codice di consegna
                                        resta valido.
                                    </Alert>
                                    <p v-else>Conferma la tua identità per vedere la password iniziale del negozio.</p>
                                </div>
                                <p v-else-if="sendInvite">
                                    Invia a <strong>{{ renew.email }}</strong> il link per
                                    {{
                                        renew.status === 'assisted'
                                            ? 'impostare la password'
                                            : 'configurare il negozio'
                                    }}. Il link vale 24 ore e sostituisce il codice precedente.
                                </p>
                                <p v-else-if="renew.status === 'assisted'">
                                    Genera un codice per <strong>{{ renew.email }}</strong> su
                                    <strong>{{ renew.domain }}</strong>. Sostituirà eventuali codici precedenti. Quando
                                    il cliente imposta la password, il tuo accesso iniziale termina.
                                </p>
                                <p v-else>
                                    Il codice precedente di <strong>{{ renew.domain }}</strong> smetterà di funzionare.
                                </p>

                                <label
                                    v-if="renew && !assistance && !accessMode && !restarting"
                                    class="flex items-center gap-2"
                                    ><input type="checkbox" v-model="sendInvite" class="accent-mare-600" />Invia al
                                    cliente l’email di
                                    {{ renew.status === 'assisted' ? 'consegna' : 'configurazione' }}</label
                                >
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
                                        <Button
                                            v-if="fleet || renew || stores.length"
                                            variant="secondary"
                                            @click="choose()"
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
                                Comunica al cliente il link e il codice monouso tramite un canale riservato. Ha 30
                                minuti per scegliere la sua password. Potrà poi accedere da
                                {{ setup.store.url }}/admin/login.
                            </p>
                            <p v-else-if="setup.kind === 'setup'">
                                Consegna al proprietario il link e il codice monouso. Il codice vale un’ora.
                            </p>
                            <dl
                                class="grid gap-4 rounded-xl border border-mare-600/20 bg-mare-500/10 p-4 sm:grid-cols-2"
                            >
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
                                        <code class="text-base font-semibold break-all select-all">{{
                                            setup.code
                                        }}</code>
                                    </dd>
                                </div>
                            </dl>
                            <p v-if="setup.kind === 'login'" class="text-xs text-zinc-600">
                                La password si nasconde dopo un minuto. Le nuove credenziali iniziali scadono dopo 24
                                ore o quando il cliente sceglie la propria password.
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
                </Teleport>

                <template v-if="selected">
                    <LocalShopDetail
                        :invitation-revision="invitationRevision"
                        v-if="current?.local"
                        v-model:section="section"
                        :store="current.local"
                        :node-name="nodeName(current.node)"
                        :labels="labels"
                        :available="assignableModules"
                        :plans="stores.map((s) => s.contract.plan).filter(Boolean)"
                        :target="target"
                        :busy="busy"
                        :checking="checking"
                        :check-error="checkError"
                        :domains="stores.map((store) => store.domain)"
                        @back="back"
                        @action="act(current.local, $event)"
                        @refresh="refresh(current.local)"
                        @removed="removed(current.local, $event)"
                        @assigned="Object.assign(current.local, $event)"
                    />
                    <RemoteShopDetail
                        v-else-if="current?.remote"
                        :row="current.remote"
                        :node-name="nodeName(current.node)"
                        :labels="labels"
                        :available="assignableModules"
                        @back="back"
                        @changed="loadDirectory"
                    />
                    <div v-else class="surface-frame grid justify-items-start gap-3 p-6 text-sm">
                        <p class="text-zinc-700">
                            {{
                                directoryBusy
                                    ? 'Caricamento del negozio…'
                                    : 'Negozio non trovato. Potrebbe essere stato eliminato o trasferito.'
                            }}
                        </p>
                        <Button size="sm" variant="secondary" icon="arrow-left" @click="back">Tutti i negozi</Button>
                    </div>
                </template>
                <template v-else-if="!creating">
                    <Alert v-if="failed" tone="error">
                        I negozi con errori restano sospesi. Dopo la correzione, riavvia il servizio per riprovare.
                    </Alert>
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
                                <span
                                    :class="
                                        ['failed', 'interrupted'].includes(creation.state)
                                            ? 'text-red-700'
                                            : 'text-zinc-700'
                                    "
                                    >{{ creationLabels[creation.state] }}</span
                                >
                            </li>
                        </ul>
                    </Card>

                    <ShopList
                        v-model:filter="listFilter"
                        :entries="entries"
                        :nodes="nodes ?? []"
                        :fleet="fleet"
                        :loading="directoryBusy"
                        :error="directoryError"
                        :labels="labels"
                        @open="open"
                        @reload="loadDirectory"
                    />
                </template>
            </div>
        </template>

        <template #panel-infrastruttura>
            <NetworkNodes
                :nodes="nodes ?? []"
                :moves="moves ?? []"
                :fleet="fleet"
                :local="stores.map((s) => s.domain)"
            />
        </template>

        <template #panel-spazio>
            <NetworkMediaSpace v-if="visited.has('spazio') && stores.length" :stores="stores" @manage="manageStore" />
        </template>

        <template #panel-backup>
            <div v-if="visited.has('backup')" class="grid gap-5">
                <NetworkBackup :stores="stores" />
                <BackupReports :nodes="nodes ?? []" :fleet="fleet" :moves="moves ?? []" />
            </div>
        </template>

        <template #panel-attivita>
            <div v-if="visited.has('attivita')" class="grid gap-5">
                <NetworkActivity />
                <ShopDatabaseHistory
                    v-if="centralHistory"
                    initial-domain=""
                    :domains="stores.map((store) => store.domain)"
                    @close="centralHistory = false"
                />
                <Button v-else variant="secondary" class="w-fit" @click="centralHistory = true"
                    >Storico aggiornamenti database</Button
                >
            </div>
        </template>
    </Tabs>
</template>
