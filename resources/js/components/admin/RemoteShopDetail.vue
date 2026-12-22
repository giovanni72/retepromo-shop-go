<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue';
import type { FleetRow } from '../../composables/fleetDirectory';
import { fleetStatus, rowIssues } from '../../composables/shopNetwork';
import RemoteShop, { type RemoteAction as CommandAction } from './RemoteShop.vue';
import ShopContract from './ShopContract.vue';
import ShopHeader from './ShopHeader.vue';
import Button from '../Button.vue';
import PropertyGroup from '../PropertyGroup.vue';
import PropertyRow from '../PropertyRow.vue';

const props = defineProps<{
    row: FleetRow;
    nodeName: string;
    labels: Record<string, string>;
    available: string[];
    movable: boolean;
}>();
const emit = defineEmits<{ changed: []; transfer: [] }>();

type RemoteAction = CommandAction | 'contract';
const action = ref<RemoteAction>();
const panel = ref<HTMLElement>();
watch(
    () => props.row.reference,
    () => {
        action.value = undefined;
    },
);
async function run(next: RemoteAction) {
    action.value = next;
    await nextTick();
    panel.value?.scrollIntoView({ block: 'nearest' });
    panel.value?.querySelector<HTMLElement>('input, select')?.focus({ preventScroll: true });
}

const issues = computed(() => rowIssues(props.row));
const manageable = computed(() => !props.row.stale && !props.row.moving && !!props.row.reference);
const storefronts: Record<string, string> = { '': 'Aperta', maintenance: 'In manutenzione', suspended: 'Sospesa' };
const mib = (n: number) => (n / 1048576).toLocaleString('it-IT', { maximumFractionDigits: 2 }) + ' MiB';
const date = (v: string | null | undefined) =>
    v && !v.startsWith('0001') ? new Date(v).toLocaleString('it-IT', { dateStyle: 'short', timeStyle: 'short' }) : '—';
const traffic = computed(() => {
    const load = props.row.load;
    if (!load || load.end.startsWith('0001')) return 'In attesa';
    const p95 = load.requests ? ' · P95 ' + (load.p95 / 1000).toFixed(1) + ' ms' : '';
    return load.requests + ' in 30 s · ' + load.rejected + ' rifiutate' + p95;
});
</script>

