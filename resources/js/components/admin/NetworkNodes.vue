<script setup lang="ts">
import { useRegionalFormat } from '../../composables/regionalFormat';
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';

import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue';
import { router } from '@inertiajs/vue3';
import { shopCount } from '../../composables/networkNodes';
import { logLine } from '../../composables/shopConsole';
import { jsonRequest } from '../../types/requests';
import type { AccountStatus } from './StorageFields.vue';
import VpsInstaller from './VpsInstaller.vue';
import NodeHistory from './NodeHistory.vue';
import Card from '../Card.vue';
import Button from '../Button.vue';
import Alert from '../Alert.vue';
const formats = useRegionalFormat();

const tr = useInterfaceLanguage(messagesIT);
export type NodeInfo = {
    backups: {
        domain: string;
        kind: string;
        started: string;
        finished: string | null;
        verified: string | null;
        bytes: number;
        snapshot: string;
    }[];
    id: string;
    name: string;
    status: string;
    online: boolean;
    alerts: string[];
    monthlyCents: number;
    shops: number;
    maxShops: number;
    budget: number;
    release: string;
    domains: string[];
    freeMiB: number;
    resources: {
        account?: AccountStatus;
        wal?: { enabled: boolean; error: boolean; archived: string | null };
        box?: {
            databaseTarget?: boolean;
            mediaTarget?: boolean;
            state: string;
            checked: string;
            totalKiB: number;
            freeKiB: number;
            late?: string[];
            integrity?: { status: string; at: string };
        };
        cpu: number | null;
        totalRAM: number;
        availableRAM: number;
        diskMiB: number;
    };
};
export type Move = {
    id: string;
    domain: string;
    source: string;
    target: string;
    step: string;
    paused: boolean;
    cancelled?: boolean;
    cleanupPending?: boolean;
    elapsedMs: number;
    estimateMiB: number;
    archiveBytes: number;
};
const emit = defineEmits<{ membership: [] }>();
const nodeName = ref('');
const props = defineProps<{
    recipient?: string;
    invalid?: boolean;
    candidates: Record<string, string>;
    nodes: NodeInfo[];
    moves: Move[];
    fleet: boolean;
    local: string[];
    selected: string;
}>();
const shownNodes = computed(() => props.nodes.filter((node) => !props.selected || node.id === props.selected));
const shownMoves = computed(() =>
    props.moves.filter((move) => !props.selected || [move.source, move.target].includes(props.selected)),
);
const approval = ref<{ version: string; sequence: number; digest: string }>();
const notice = ref('');
const action = ref<'add' | 'remove' | 'update' | 'node' | 'move' | 'resume' | 'cancel' | 'placement'>();
const draft = ref({ source: '', target: '', domain: '', id: '', status: 'active', cents: 0 });
const password = ref(''),
    error = ref(''),
    saving = ref(false);
const total = computed(() => props.nodes.reduce((v, n) => v + n.monthlyCents, 0));
const euro = (amount: number) =>
    new Intl.NumberFormat(formats.locale.value, { style: 'currency', currency: 'EUR' }).format(amount / 100);
