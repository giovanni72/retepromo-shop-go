<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue';
import { router } from '@inertiajs/vue3';
import { shopCount } from '../../composables/networkNodes';
import { jsonRequest } from '../../types/requests';
import NodeHistory from './NodeHistory.vue';
import NodeArchives from './NodeArchives.vue';
import Card from '../Card.vue';
import Button from '../Button.vue';
import Alert from '../Alert.vue';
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
    resources: { cpu: number | null; totalRAM: number; availableRAM: number; diskMiB: number };
};
export type Move = {
    id: string;
    domain: string;
    source: string;
    target: string;
    step: string;
    paused: boolean;
    elapsedMs: number;
    estimateMiB: number;
    archiveBytes: number;
};
const props = defineProps<{ nodes: NodeInfo[]; moves: Move[]; fleet: boolean; local: string[] }>();
const approval = ref<{ version: string; sequence: number; digest: string }>();
const notice = ref('');
const action = ref<'update' | 'node' | 'move' | 'resume'>();
const draft = ref({ source: '', target: '', domain: '', id: '', status: 'active', cents: 0 });
const password = ref(''),
    error = ref(''),
    saving = ref(false);
const total = computed(() => props.nodes.reduce((v, n) => v + n.monthlyCents, 0));
const euro = (amount: number) =>
    new Intl.NumberFormat('it-IT', { style: 'currency', currency: 'EUR' }).format(amount / 100);
