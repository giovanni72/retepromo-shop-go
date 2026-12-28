<script setup lang="ts">
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';

import ShopOffer from '../../components/admin/ShopOffer.vue';
import Icon from '../../components/Icon.vue';
import { buttonBase, buttonClasses } from '../../components/buttonStyles';
import NetworkNodes, { type NodeInfo, type Move } from '../../components/admin/NetworkNodes.vue';
import Alert from '../../components/Alert.vue';
import { type Store, creationLabels, useShopProvisioning } from '../../composables/shopProvisioning';
import { useFleetDirectory } from '../../composables/fleetDirectory';
import {
    backupOutcome,
    filterEntries,
    latestBackup,
    nodeIssues,
    readShopsUrl,
    shopEntries,
    shopsUrl,
    storeIssues,
    type ShopTab,
    type ShopView,
} from '../../composables/shopNetwork';
import { Head, usePage } from '@inertiajs/vue3';
import { computed, nextTick, ref, toRef, watch } from 'vue';
import NetworkMediaSpace from '../../components/admin/NetworkMediaSpace.vue';
import StorageAccounts from '../../components/admin/StorageAccounts.vue';
import StoragePolicy, { type Policy } from '../../components/admin/StoragePolicy.vue';
import NetworkBackup from '../../components/admin/NetworkBackup.vue';
import NetworkActivity from '../../components/admin/NetworkActivity.vue';
import BackupReports from '../../components/admin/BackupReports.vue';
import ShopOverview from '../../components/admin/ShopOverview.vue';
import ShopTree from '../../components/admin/ShopTree.vue';
import ShopConsoleLog from '../../components/admin/ShopConsoleLog.vue';
import LocalShopDetail, { type ShopAction } from '../../components/admin/LocalShopDetail.vue';
import RemoteShopDetail from '../../components/admin/RemoteShopDetail.vue';
import ShopDatabaseHistory from '../../components/admin/ShopDatabaseHistory.vue';
import Card from '../../components/Card.vue';
import Button from '../../components/Button.vue';
import FormCheckbox from '../../components/FormCheckbox.vue';
import { logLine } from '../../composables/shopConsole';
import { jsonRequest } from '../../types/requests';