const labels: Record<string, string> = {
    check: tr('Controlli preliminari', 'Preliminary checks'),
    freeze: tr('Arresto', 'Stopping'),
    copy: tr('Copia e verifica', 'Copy and check'),
    seal: tr('Esclusione origine', 'Source exclusion'),
    route: tr('Cambio dominio', 'Domain switch'),
    activate: tr('Attivazione', 'Activation'),
    verify: tr('Verifica finale', 'Final check'),
    retain: tr('Archiviazione origine', 'Source archiving'),
    done: tr('Completato', 'Completed'),
};
const steps = Object.keys(labels);
const decimal = new Intl.NumberFormat(formats.locale.value, { maximumFractionDigits: 2 });
function edit(n: NodeInfo, domain = '') {
    password.value = '';
    error.value = '';
    draft.value = {
        source: n.id,
        target: '',
        domain,
        id: '',
        status: n.status,
        cents: n.monthlyCents,
    };
    action.value = domain ? 'move' : 'node';
}
const editor = ref<HTMLFormElement>();
watch([action, () => draft.value.source, () => draft.value.domain], async ([value]) => {
    if (!value) return;
    await nextTick();
    editor.value?.scrollIntoView({ block: 'nearest' });
});
watch(
    () => props.selected,
    () => {
        action.value = undefined;
        password.value = '';
    },
    { flush: 'sync' },
);
function transfer(id: string, domain: string) {
    const node = props.nodes.find((item) => item.id === id);
    if (node) edit(node, domain);
}
defineExpose({ transfer });
const refreshing = ref(false);
const pending = ref(false);
const tracking = computed(() => pending.value || props.moves.some((m) => !m.paused && m.step !== 'done'));
type Proposal = { domain: string; source: string; target: string; reason: string; sizeMiB: number };
const proposal = ref<Proposal | null>(null);
const recommendation = ref('');
const blocked = computed(() => tracking.value || props.moves.some((m) => m.paused && m.step !== 'done'));
let request: AbortController | undefined;
async function recommend() {
    request?.abort();
    proposal.value = null;
    recommendation.value = '';
    if (!props.fleet || blocked.value || document.hidden) return;
    const controller = new AbortController();
    request = controller;
    try {
        const result = await jsonRequest<{ proposal: Proposal | null }>(
            '/admin/shops/recommendation',
            'get',
            undefined,
            controller.signal,
        );
        if (controller.signal.aborted) return;
        proposal.value = result.proposal;
        if (!result.proposal)
            recommendation.value = tr(
                'Nessun trasferimento suggerito tra i candidati verificati.',
                'No transfer suggested among the checked candidates.',
            );
    } catch {
        if (!controller.signal.aborted)
            recommendation.value = tr(
                'Verifica della redistribuzione non disponibile.',
                'Redistribution check unavailable.',
            );
    }
}
function prepare() {
    const p = proposal.value;
    if (!p || blocked.value) return;
    const source = props.nodes.find((n) => n.id === p.source);
    if (!source) return;
    edit(source, p.domain);
    draft.value.target = p.target;
}
watch([() => props.nodes, blocked], recommend);
const gib = (mib: number) => decimal.format(mib / 1024);
function resourceMetrics({ resources, freeMiB }: NodeInfo) {
    const { cpu, totalRAM, availableRAM, diskMiB } = resources;
    const usedRAM = totalRAM - availableRAM;
    return [
        {
            label: 'CPU',
            percent: cpu,
            color: 'bg-sky-600',
            detail: cpu == null ? tr('Waiting given') : tr('Using the processor'),
        },
        {
            label: 'RAM',
            percent: totalRAM ? (usedRAM / totalRAM) * 100 : null,
            color: 'bg-violet-600',
            detail: totalRAM ? `${gib(usedRAM)} GiB in uso su ${gib(totalRAM)} GiB` : tr('Unavailable'),
        },
        {
            label: tr('Disk'),
            percent: diskMiB ? ((diskMiB - freeMiB) / diskMiB) * 100 : null,
            color: 'bg-emerald-600',
            detail: diskMiB
                ? `${gib(freeMiB)} GiB liberi su ${gib(diskMiB)} GiB`
                : freeMiB
                  ? `${gib(freeMiB)} GiB liberi`
                  : tr('Unavailable'),
        },
    ];
}
let timer: number | undefined;
let monitoring: number | undefined;
onMounted(() => {
    void recommend();
    monitoring = window.setInterval(() => {
        if (!tracking.value && !document.hidden && !saving.value && !action.value) refresh(true);
    }, 30000);
    timer = window.setInterval(() => {
        if (tracking.value && !document.hidden && !saving.value) refresh();
    }, 2000);
});
onUnmounted(() => {
    request?.abort();
    window.clearInterval(timer);
    window.clearInterval(monitoring);
});
function refresh(metricsOnly = false) {
    if (refreshing.value) return;
    refreshing.value = true;
    const submitted = pending.value;
    router.reload({
        only: metricsOnly
            ? ['nodes']
            : ['storageRecipient', 'storageRecipientInvalid', 'nodes', 'moves', 'stores', 'fleet', 'nodeCandidates'],
        onSuccess: () => {
            if (submitted) pending.value = false;
        },
        onFinish: () => {
            refreshing.value = false;
        },
    });
}
async function submit() {
    saving.value = true;
    error.value = '';
    const d = draft.value;
    try {
        if (action.value === 'add' || action.value === 'remove') {
            const add = action.value === 'add';
            await jsonRequest('/admin/shops/nodes', add ? 'post' : 'delete', {
                id: d.source,
                name: nodeName.value,
                cents: d.cents,
                password: password.value,
            });
            notice.value =
                d.source + ' · ' + (add ? tr('Nodo aggiunto', 'Node added') : tr('Nodo rimosso', 'Node removed'));
            logLine('ok', notice.value);
            action.value = undefined;
            emit('membership');
            refresh();
            return;
        } else if (action.value === 'placement') {
            await jsonRequest('/admin/shops/placement-checks', 'post', {
                domain: d.domain,
                password: password.value,
            });
            notice.value =
                tr('Assegnazione verificata per', 'Assignment verified for') + ' ' + d.domain + '. Elenco aggiornato.';
            logLine('ok', notice.value);
            action.value = undefined;
            refresh();
            return;
        } else if (action.value === 'update') {
            const result = await jsonRequest<{
                approval?: { version: string; sequence: number; digest: string };
            }>('/admin/shops/node-updates', 'post', {
                id: d.source,
                password: password.value,
                approval: approval.value,
            });
            if (result.approval) {
                approval.value = result.approval;
                return;
            }
            notice.value = approval.value
                ? tr('Request sent. Check the new version before continuing.')
                : tr('No approved version.');
        } else if (action.value === 'node')
            await jsonRequest('/admin/shops/nodes', 'put', {
                ID: d.source,
                Status: d.status,
                Cents: d.cents,
                Password: password.value,
            });
        else
            await jsonRequest('/admin/shops/transfers', 'post', {
                id: d.id,
                cancel: action.value === 'cancel',
                source: d.source,
                target: d.target,
                domain: d.domain,
                password: password.value,
            });
        logLine(
            'ok',
            action.value === 'update'
                ? d.source + ': ' + notice.value
                : action.value === 'node'
                  ? d.source + ': ' + tr('impostazioni salvate', 'settings saved')
                  : d.domain +
                    ': trasferimento ' +
                    (action.value === 'cancel'
                        ? tr('in annullamento', 'being cancelled')
                        : action.value === 'resume'
                          ? 'ripreso'
                          : 'avviato'),
        );
        pending.value = true;
        action.value = undefined;
        refresh();
    } catch (e) {
        error.value = e instanceof Error ? e.message : tr('Unconfirmed operation.');
        logLine('error', (d.domain || d.source) + ': ' + error.value);
    } finally {
        saving.value = false;
        password.value = '';
    }
}
</script>
<template>
    <Card :title="tr('Nodes and transfers')" icon="layers" class="text-sm">
        <VpsInstaller
            :invalid="invalid"
            :recipient="
                recipient || props.nodes.find((node) => node.id === 'local')?.resources.account?.active?.recipient
            "
            @changed="refresh()"
        />
        <div class="flex flex-wrap items-center justify-between gap-2">
            <p>{{ nodes.length }} {{ tr('nodes · Registered fees') }} {{ euro(total) }}{{ tr('/month') }}</p>
            <Button
                size="sm"
                :disabled="saving || !!action"
                @click="
                    action = 'add';
                    draft.source = '';
                    draft.cents = 0;
                    nodeName = '';
                    password = '';
                    error = '';
                "
                >{{ tr('Aggiungi nodo', 'Add node') }}</Button
            >
            <span v-if="tracking" role="status">{{ tr('Automatic update every 2 seconds') }}</span>
            <Button
                v-if="fleet"
                variant="secondary"
                size="sm"
                :disabled="saving || !!action"
                @click="
                    action = 'placement';
                    draft.domain = '';
                    password = '';
                    error = '';
                "
                >{{ tr('Check assignment') }}</Button
            >
            <Button variant="secondary" size="sm" :disabled="refreshing" @click="refresh()">{{ tr('Update') }}</Button>
        </div>
        <div v-if="proposal && !blocked" class="my-3 rounded bg-sky-50 p-3">
            <strong>{{ tr('Suggested redistribution ·') }} {{ proposal.reason }}</strong>
            <p class="my-2">
                {{ proposal.domain }} · {{ proposal.source }} → {{ proposal.target }} {{ tr('· about') }}
                {{ proposal.sizeMiB }} MiB
            </p>
            <Button size="sm" variant="secondary" :disabled="saving || !!action" @click="prepare">{{
                tr('Pre-transfer')
            }}</Button>
            <p class="mt-1 text-xs">{{ tr('The start requires the owner’s confirmation.') }}</p>
        </div>
        <p v-else-if="recommendation" class="my-2 text-xs">{{ recommendation }}</p>
        <p role="status" v-if="notice">{{ notice }}</p>
        <div v-for="node in shownNodes" :key="node.id" class="border-t border-zinc-200 py-5">
            <div class="flex flex-wrap items-center gap-x-5 gap-y-2">
                <strong class="text-base wrap-anywhere text-zinc-900">{{ node.name }}</strong>
                <span
                    class="rounded-full px-2.5 py-1 text-xs font-medium"
                    :class="
                        !node.online
                            ? 'bg-red-50 text-red-800'
                            : node.status === 'active'
                              ? 'bg-emerald-50 text-emerald-800'
                              : 'bg-amber-50 text-amber-800'
                    "
                    >{{
                        !node.online
                            ? tr('Unreachable')
                            : node.status === 'active'
                              ? tr('Operational')
                              : tr('In emptiness')
                    }}</span
                >
                <span>{{ shopCount(node.shops) }} {{ node.maxShops ? 'su ' + node.maxShops : '' }}</span>
                <span>{{ tr('Budget PostgreSQL', 'PostgreSQL budget') }} {{ node.budget || 'disattivato' }}</span>
                <span>{{ node.release }}</span><span>{{ euro(node.monthlyCents) }}{{ tr('/month') }}</span>
                <div v-if="fleet" class="flex flex-wrap gap-2 lg:ml-auto">
                    <Button
                        v-if="node.id !== 'local'"
                        size="sm"
                        variant="secondary"
                        :disabled="saving || !!node.shops || !node.online"
                        @click="
                            edit(node);
                            action = 'remove';
                        "
                        >{{ tr('Rimuovi nodo', 'Remove node') }}</Button
                    >
                    <Button size="sm" variant="secondary" :disabled="saving" @click="edit(node)">{{
                        tr('Settings')
                    }}</Button
                    ><Button
                        v-if="node.id !== 'local'"
                        size="sm"
                        variant="secondary"
                        :disabled="saving || !node.online"
                        @click="
                            edit(node);
                            action = 'update';
                            approval = undefined;
                            notice = '';
                        "
                        >{{ tr('Updates') }}</Button
                    >
                </div>
            </div>
            <Alert v-if="node.alerts.length" tone="warning" class="mt-2">
                <strong>{{ tr('Active notices ·') }} {{ node.name }}</strong> · {{ node.alerts.join(' · ') }}
            </Alert>
            <dl
                v-if="node.online"
                :aria-label="tr('Risorse in uso', 'Resources in use') + ' · ' + node.name"
                class="my-4 grid gap-3 tabular-nums md:grid-cols-3"
            >
                <div
                    v-for="metric in resourceMetrics(node)"
                    :key="metric.label"
                    class="min-w-0 rounded-lg bg-zinc-50 px-4 py-3"
                >
                    <dt
                        class="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1 font-semibold text-zinc-900"
                    >
                        {{ metric.label }}
                        <span class="text-base"
                            ><span class="sr-only">{{ tr('Usage') }} </span
                            >{{ metric.percent == null ? '—' : decimal.format(metric.percent) + '%' }}</span
                        >
                    </dt>
                    <dd class="mt-2 text-xs leading-5 text-zinc-600">
                        <div aria-hidden="true" class="mb-2 h-1.5 overflow-hidden rounded-full bg-zinc-200">
                            <div
                                v-if="metric.percent != null"
                                class="h-full rounded-full"
                                :class="metric.color"
                                :style="{ width: metric.percent + '%' }"
                            ></div>
                        </div>
                        {{ metric.detail }}
                    </dd>
                </div>
            </dl>
            <p v-else class="mt-2 text-xs">{{ tr('Measures not updated') }}</p>
            <NodeHistory :node="node.id" />
            <details v-if="fleet && node.shops" class="mt-2">
                <summary class="cursor-pointer">{{ tr('Domains on the knot') }}</summary>
                <div
                    v-for="domain in node.id === 'local' ? local : node.domains"
                    :key="domain"
                    class="flex flex-wrap items-center justify-between gap-2 py-1"
                >
                    <span>{{ domain }}</span>
                    <Button
                        variant="secondary"
                        size="sm"
                        :disabled="
                            saving || !node.online || moves.some((m) => m.domain === domain && m.step !== 'done')
                        "
                        @click="edit(node, domain)"
                        >{{ tr('Transfers') }}</Button
                    >
                </div>
            </details>
        </div>
        <h3 v-if="shownMoves.length" class="mt-4 mb-2 font-semibold text-zinc-900">{{ tr('Transfers [2]') }}</h3>
        <div
            v-for="move in shownMoves"
            :key="move.id"
            class="flex flex-wrap items-center gap-x-5 gap-y-2 border-t border-zinc-200 py-3"
        >
            <strong class="wrap-anywhere">{{ move.domain }}</strong
            ><span
                >{{ move.source }} → {{ move.target }} ·
                {{ move.cancelled ? (move.step === 'done' ? tr('Cancelled') : tr('Cancellation')) : labels[move.step] }}
                {{ move.paused ? tr('· Suspended') : '' }}</span
            >
            <span v-if="move.cleanupPending" class="text-sm text-amber-800">
                {{
                    tr(
                        'Reactivated origin · Cleaning of the expected destination. The central panel will automatically try again.',
                    )
                }}
            </span>
            <div class="flex flex-wrap items-center gap-x-4 gap-y-2 text-xs text-zinc-600 tabular-nums">
                <template v-if="!move.cancelled && steps.includes(move.step)">
                    <progress
                        class="h-1.5 w-24 overflow-hidden rounded-full accent-mare-700"
                        :aria-label="tr('Fasi completate per', 'Steps completed for') + ' ' + move.domain"
                        :max="steps.length - 1"
                        :value="steps.indexOf(move.step)"
                    />
                    <span>{{ steps.indexOf(move.step) }}/{{ steps.length - 1 }} {{ tr('phases completed') }}</span>
                </template>
                <span>{{ tr('Duration') }} {{ decimal.format(move.elapsedMs / 1000) }} s</span>
                <span v-if="move.archiveBytes" :title="move.archiveBytes + ' byte'"
                    >{{ tr('Archive') }} {{ decimal.format(move.archiveBytes / 1048576) }} MiB</span
                >
                <span v-else-if="move.estimateMiB">{{ tr('Estimated origin') }} {{ move.estimateMiB }} MiB</span>
                <span v-else>{{ tr('Size not available') }}</span>
            </div>
            <Button
                v-if="move.paused && !move.cancelled"
                size="sm"
                :disabled="saving"
                @click="
                    action = 'resume';
                    password = '';
                    draft.id = move.id;
                    draft.domain = move.domain;
                    error = '';
                "
                >{{ tr('Resume') }}</Button
            >
            <Button
                v-if="move.paused && ['check', 'freeze', 'copy', 'seal'].includes(move.step)"
                size="sm"
                variant="secondary"
                :disabled="saving"
                @click="
                    action = 'cancel';
                    password = '';
                    draft.id = move.id;
                    draft.domain = move.domain;
                    error = '';
                "
                >{{ move.cancelled ? tr('Resume cancellation') : tr('Cancel transfer') }}</Button
            >
        </div>
        <form v-if="action" ref="editor" class="grid gap-3 rounded-lg bg-zinc-50 p-4" @submit.prevent="submit">
            <strong v-if="action === 'add'">{{ tr('Aggiungi nodo', 'Add node') }}</strong>
            <strong v-else-if="action === 'remove'"
                >{{ tr('Rimuovi dalla rete', 'Remove from network') }} · {{ draft.source }}</strong
            >
            <strong v-else>{{
                action === 'update'
                    ? (approval
                          ? tr('Approva', 'Approve') + ' ' + approval.version + ' su '
                          : tr('Check updates on ')) + draft.source
                    : action === 'node'
                      ? tr('Impostazioni di', 'Settings for') + ' ' + draft.source
                      : action === 'placement'
                        ? tr('Check domain assignment')
                        : action === 'cancel'
                          ? tr('Annulla il trasferimento di', 'Cancel transfer of') + ' ' + draft.domain
                          : (action === 'resume' ? tr('Resume transfer ') : tr('Transfers ')) + draft.domain
            }}</strong>
            <p v-if="action === 'remove'">
                {{
                    tr(
                        'Il nodo deve essere vuoto e senza trasferimenti o domini assegnati. La VPS e lo storico resteranno intatti.',
                        'The node must be empty with no transfers or assigned domains. The VPS and history will be preserved.',
                    )
                }}
            </p>
            <template v-else-if="action === 'add'">
                <p v-if="!Object.keys(candidates).length">
                    {{
                        tr(
                            'Nessun profilo disponibile. Configura SSH e SHOPS_GATEWAY_ADDRESSES sul coordinatore e riavvialo. Vedi la guida Nuovi VPS e nodi.',
                            'No profiles available. Configure SSH and SHOPS_GATEWAY_ADDRESSES on the coordinator and restart it. See the VPS guide.',
                        )
                    }}
                </p>
                <template v-else>
                    <p>
                        {{
                            tr(
                                'Alla conferma il centrale verifica via SSH che il nodo sia vuoto e abbia la stessa release.',
                                'On confirmation the coordinator checks via SSH that the node is empty and runs the same release.',
                            )
                        }}
                    </p>
                    <label
                        >{{ tr('Profilo SSH e indirizzo privato', 'SSH profile and private address')
                        }}<select class="form-field" v-model="draft.source" required>
                            <option value="">{{ tr('Choose a VPS') }}</option>
                            <option v-for="(addr, id) in candidates" :key="id" :value="id">
                                {{ id }} · {{ addr }}
                            </option>
                        </select></label
                    >
                    <label
                        >{{ tr('Nome nodo', 'Node name')
                        }}<input class="form-field" v-model.trim="nodeName" required maxlength="80"
                    /></label>
                    <label
                        >{{ tr('Monthly fee in cents')
                        }}<input
                            class="form-field"
                            v-model.number="draft.cents"
                            type="number"
                            min="0"
                            max="100000000"
                            required
                    /></label>
                </template>
            </template>
            <p v-else-if="action === 'update'" class="break-all">{{ approval?.digest }}</p>
            <template v-else-if="action === 'placement'"
                ><label
                    >{{ tr('Store domain')
                    }}<input
                        v-model.trim="draft.domain"
                        required
                        maxlength="253"
                        :placeholder="tr('shop.example.it')"
                        class="form-field"
                /></label>
                <p>
                    {{
                        tr(
                            'If the store is active on the assigned node, the central restores the connection. If all nodes confirm that it is absent, frees the domain.',
                        )
                    }}
                </p></template
            >
            <p v-else-if="action === 'cancel'">
                {{
                    tr(
                        'Before the definitive exclusion, the central reactivates the origin and removes the temporary copy as soon as possible. After exclusion, you can only complete the transfer.',
                    )
                }}
            </p>
            <template v-else-if="action === 'node'">
                <label
                    >{{ tr('Status')
                    }}<select v-model="draft.status" class="form-field">
                        <option value="active">{{ tr('Operational') }}</option>
                        <option value="draining">{{ tr('In emptiness') }}</option>
                    </select></label
                >
                <label
                    >{{ tr('Monthly fee in cents')
                    }}<input
                        v-model.number="draft.cents"
                        class="form-field"
                        type="number"
                        min="0"
                        max="100000000"
                        required
                /></label>
            </template>
            <template v-else>
                <p>
                    {{
                        tr(
                            'The store will remain still during the copy. Check first payments, imports and queues. After confirming the copy, the origin will remain deactivated.',
                        )
                    }}
                </p>
                <label v-if="action === 'move'"
                    >{{ tr('Destination')
                    }}<select v-model="draft.target" required class="form-field">
                        <option value="">{{ tr('Choose a VPS') }}</option>
                        <option
                            v-for="n in nodes.filter((n) => n.id !== draft.source && n.online && n.status === 'active')"
                            :key="n.id"
                            :value="n.id"
                        >
                            {{ n.name }}
                        </option>
                    </select></label
                >
            </template>
            <label v-if="action !== 'add' || Object.keys(candidates).length"
                >{{ tr("Owner's password")
                }}<input v-model="password" class="form-field" type="password" autocomplete="current-password" required
            /></label>
            <Alert v-if="error" tone="error">{{ error }}</Alert>
            <div class="flex gap-2">
                <button
                    v-if="action !== 'add' || Object.keys(candidates).length"
                    type="submit"
                    class="rounded bg-mare-800 px-3 py-2 text-white"
                    :disabled="saving || refreshing"
                >
                    {{
                        action === 'add'
                            ? tr('Verifica e aggiungi', 'Verify and add')
                            : action === 'remove'
                              ? tr('Conferma rimozione', 'Confirm removal')
                              : action === 'update'
                                ? approval
                                    ? tr('Approval update')
                                    : tr('Check')
                                : action === 'node'
                                  ? tr('Save')
                                  : action === 'placement'
                                    ? tr('Verification and correction')
                                    : action === 'cancel'
                                      ? tr('Cancellation Confirmation')
                                      : tr('Transfer confirmation')
                    }}</button
                ><Button
                    variant="secondary"
                    :disabled="saving"
                    @click="
                        action = undefined;
                        password = '';
                    "
                    >{{ tr('Cancel') }}</Button
                >
            </div>
        </form>
    </Card>
</template>