const labels: Record<string, string> = {
    check: 'Controlli preliminari',
    freeze: 'Arresto',
    copy: 'Copia e verifica',
    seal: 'Esclusione origine',
    route: 'Cambio dominio',
    activate: 'Attivazione',
    verify: 'Verifica finale',
    retain: 'Archiviazione origine',
    done: 'Completato',
};
const steps = Object.keys(labels);
const decimal = new Intl.NumberFormat('it-IT', { maximumFractionDigits: 2 });
function edit(n: NodeInfo, domain = '') {
    password.value = '';
    error.value = '';
    draft.value = { source: n.id, target: '', domain, id: '', status: n.status, cents: n.monthlyCents };
    action.value = domain ? 'move' : 'node';
}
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
        if (!result.proposal) recommendation.value = 'Nessun trasferimento suggerito tra i candidati verificati.';
    } catch {
        if (!controller.signal.aborted) recommendation.value = 'Verifica della redistribuzione non disponibile.';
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
const gib = (mib: number) => new Intl.NumberFormat('it-IT', { maximumFractionDigits: 2 }).format(mib / 1024);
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
        only: metricsOnly ? ['nodes'] : ['nodes', 'moves', 'stores'],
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
        if (action.value === 'update') {
            const result = await jsonRequest<{ approval?: { version: string; sequence: number; digest: string } }>(
                '/admin/shops/node-updates',
                'post',
                { id: d.source, password: password.value, approval: approval.value },
            );
            if (result.approval) {
                approval.value = result.approval;
                return;
            }
            notice.value = approval.value
                ? 'Richiesta inviata. Verifica la nuova versione prima di proseguire.'
                : 'Nessuna versione approvabile.';
        } else if (action.value === 'node')
            await jsonRequest('/admin/shops/nodes', 'put', {
                ID: d.source,
                Status: d.status,
                Cents: d.cents,
                Password: password.value,
            });
        else
            await jsonRequest('/admin/shops/transfers', 'post', {
                ID: d.id,
                Source: d.source,
                Target: d.target,
                Domain: d.domain,
                Password: password.value,
            });
        pending.value = true;
        action.value = undefined;
        refresh();
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Operazione non confermata.';
    } finally {
        saving.value = false;
        password.value = '';
    }
}
</script>
<template>
    <Card title="Infrastruttura" icon="list" class="text-sm">
        <div class="flex flex-wrap items-center justify-between gap-2">
            <p>{{ nodes.length }} nodi · Canoni registrati {{ euro(total) }}/mese</p>
            <span v-if="tracking" role="status">Aggiornamento automatico ogni 2 secondi</span>
            <Button variant="secondary" size="sm" :disabled="refreshing" @click="refresh()">Aggiorna</Button>
        </div>
        <div v-if="proposal && !blocked" class="my-3 rounded bg-sky-50 p-3">
            <strong>Redistribuzione suggerita · {{ proposal.reason }}</strong>
            <p class="my-2">
                {{ proposal.domain }} · {{ proposal.source }} → {{ proposal.target }} · circa {{ proposal.sizeMiB }} MiB
            </p>
            <Button size="sm" variant="secondary" :disabled="saving || !!action" @click="prepare"
                >Prepara trasferimento</Button
            >
            <p class="mt-1 text-xs">L’avvio richiede la conferma del proprietario.</p>
        </div>
        <p v-else-if="recommendation" class="my-2 text-xs">{{ recommendation }}</p>
        <p role="status" v-if="notice">{{ notice }}</p>
        <div v-for="node in nodes" :key="node.id" class="border-t border-zinc-200 py-3">
            <div class="flex flex-wrap items-center gap-x-5 gap-y-2">
                <strong>{{ node.name }}</strong>
                <span :class="node.online ? 'text-emerald-700' : 'text-red-700'">{{
                    !node.online ? 'Irraggiungibile' : node.status === 'active' ? 'Operativo' : 'In svuotamento'
                }}</span>
                <span>{{ shopCount(node.shops) }} {{ node.maxShops ? 'su ' + node.maxShops : '' }}</span>
                <span>Budget PostgreSQL {{ node.budget || 'disattivato' }}</span>
                <span>{{ node.release }}</span><span>{{ euro(node.monthlyCents) }}/mese</span>
                <Button v-if="fleet" size="sm" variant="secondary" :disabled="saving" @click="edit(node)"
                    >Impostazioni</Button
                ><Button
                    v-if="fleet && node.id !== 'local'"
                    size="sm"
                    variant="secondary"
                    :disabled="saving || !node.online"
                    @click="
                        edit(node);
                        action = 'update';
                        approval = undefined;
                        notice = '';
                    "
                    >Aggiornamenti</Button
                >
            </div>
            <Alert v-if="node.alerts.length" tone="warning" class="mt-2">
                <strong>Avvisi attivi · {{ node.name }}</strong> · {{ node.alerts.join(' · ') }}
            </Alert>
            <div v-if="node.online" class="mt-2 grid gap-2 text-xs tabular-nums sm:grid-cols-3">
                <div class="rounded bg-zinc-50 px-3 py-2">
                    <strong>CPU</strong>
                    <span v-if="node.resources.cpu != null"> {{ decimal.format(node.resources.cpu) }}%</span>
                    <span v-else> · dato in attesa</span>
                </div>
                <div class="rounded bg-zinc-50 px-3 py-2">
                    <strong>RAM</strong>
                    <span v-if="node.resources.totalRAM">
                        {{ gib(node.resources.totalRAM - node.resources.availableRAM) }} /
                        {{ gib(node.resources.totalRAM) }} GiB in uso</span
                    >
                    <span v-else> · non disponibile</span>
                </div>
                <div class="rounded bg-zinc-50 px-3 py-2">
                    <strong>Disco</strong>
                    <span v-if="node.resources.diskMiB || node.freeMiB">
                        {{ gib(node.freeMiB) }} GiB liberi<span v-if="node.resources.diskMiB">
                            su {{ gib(node.resources.diskMiB) }} GiB</span
                        ></span
                    >
                    <span v-else> · non disponibile</span>
                </div>
            </div>
            <p v-else class="mt-2 text-xs">Misure non aggiornate</p>
            <details class="mt-2">
                <summary class="cursor-pointer">Backup programmati</summary>
                <p v-if="!node.backups?.length">Nessun rapporto disponibile.</p>
                <div v-for="b in node.backups" :key="b.domain + b.kind" class="mt-2 border-t pt-2">
                    <strong
                        >{{ b.domain === '@registry' ? 'Registro' : b.domain }} ·
                        {{
                            b.kind === 'repository'
                                ? 'Deposito non raggiungibile'
                                : b.kind === 'full'
                                  ? 'Completo'
                                  : b.kind === 'database'
                                    ? 'Database'
                                    : 'Registro SaaS'
                        }}</strong
                    >
                    <span>
                        ·
                        {{
                            !b.finished ? 'In corso o interrotto' : b.verified === b.finished ? 'Verificato' : 'Errore'
                        }}
                        · {{ new Date(b.started).toLocaleString('it-IT') }}</span
                    >
                    <p v-if="b.verified" class="break-all">
                        Ultimo ripristino di prova dei file {{ new Date(b.verified).toLocaleString('it-IT') }} ·
                        {{ decimal.format(b.bytes / 1048576) }} MiB · {{ b.snapshot }}
                    </p>
                </div>
            </details>
            <NodeHistory :node="node.id" />
            <NodeArchives v-if="node.online" :node="node.id" :fleet="fleet" :moves="moves" />
            <details v-if="fleet && node.shops" class="mt-2">
                <summary class="cursor-pointer">Domini sul nodo</summary>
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
                        >Trasferisci</Button
                    >
                </div>
            </details>
        </div>
        <div v-for="move in moves" :key="move.id" class="flex flex-wrap items-center gap-3 border-t py-2">
            <strong>{{ move.domain }}</strong>{{ move.source }} → {{ move.target }} · {{ labels[move.step] }}
            {{ move.paused ? '· Sospeso' : '' }}
            <div class="flex flex-wrap items-center gap-2 text-xs text-zinc-600">
                <template v-if="steps.includes(move.step)">
                    <progress
                        class="w-24 accent-mare-700"
                        :aria-label="'Fasi completate per ' + move.domain"
                        :max="steps.length - 1"
                        :value="steps.indexOf(move.step)"
                    />
                    <span>{{ steps.indexOf(move.step) }}/{{ steps.length - 1 }} fasi concluse</span>
                </template>
                <span>Durata {{ decimal.format(move.elapsedMs / 1000) }} s</span>
                <span v-if="move.archiveBytes" :title="move.archiveBytes + ' byte'"
                    >Archivio {{ decimal.format(move.archiveBytes / 1048576) }} MiB</span
                >
                <span v-else-if="move.estimateMiB">Stima origine {{ move.estimateMiB }} MiB</span>
                <span v-else>Dimensione non disponibile</span>
            </div>
            <Button
                v-if="move.paused"
                size="sm"
                :disabled="saving"
                @click="
                    action = 'resume';
                    password = '';
                    draft.id = move.id;
                    draft.domain = move.domain;
                    error = '';
                "
                >Riprendi</Button
            >
        </div>
        <form v-if="action" class="grid gap-3 rounded-lg bg-zinc-50 p-4" @submit.prevent="submit">
            <strong>{{
                action === 'update'
                    ? (approval ? 'Approva ' + approval.version + ' su ' : 'Controlla aggiornamenti su ') + draft.source
                    : action === 'node'
                      ? 'Impostazioni di ' + draft.source
                      : (action === 'resume' ? 'Riprendi il trasferimento di ' : 'Trasferisci ') + draft.domain
            }}</strong>
            <p v-if="action === 'update'" class="break-all">{{ approval?.digest }}</p>
            <template v-else-if="action === 'node'">
                <label
                    >Stato<select v-model="draft.status" class="form-field">
                        <option value="active">Operativo</option>
                        <option value="draining">In svuotamento</option>
                    </select></label
                >
                <label
                    >Canone mensile in centesimi<input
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
                    Il negozio resterà fermo durante la copia. Verifica prima pagamenti, importazioni e code. Dopo la
                    conferma della copia, l’origine resterà disattivata.
                </p>
                <label v-if="action === 'move'"
                    >Destinazione<select v-model="draft.target" required class="form-field">
                        <option value="">Scegli un VPS</option>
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
            <label
                >Password del proprietario<input
                    v-model="password"
                    class="form-field"
                    type="password"
                    autocomplete="current-password"
                    required
            /></label>
            <Alert v-if="error" tone="error">{{ error }}</Alert>
            <div class="flex gap-2">
                <button type="submit" class="rounded bg-mare-800 px-3 py-2 text-white" :disabled="saving || refreshing">
                    {{
                        action === 'update'
                            ? approval
                                ? 'Approva aggiornamento'
                                : 'Controlla'
                            : action === 'node'
                              ? 'Salva'
                              : 'Conferma trasferimento'
                    }}</button
                ><Button
                    variant="secondary"
                    :disabled="saving"
                    @click="
                        action = undefined;
                        password = '';
                    "
                    >Annulla</Button
                >
            </div>
        </form>
    </Card>
</template>