<template>
    <article
        :id="'shop-' + row.reference"
        tabindex="-1"
        class="scroll-mt-24 pb-6 outline-none"
        :aria-label="'Dettaglio di ' + (row.name || row.domain)"
    >
        <ShopHeader :name="row.name" :domain="row.domain" :url="row.url" :issues="issues">
            <Button size="sm" variant="secondary" :disabled="!manageable" @click="run('check')"
                >Verifica servizi</Button
            >
            <Button size="sm" variant="secondary" :disabled="!manageable" @click="run('restart')"
                >Riavvia negozio</Button
            >
            <Button icon="external" size="sm" :disabled="!manageable" @click="run('support')"
                >Entra in assistenza</Button
            >
        </ShopHeader>

        <p v-if="!manageable" class="border-b border-zinc-200 px-4 py-2 text-zinc-600">
            {{
                row.moving
                    ? 'Gestione sospesa durante il trasferimento.'
                    : 'Gestione disponibile quando il nodo torna raggiungibile.'
            }}
        </p>
        <div v-else-if="action" ref="panel" class="border-b border-zinc-200 bg-zinc-50 p-4">
            <template v-if="action === 'contract'">
                <Button size="sm" variant="secondary" @click="action = undefined">Chiudi contratto</Button>
                <ShopContract
                    :key="row.node + row.reference + row.generation + '-' + row.contract.version"
                    :store="{
                        ...row,
                        nodeId: row.node,
                        modules: row.modules ?? [],
                        stripeConfigured: !!row.stripeConfigured,
                    }"
                    :labels="labels"
                    :plans="[]"
                    :available="available"
                />
            </template>
            <RemoteShop
                v-else
                :key="row.node + row.reference + row.generation"
                v-model:action="action"
                :shop="row"
                :labels="labels"
                :available="available"
                @changed="emit('changed')"
                @close="action = undefined"
            />
        </div>

        <PropertyGroup title="Cliente">
            <PropertyRow label="Proprietario">
                {{ row.email || '—' }}
                <template v-if="row.status === 'setup' || row.status === 'assisted'" #actions>
                    <Button
                        v-if="row.status === 'setup'"
                        size="sm"
                        variant="secondary"
                        :disabled="!manageable"
                        @click="run('setup')"
                        >Invia invito o codice</Button
                    >
                    <Button v-else size="sm" variant="secondary" :disabled="!manageable" @click="run('handover')"
                        >Consegna al cliente</Button
                    >
                </template>
            </PropertyRow>
            <PropertyRow label="Piano">
                {{ row.contract.plan || 'Nessun piano' }} · {{ row.commercial || 'Da assegnare' }}
                {{ row.contract.ends }}
                <template #actions>
                    <Button size="sm" variant="secondary" :disabled="!manageable" @click="run('contract')"
                        >Contratto e quota</Button
                    >
                </template>
            </PropertyRow>
            <PropertyRow label="Assistenza">
                Sessione di 45 minuti al massimo
                <template #actions>
                    <Button size="sm" variant="secondary" :disabled="!manageable" @click="run('revoke')"
                        >Revoca assistenza</Button
                    >
                </template>
            </PropertyRow>
        </PropertyGroup>

        <PropertyGroup title="Servizio">
            <PropertyRow label="Stato">
                {{ fleetStatus(row) }}
                <template #actions>
                    <Button size="sm" variant="secondary" :disabled="!manageable" @click="run('history')"
                        >Storico e migrazioni</Button
                    >
                </template>
            </PropertyRow>
            <PropertyRow label="Vetrina">
                {{ storefronts[row.storefront] ?? row.storefront }}
                <template #actions>
                    <Button size="sm" variant="secondary" :disabled="!manageable" @click="run('storefront')"
                        >Cambia stato</Button
                    >
                </template>
            </PropertyRow>
            <PropertyRow label="Rendering SSR">
                {{ row.ssrMode === 'on' ? 'Attivo' : row.ssrMode === 'off' ? 'Disattivato' : 'Eredita' }} ·
                {{ row.rendering?.state ?? 'Stato sconosciuto' }}
                <span v-if="row.rendering">
                    · Media {{ row.rendering.meanMS }} ms · Fallback {{ row.rendering.fallbacks }}</span
                >
                <template #actions
                    ><Button size="sm" variant="secondary" :disabled="!manageable" @click="run('ssr')"
                        >Configura SSR</Button
                    ></template
                ></PropertyRow
            >
            <PropertyRow label="Moduli">
                {{ (row.modules ?? []).map((id) => labels[id] ?? id).join(', ') || 'Solo funzioni base' }}
                <template #actions>
                    <Button size="sm" variant="secondary" :disabled="!manageable" @click="run('modules')"
                        >Gestisci moduli</Button
                    >
                </template>
            </PropertyRow>
            <PropertyRow label="Spazio media">
                {{ row.space ? mib(row.space.used) : '—' }}
                <template v-if="row.space?.limit"> su {{ mib(row.space.limit) }}</template>
            </PropertyRow>
        </PropertyGroup>

        <PropertyGroup title="Infrastruttura">
            <PropertyRow label="Nodo">
                {{ nodeName }} · {{ row.release }} · gen. {{ row.generation || '—' }}
                <template v-if="movable" #actions>
                    <Button size="sm" variant="secondary" @click="emit('transfer')">Trasferisci</Button>
                </template>
            </PropertyRow>
            <PropertyRow label="Ultimo backup">
                {{ date(row.backup) }}
                <template #actions>
                    <Button size="sm" variant="secondary" :disabled="!manageable" @click="run('backup')"
                        >Crea backup</Button
                    >
                </template>
            </PropertyRow>
            <PropertyRow label="Ultima lettura">
                {{ date(row.seen) }}
            </PropertyRow>
        </PropertyGroup>

        <PropertyGroup v-if="row.load" title="Carico">
            <PropertyRow label="Richieste">{{ traffic }}</PropertyRow>
            <PropertyRow label="Database"
                >{{ mib(row.load.database) }} · {{ row.load.connections }} connessioni</PropertyRow
            >
            <PropertyRow label="Lavori">
                {{ row.load.jobs }} in coda ·
                <span :class="{ 'text-red-700': row.load.failed }">{{ row.load.failed }} falliti</span> ·
                {{ row.load.imports }} importazioni
            </PropertyRow>
            <PropertyRow label="Ordini 24 h">{{ row.load.orders }}</PropertyRow>
            <PropertyRow label="Rilevato il">{{ date(row.load.at) }}</PropertyRow>
        </PropertyGroup>
    </article>
</template>