const tr = useInterfaceLanguage(messagesIT);
const props = defineProps<{
    backupPolicy: Policy;
    policyInvalid: boolean;
    nodeCandidates: Record<string, string>;
    storageRecipient?: string;
    storageRecipientInvalid?: boolean;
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
    show('panoramica');
    inspecting.value = true;
    inspectionError.value = false;
    findings.value = undefined;
    try {
        findings.value = await jsonRequest<Finding[]>('/admin/shops/integrity');
        const count = findings.value.length;
        logLine(
            count ? 'error' : 'ok',
            'integrità rete: ' + (count ? count + ' anomalie' : tr('nessuna anomalia', 'no anomalies')),
        );
    } catch {
        inspectionError.value = true;
        logLine('error', tr('integrità rete: verifica non completata', 'network integrity: check not completed'));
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
const fleetEnabled = toRef(props, 'fleet');
const {
    rows,
    error: directoryError,
    busy: directoryBusy,
    load: loadDirectory,
} = useFleetDirectory(fleetEnabled, toRef(props, 'nodes'));
const entries = computed(() => shopEntries(stores.value, props.fleet ? rows.value : []));
const nodeName = (id: string) =>
    (props.nodes ?? []).find((n) => n.id === id)?.name ?? (id === 'local' ? tr('Nodo locale', 'Local node') : id);

const initial = readShopsUrl(usePage().url);
const tab = ref<ShopTab>(initial.tab);
const selected = ref(initial.shop);
const section = ref(initial.section);
const node = ref(initial.node);
const listFilter = ref('');
const search = ref('');
const visible = computed(() => filterEntries(entries.value, listFilter.value, search.value, props.labels));
const infrastructure = ref<InstanceType<typeof NetworkNodes>>();
const backupTab = ref('storage');
const backupTabs = [
    ['storage', 'Storage Box'],
    ['policy', tr('Strategia globale', 'Global policy')],
    ['restore', tr('Backup e ripristino', 'Backup and restore')],
    ['monitor', tr('Monitoraggio', 'Monitoring')],
] as const;
const backupReference = ref<string>();
const visited = ref(new Set<ShopTab>([initial.tab]));
const centralHistory = ref(false);
watch(tab, (value) => visited.value.add(value));
watch([tab, selected, section, node], () => {
    const url = shopsUrl(window.location.pathname, {
        tab: view.value,
        shop: selected.value,
        section: section.value,
        node: node.value,
    });
    if (url !== window.location.pathname + window.location.search)
        window.history.replaceState(window.history.state, '', url);
});
const current = computed(() => (selected.value ? entries.value.find((e) => e.domain === selected.value) : undefined));
const view = computed<ShopTab>(() =>
    tab.value === 'negozi' && !selected.value && !creating.value ? 'panoramica' : tab.value,
);
const failures = computed(() => entries.value.filter((entry) => entry.tone === 'error').length);
const warnings = computed(() => entries.value.filter((entry) => entry.tone === 'warning').length);
const online = computed(() => (props.nodes ?? []).filter((item) => item.online).length);
const views = computed<ShopView[]>(() => {
    const nodes = props.nodes ?? [];
    return [
        { id: 'panoramica', label: tr('Overview'), error: !props.centralReady },
        { id: 'infrastruttura', label: tr('All nodes'), error: nodes.some((item) => !item.online) },
        { id: 'spazio', label: tr('Media storage'), disabled: !stores.value.length },
        {
            id: 'backup',
            label: 'Backup',
            error: nodes.some((item) => (item.backups ?? []).some((b) => backupOutcome(b) === 'error')),
        },
        { id: 'attivita', label: tr('Activity') },
    ];
});
function show(next: ShopTab, id = '') {
    if (creating.value || renew.value) choose();
    selected.value = '';
    section.value = 'generale';
    node.value = id;
    tab.value = next;
}
async function transfer(id: string, domain: string) {
    show('infrastruttura', id);
    await nextTick();
    infrastructure.value?.transfer(id, domain);
}
const movable = (domain: string) =>
    props.fleet && !(props.moves ?? []).some((move) => move.domain === domain && move.step !== 'done');
function backup(store: Store) {
    show('backup');
    backupTab.value = 'restore';
    backupReference.value = store.reference;
}
const backupOf = (id: string, domain: string) =>
    latestBackup((props.nodes ?? []).find((item) => item.id === id)?.backups ?? [], domain);
function openFirst() {
    const first = visible.value[0];
    if (search.value.trim() && first) void open(first.domain);
}
async function open(domain: string) {
    if (creating.value || (renew.value && renew.value.domain !== domain)) choose();
    tab.value = 'negozi';
    node.value = '';
    if (selected.value !== domain) section.value = 'generale';
    selected.value = domain;
    await nextTick();
    const reference = current.value?.local?.reference ?? current.value?.remote?.reference;
    const article = reference ? document.getElementById('shop-' + reference) : null;
    article?.focus({ preventScroll: true });
    article?.scrollIntoView({ block: 'start' });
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
    show('attivita');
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
        const problem = storeIssues(store).find((issue) => issue.tone !== 'info');
        logLine(
            problem ? 'error' : 'ok',
            store.domain + ': ' + (problem?.text ?? tr('servizi verificati', 'services checked')),
        );
    } catch {
        checkError.value = store.reference;
        logLine('error', store.domain + ': ' + tr('verifica non riuscita', 'check failed'));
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
const proposal = ref<InstanceType<typeof ShopOffer>>();
const planned = ref(false);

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
    if (!renew.value) return tr('New store');
    if (assistance.value) return assistance.value === 'open' ? tr('Get in assistance') : tr('Revoca assistance');
    if (restarting.value) return tr('Restart shop');
    if (accessMode.value) return tr('Access to the panel');
    return renew.value.status === 'assisted' ? tr('Delivery to customer') : tr('Invitation to configuration');
});
const accessMode = ref(false);
const replace = ref(false);
const actionLabel = computed(() => {
    if (assistance.value) return formTitle.value;
    if (restarting.value) return tr('Restart shop');
    if (accessMode.value) return replace.value ? tr('Replace and show credentials') : tr('Show Credentials');
    if (renew.value && sendInvite.value) return tr('Send email [2]');
    if (renew.value) return renew.value.status === 'assisted' ? tr('Generate delivery code') : tr('Regenerate code');
    return form.value.assisted ? tr('Create and configure') : tr('Create store');
});
const busy = ref(false);
const assistance = ref<'open' | 'revoke'>();
const reason = ref('');
const supportNotice = ref('');
async function enterShop(store: Store) {
    const revoke = assistance.value === 'revoke';
    const tab = revoke ? null : window.open('about:blank', '_blank');
    if (!revoke && !tab) {
        error.value = tr('Allow new tabs to get into assistance.');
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
            ? tr('Assistenza revocata su', 'Support access revoked on') + ' ' + store.domain
            : tr('Assistenza autorizzata su', 'Support access granted on') + ' ' + store.domain;
        logLine('ok', store.domain + ': assistenza ' + (revoke ? 'revocata' : 'autorizzata'));
    } catch (e) {
        tab?.close();
        error.value = e instanceof Error ? e.message : tr('The operation failed.');
        logLine('error', formTitle.value + ': ' + error.value);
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
    setup: tr('Configurazione del cliente', 'Customer setup'),
    login: tr('Accesso per il setup assistito', 'Access for assisted setup'),
    handover: tr('Consegna al cliente', 'Handover to customer'),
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
        ' ' +
        tr('eliminato.', 'deleted.') +
        ' ' +
        (backup
            ? tr('Backup salvato sul server in SHOPS_ROOT/', 'Backup saved on the server in SHOPS_ROOT/') + backup
            : tr('No backup created.'));
    logLine('ok', removalNotice.value);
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
    planned.value = false;
    choose();
    tab.value = 'negozi';
    selected.value = '';
    node.value = '';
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
            logLine('ok', current.domain + ': riavvio eseguito');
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
                logLine('info', current.domain + ': ' + result.invitation);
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
                offer: proposal.value?.confirmed(),
                modules: planned.value ? [] : form.value.modules,
                sendInvite: sendInvite.value && !form.value.assisted,
                password: password.value,
            });
            password.value = '';
            progress.value = tr('Preparazione del negozio…', 'Preparing the store…');
            const result = 'token' in ticket ? await waitForStore(ticket.token) : ticket;
            if (result.store.nodeId === 'local') stores.value.unshift(result.store);
            else void loadDirectory();
            if (result.invitation) {
                invitationNotice.value = tr('Negozio creato.', 'Store created.') + ' ' + result.invitation;
                invitationRevision.value++;
            } else
                setup.value = {
                    store: result.store,
                    kind: result.initialPassword ? 'login' : 'setup',
                    url: result.store.url + (result.initialPassword ? '/admin/login' : '/setup'),
                    code: result.initialPassword || result.code || '',
                };
            logLine('ok', result.store.domain + ': ' + tr('negozio creato', 'store created'));
            form.value = blank();
            creating.value = false;
            await open(result.store.domain);
        }
        await nextTick();
        noticeBox.value?.focus();
        resultBox.value?.focus();
    } catch (e) {
        error.value = e instanceof Error ? e.message : tr('The operation failed.');
        logLine('error', formTitle.value + ': ' + error.value);
    } finally {
        progress.value = '';
        password.value = '';
        busy.value = false;
    }
}
</script>
<template>
    <Head :title="tr('Store management')" />
    <div
        class="shop-console -mx-4 -my-4 flex min-h-[calc(100dvh-4rem)] flex-col bg-white text-[13px] sm:-mx-6 sm:-my-6 lg:-mx-8 lg:-my-8 lg:h-[calc(100dvh-4rem)]"
    >
        <header class="flex flex-wrap items-center gap-2 border-b border-zinc-300 bg-zinc-100 px-4 py-2">
            <h1 class="mr-3 text-sm font-semibold text-zinc-950">{{ tr('Store management') }}</h1>
            <label class="min-w-0 grow basis-60 sm:max-w-md">
                <span class="sr-only">{{ tr('Search for shops') }}</span>
                <input
                    v-model="search"
                    type="search"
                    class="form-field h-8"
                    :placeholder="tr('Name, domain, plan, module or problem')"
                    @keydown.enter="openFirst"
                />
            </label>
            <div class="flex flex-wrap items-center gap-2 sm:ml-auto">
                <a
                    href="/admin/shops/guide"
                    target="_blank"
                    rel="noopener noreferrer"
                    :class="[buttonBase, buttonClasses('secondary', 'sm', false, true)]"
                >
                    {{ tr('SaaS Guide') }} <span aria-hidden="true">↗</span>
                    <span class="sr-only">{{ tr('(Opens in new window)') }}</span>
                </a>
                <Button size="sm" variant="secondary" :disabled="inspecting" @click="inspectNetwork">{{
                    inspecting ? tr('Check in progress…') : tr('Network Integrity Check')
                }}</Button>
                <Button v-if="!creating" size="sm" :disabled="busy" @click="create">{{ tr('New store') }}</Button>
            </div>
        </header>

        <div class="grid min-h-0 grow lg:grid-cols-[17rem_minmax(0,1fr)]">
            <ShopTree
                v-model:filter="listFilter"
                class="max-h-72 overflow-y-auto border-b border-zinc-300 bg-zinc-50 lg:max-h-none lg:border-r lg:border-b-0"
                :entries="entries"
                :visible="visible"
                :nodes="nodes ?? []"
                :views="views"
                :view="view"
                :shop="selected"
                :node="view === 'infrastruttura' ? node : ''"
                :fleet="fleet"
                :loading="directoryBusy"
                :error="directoryError"
                @view="show"
                @node="show('infrastruttura', $event)"
                @shop="open"
                @reload="loadDirectory"
            />

            <div class="flex min-h-0 min-w-0 flex-col">
                <div class="min-h-0 grow lg:overflow-y-auto">
                    <div v-if="supportNotice || removalNotice || (invitationNotice && selected)" class="grid gap-2 p-4">
                        <p
                            v-if="invitationNotice && selected"
                            ref="noticeBox"
                            role="status"
                            tabindex="-1"
                            class="surface-frame px-4 py-3"
                        >
                            {{ invitationNotice }}
                        </p>
                        <p v-if="supportNotice" role="status" class="surface-frame px-4 py-3 text-green-800">
                            {{ supportNotice }}
                        </p>
                        <Alert v-if="removalNotice" tone="success"
                            ><span class="break-all">{{ removalNotice }}</span></Alert
                        >
                    </div>

                    <div v-if="view === 'panoramica'">
                        <Alert v-if="inspectionError" tone="error" class="m-4">{{
                            tr('Check not completed. Try again soon.')
                        }}</Alert>
                        <ShopOverview
                            :entries="entries"
                            :nodes="nodes ?? []"
                            :creations="creations ?? []"
                            :central-ready="centralReady"
                            :release="release"
                            :target="target"
                            :findings="findings"
                            @open="open"
                            @filter="listFilter = $event"
                            @tab="show"
                            @node="show('infrastruttura', $event)"
                            @history="showHistory"
                        />
                    </div>

                    <div v-show="view === 'negozi'" :class="!selected && 'p-4'">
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
                                                    >{{ tr('Target server')
                                                    }}<select v-model="form.node" class="form-field">
                                                        <option value="auto">{{ tr('Automatic') }}</option>
                                                        <option
                                                            v-for="n in nodes.filter(
                                                                (n) => n.online && n.status === 'active',
                                                            )"
                                                            :key="n.id"
                                                            :value="n.id"
                                                        >
                                                            {{ n.name }}
                                                        </option>
                                                    </select></label
                                                >
                                                <label class="grid gap-1.5 font-medium text-zinc-900"
                                                    >{{ tr('Store name')
                                                    }}<input
                                                        v-model.trim="form.name"
                                                        required
                                                        maxlength="80"
                                                        class="form-field font-normal"
                                                /></label>
                                                <label class="grid gap-1.5 font-medium text-zinc-900"
                                                    >{{ tr('Dominion or subdomain')
                                                    }}<input
                                                        v-model.trim="form.domain"
                                                        required
                                                        maxlength="253"
                                                        :placeholder="tr('shop.example.it')"
                                                        class="form-field font-normal"
                                                        autocapitalize="off"
                                                        aria-describedby="shop-domain-hint"
                                                    /><span
                                                        id="shop-domain-hint"
                                                        class="text-xs font-normal text-zinc-600"
                                                        >{{
                                                            tr(
                                                                'Configure DNS and HTTPS for domain. Links and codes must be hand communicated.',
                                                            )
                                                        }}</span
                                                    ></label
                                                >
                                                <label class="grid gap-1.5 font-medium text-zinc-900"
                                                    >{{ tr('Email of the owner')
                                                    }}<input
                                                        v-model.trim="form.email"
                                                        type="email"
                                                        required
                                                        maxlength="255"
                                                        class="form-field font-normal"
                                                /></label>
                                                <ShopOffer
                                                    ref="proposal"
                                                    v-model="planned"
                                                    :available="assignableModules"
                                                />
                                                <fieldset
                                                    v-if="!planned"
                                                    class="grid gap-2 rounded-xl border border-zinc-200 bg-zinc-50 p-4"
                                                >
                                                    <legend class="sr-only">{{ tr('Modules') }}</legend>
                                                    <strong class="font-semibold text-zinc-900">{{
                                                        tr('Additional modules')
                                                    }}</strong>
                                                    <p class="text-xs text-zinc-600">
                                                        {{
                                                            tr(
                                                                'The ordinary sale is available without additional forms.',
                                                            )
                                                        }}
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
                                                        {{
                                                            tr(
                                                                'After creating, configure store credentials to receive payments.',
                                                            )
                                                        }}
                                                    </p>
                                                    <p v-if="!assignableModules.length" class="text-zinc-600">
                                                        {{ tr('No active assignable module in the central panel.') }}
                                                    </p>
                                                </fieldset>
                                            </div>
                                            <div class="grid gap-4">
                                                <fieldset class="grid gap-2">
                                                    <legend class="mb-2 font-semibold text-zinc-900">
                                                        {{ tr('Who configures the store?') }}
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
                                                                option ? tr('We for the customer') : tr('The customer')
                                                            }}</strong
                                                            ><span class="mt-1 block text-xs text-zinc-600">{{
                                                                option
                                                                    ? tr(
                                                                          'Login to the panel and prepare the store. Delivery the access when ready.',
                                                                      )
                                                                    : tr(
                                                                          'The customer receives an invitation or code for the autonomous setup.',
                                                                      )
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
                                                        >{{
                                                            tr(
                                                                'Send the configuration email as soon as the store is ready',
                                                            )
                                                        }}
                                                        <span class="block text-xs text-zinc-600"
                                                            >{{ form.email }}
                                                            {{ tr('· Disposable Link valid 24 hours') }}</span
                                                        ></span
                                                    ></label
                                                >
                                                <div v-if="form.assisted" class="grid gap-4">
                                                    <label class="grid gap-1.5 font-medium text-zinc-900"
                                                        >{{ tr("Owner's name")
                                                        }}<input
                                                            v-model.trim="form.owner_name"
                                                            required
                                                            maxlength="255"
                                                            class="form-field font-normal"
                                                    /></label>
                                                    <label class="grid gap-1.5 font-medium text-zinc-900"
                                                        >{{ tr('Primary language')
                                                        }}<select v-model="form.primary" class="form-field font-normal">
                                                            <option value="it">{{ tr('Italiano', 'Italian') }}</option>
                                                            <option value="en">{{ tr('English') }}</option>
                                                        </select></label
                                                    >
                                                    <label class="flex cursor-pointer items-center gap-2"
                                                        ><FormCheckbox v-model="form.bilingual" />
                                                        {{ tr('Enable also') }}
                                                        {{ form.primary === 'it' ? 'l’inglese' : 'l’italiano' }}</label
                                                    >
                                                    <label class="flex cursor-pointer items-center gap-2"
                                                        ><FormCheckbox v-model="form.demo" />
                                                        {{ tr('Load the demo catalogue') }}</label
                                                    >
                                                </div>
                                            </div>
                                        </div>
                                        <div v-else-if="assistance" class="grid gap-3">
                                            <strong>{{ renew.domain }}</strong>
                                            <label v-if="assistance === 'open'" class="grid gap-2"
                                                >{{ tr('Reason for intervention (without confidential data)') }}
                                                <input
                                                    v-model.trim="reason"
                                                    maxlength="240"
                                                    required
                                                    class="form-field"
                                                />
                                                {{
                                                    tr(
                                                        'The session lasts 45 minutes. A new access replaces the previous one.',
                                                    )
                                                }}
                                            </label>
                                            <p v-else>
                                                {{
                                                    tr(
                                                        'The code and service session of this store will be blocked at the next request.',
                                                    )
                                                }}
                                            </p>
                                        </div>
                                        <p v-else-if="restarting">
                                            {{ tr('Confirm reboot') }} <strong>{{ renew.domain }}</strong
                                            >{{ tr('. Only this store will be briefly indisposable.') }}
                                        </p>
                                        <div v-else-if="accessMode" class="grid gap-2">
                                            <strong class="break-all">{{ renew.domain }}</strong>
                                            <span class="break-all">{{ renew.email }}</span>
                                            <Alert v-if="replace" tone="warning">
                                                {{
                                                    tr(
                                                        'The initial password of this store is not recoverable. Confirm again to replace it.The old password will stop working.The delivery code remains valid.',
                                                    )
                                                }}
                                            </Alert>
                                            <p v-else>
                                                {{ tr("Confirm your identity to see the store's initial password.") }}
                                            </p>
                                        </div>
                                        <p v-else-if="sendInvite">
                                            {{ tr('Send to') }} <strong>{{ renew.email }}</strong>
                                            {{ tr('the link to') }}
                                            {{
                                                renew.status === 'assisted'
                                                    ? tr('set the password')
                                                    : tr('configure the store')
                                            }}{{ tr('. The link is worth 24 hours and replaces the previous code.') }}
                                        </p>
                                        <p v-else-if="renew.status === 'assisted'">
                                            {{ tr('Generate a code for') }} <strong>{{ renew.email }}</strong>
                                            {{ tr('of') }} <strong>{{ renew.domain }}</strong
                                            >{{
                                                tr(
                                                    '. It will replace any previous codes. When the customer sets the password, your initial access ends.',
                                                )
                                            }}
                                        </p>
                                        <p v-else>
                                            {{ tr('The previous code of') }} <strong>{{ renew.domain }}</strong>
                                            {{ tr("It'll stop working.") }}
                                        </p>

                                        <label
                                            v-if="renew && !assistance && !accessMode && !restarting"
                                            class="flex items-center gap-2"
                                            ><input type="checkbox" v-model="sendInvite" class="accent-mare-600" />{{
                                                tr('Send to the customer the email')
                                            }}
                                            {{ renew.status === 'assisted' ? 'consegna' : 'configurazione' }}</label
                                        >
                                        <div class="grid gap-4 border-t border-zinc-100 pt-5">
                                            <p v-if="progress" role="status" class="text-mare-800">
                                                {{ progress }}
                                                {{ tr('· You can leave the page and check the outcome in Stores.') }}
                                            </p>
                                            <Alert v-if="error" tone="error">{{ error }}</Alert>
                                            <div class="flex flex-wrap items-end gap-3">
                                                <label class="grid w-full gap-1.5 font-medium text-zinc-900 sm:w-80"
                                                    >{{ tr('Your admin password')
                                                    }}<input
                                                        v-model="password"
                                                        type="password"
                                                        required
                                                        autocomplete="current-password"
                                                        class="form-field font-normal"
                                                /></label>
                                                <Button type="submit">{{ busy ? tr('Wait…') : actionLabel }}</Button>
                                                <Button
                                                    v-if="fleet || renew || stores.length"
                                                    variant="secondary"
                                                    @click="choose()"
                                                    >{{ tr('Cancel') }}</Button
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
                                        {{
                                            tr(
                                                'It has 30 minutes to choose its password. It can then be accessed from a private channel',
                                            )
                                        }}
                                        {{ setup.store.url }}/admin/login.
                                    </p>
                                    <p v-else-if="setup.kind === 'setup'">
                                        {{
                                            tr(
                                                'Delivery to the owner the link and the disposable code. The code is worth an hour.',
                                            )
                                        }}
                                    </p>
                                    <dl
                                        class="grid gap-4 rounded-xl border border-mare-600/20 bg-mare-500/10 p-4 sm:grid-cols-2"
                                    >
                                        <div class="min-w-0">
                                            <dt class="text-xs text-zinc-700">
                                                {{
                                                    setup.kind === 'login'
                                                        ? tr('Email access')
                                                        : tr('Email of the owner')
                                                }}
                                            </dt>
                                            <dd class="mt-1 font-semibold break-all select-all">
                                                {{ setup.store.email }}
                                            </dd>
                                        </div>
                                        <div class="min-w-0">
                                            <dt class="text-xs text-zinc-700">
                                                {{
                                                    setup.kind === 'login'
                                                        ? tr('Initial password')
                                                        : tr('Disposable code')
                                                }}
                                            </dt>
                                            <dd class="mt-1">
                                                <code class="text-base font-semibold break-all select-all">{{
                                                    setup.code
                                                }}</code>
                                            </dd>
                                        </div>
                                    </dl>
                                    <p v-if="setup.kind === 'login'" class="text-xs text-zinc-600">
                                        {{
                                            tr(
                                                'The password is hidden after a minute. New initial credentials expire after 24 hours or when the customer chooses their password.',
                                            )
                                        }}
                                    </p>
                                    <a
                                        :href="setup.url"
                                        target="_blank"
                                        rel="noreferrer"
                                        class="w-fit font-semibold break-all text-mare-800 underline"
                                        >{{ setup.kind === 'login' ? tr('Open administration panel ') : setup.url }}</a
                                    >
                                    <Button variant="secondary" class="w-fit" @click="setup = undefined">{{
                                        tr('Hide')
                                    }}</Button>
                                </div>
                            </Card>
                        </Teleport>

                        <template v-if="selected">
                            <LocalShopDetail
                                v-if="current?.local"
                                v-model:section="section"
                                :invitation-revision="invitationRevision"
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
                                :backup="backupOf(current.node || 'local', current.domain)"
                                :movable="movable(current.domain)"
                                @action="act(current.local, $event)"
                                @refresh="refresh(current.local)"
                                @backup="backup(current.local)"
                                @transfer="transfer(current.node, current.domain)"
                                @removed="removed(current.local, $event)"
                                @assigned="Object.assign(current.local, $event)"
                            />
                            <RemoteShopDetail
                                v-else-if="current?.remote"
                                :row="current.remote"
                                :node-name="nodeName(current.node)"
                                :labels="labels"
                                :available="assignableModules"
                                :movable="movable(current.domain)"
                                @transfer="transfer(current.node, current.domain)"
                                @changed="loadDirectory"
                            />
                            <div v-else class="grid justify-items-start gap-3 p-4">
                                <p class="text-zinc-700">
                                    {{
                                        directoryBusy
                                            ? tr('Loading the store…')
                                            : tr('Store not found. It could have been deleted or transferred.')
                                    }}
                                </p>
                                <Button size="sm" variant="secondary" @click="show('panoramica')">{{
                                    tr('Back to overview')
                                }}</Button>
                            </div>
                        </template>
                    </div>

                    <div v-show="view === 'infrastruttura'" class="p-4">
                        <NetworkNodes
                            :recipient="storageRecipient"
                            :invalid="storageRecipientInvalid"
                            ref="infrastructure"
                            :candidates="nodeCandidates"
                            @membership="show('infrastruttura')"
                            :nodes="nodes ?? []"
                            :moves="moves ?? []"
                            :fleet="fleet"
                            :local="stores.map((s) => s.domain)"
                            :selected="node"
                        />
                    </div>

                    <div v-if="visited.has('spazio') && stores.length" v-show="view === 'spazio'" class="p-4">
                        <NetworkMediaSpace :stores="stores" @manage="manageStore" />
                    </div>

                    <div v-if="visited.has('backup')" v-show="view === 'backup'" class="grid gap-4 p-4">
                        <div class="flex flex-wrap gap-2" role="group" aria-label="Backup">
                            <Button
                                v-for="[key, label] in backupTabs"
                                :key="key"
                                size="sm"
                                :variant="backupTab === key ? 'primary' : 'secondary'"
                                :aria-pressed="backupTab === key"
                                @click="backupTab = key"
                                >{{ label }}</Button
                            >
                        </div>
                        <StorageAccounts
                            :recipient="storageRecipient"
                            :invalid="storageRecipientInvalid"
                            v-show="backupTab === 'storage'"
                            :nodes="nodes ?? []"
                        />
                        <StoragePolicy
                            v-show="backupTab === 'policy'"
                            :policy="backupPolicy"
                            :invalid="policyInvalid"
                        />
                        <NetworkBackup
                            :node="nodes?.find((n) => n.id === 'local')"
                            v-show="backupTab === 'restore'"
                            :stores="stores"
                            :preferred="backupReference"
                        />
                        <div v-show="backupTab === 'monitor'" class="grid gap-4">
                            <BackupReports
                                :local="stores.map((s) => s.domain)"
                                :nodes="nodes ?? []"
                                :fleet="fleet"
                                :moves="moves ?? []"
                            />
                        </div>
                    </div>

                    <div v-if="visited.has('attivita')" v-show="view === 'attivita'" class="grid gap-4 p-4">
                        <NetworkActivity />
                        <ShopDatabaseHistory
                            v-if="centralHistory"
                            initial-domain=""
                            :domains="stores.map((store) => store.domain)"
                            @close="centralHistory = false"
                        />
                        <Button v-else size="sm" variant="secondary" class="w-fit" @click="centralHistory = true">{{
                            tr('Historical database updates')
                        }}</Button>
                    </div>
                </div>
                <ShopConsoleLog />
            </div>
        </div>

        <footer class="flex flex-wrap gap-x-5 gap-y-0.5 bg-mare-600 px-4 py-1 text-xs text-white tabular-nums">
            <span>{{ failures }} {{ tr('with errors,') }} {{ warnings }} {{ tr('with alerts') }}</span>
            <span v-if="nodes?.length">{{ online }}/{{ nodes.length }} {{ tr('Accessible nodes') }}</span>
            <span>{{ tr('Central') }} {{ release }}</span>
            <span>{{ target }} {{ tr('migration') }}</span>
        </footer>
    </div>
</template>
