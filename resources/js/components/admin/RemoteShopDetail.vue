<script setup lang="ts">
import { useRegionalFormat } from '../../composables/regionalFormat';
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';

import { computed, nextTick, ref, watch } from 'vue';
import type { FleetRow } from '../../composables/fleetDirectory';
import { commercialLabel, fleetStatus, rowIssues } from '../../composables/shopNetwork';
import RemoteShop, { type RemoteAction as CommandAction } from './RemoteShop.vue';
import ShopAI from './ShopAI.vue';
import ShopContract from './ShopContract.vue';
import ShopHeader from './ShopHeader.vue';
import Button from '../Button.vue';
import PropertyGroup from '../PropertyGroup.vue';
import PropertyRow from '../PropertyRow.vue';
const formats = useRegionalFormat();

const tr = useInterfaceLanguage(messagesIT);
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
const aiOpen = ref(false);
const panel = ref<HTMLElement>();
watch(
    () => props.row.reference,
    () => {
        action.value = undefined;
        aiOpen.value = false;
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
const storefronts: Record<string, string> = {
    '': tr('Aperta', 'Open storefront'),
    maintenance: tr('In manutenzione', 'Under maintenance'),
    suspended: tr('Sospesa', 'Suspended'),
};
const mib = (n: number) => (n / 1048576).toLocaleString(formats.locale.value, { maximumFractionDigits: 2 }) + ' MiB';
const date = (v: string | null | undefined) =>
    v && !v.startsWith('0001')
        ? new Date(v).toLocaleString(formats.locale.value, {
              dateStyle: 'short',
              timeStyle: 'short',
              timeZone: formats.zone.value,
          })
        : '—';
const traffic = computed(() => {
    const load = props.row.load;
    if (!load || load.end.startsWith('0001')) return tr('Pending');
    const p95 = load.requests ? ' · P95 ' + (load.p95 / 1000).toFixed(1) + ' ms' : '';
    return load.requests + ' in 30 s · ' + load.rejected + ' rifiutate' + p95;
});
</script>

<template>
    <article
        :id="'shop-' + row.reference"
        tabindex="-1"
        class="scroll-mt-24 pb-6 outline-none"
        :aria-label="tr('Dettaglio di', 'Details of') + ' ' + (row.name || row.domain)"
    >
        <ShopHeader :name="row.name" :domain="row.domain" :url="row.url" :issues="issues">
            <Button size="sm" variant="secondary" :disabled="!manageable" @click="run('check')">{{
                tr('Verification of services')
            }}</Button>
            <Button size="sm" variant="secondary" :disabled="!manageable" @click="run('restart')">{{
                tr('Restart shop')
            }}</Button>
            <Button icon="external" size="sm" :disabled="!manageable" @click="run('support')">{{
                tr('Get in assistance')
            }}</Button>
        </ShopHeader>

        <p v-if="!manageable" class="border-b border-zinc-200 px-4 py-2 text-zinc-600">
            {{
                row.moving
                    ? tr('Management suspended during transfer.')
                    : tr('Management available when the node is accessible.')
            }}
        </p>
        <div v-else-if="action" ref="panel" class="border-b border-zinc-200 bg-zinc-50 p-4">
            <template v-if="action === 'contract'">
                <Button size="sm" variant="secondary" @click="action = undefined">{{ tr('Close contract') }}</Button>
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

        <PropertyGroup :title="tr('Customer')">
            <PropertyRow :label="tr('Owner')">
                {{ row.email || '—' }}
                <template v-if="row.status === 'setup' || row.status === 'assisted'" #actions>
                    <Button
                        v-if="row.status === 'setup'"
                        size="sm"
                        variant="secondary"
                        :disabled="!manageable"
                        @click="run('setup')"
                        >{{ tr('Send invitation or code') }}</Button
                    >
                    <Button v-else size="sm" variant="secondary" :disabled="!manageable" @click="run('handover')">{{
                        tr('Delivery to customer')
                    }}</Button>
                </template>
            </PropertyRow>
            <PropertyRow :label="tr('Plan')">
                {{ row.contract.plan || tr('Nessun piano', 'No plan') }} ·
                {{ commercialLabel(row.commercial || 'Da assegnare') }}
                {{ row.contract.ends }}
                <template #actions>
                    <Button size="sm" variant="secondary" :disabled="!manageable" @click="run('contract')">{{
                        tr('Contract and quota')
                    }}</Button>
                </template>
            </PropertyRow>
            <PropertyRow :label="tr('Support')">
                {{ tr('45 minutes maximum session') }}
                <template #actions>
                    <Button size="sm" variant="secondary" :disabled="!manageable" @click="run('revoke')">{{
                        tr('Revoca assistance')
                    }}</Button>
                </template>
            </PropertyRow>
        </PropertyGroup>

        <PropertyGroup :title="tr('Service')">
            <PropertyRow :label="tr('Status')">
                {{ fleetStatus(row) }}
                <template #actions>
                    <Button size="sm" variant="secondary" :disabled="!manageable" @click="run('history')">{{
                        tr('History and migration')
                    }}</Button>
                </template>
            </PropertyRow>
            <PropertyRow :label="tr('Storefront')">
                {{ storefronts[row.storefront] ?? row.storefront }}
                <template #actions>
                    <Button size="sm" variant="secondary" :disabled="!manageable" @click="run('storefront')">{{
                        tr('Changes')
                    }}</Button>
                </template>
            </PropertyRow>
            <PropertyRow :label="tr('Rendering SSR', 'SSR rendering')">
                {{ row.ssrMode === 'on' ? tr('Active') : row.ssrMode === 'off' ? tr('Inactive') : tr('Inherit') }} ·
                {{ row.rendering?.state ?? tr('Stato sconosciuto', 'Unknown status') }}
                <span v-if="row.rendering">
                    · Media {{ row.rendering.meanMS }} ms · Fallback {{ row.rendering.fallbacks }}</span
                >
                <template #actions
                    ><Button size="sm" variant="secondary" :disabled="!manageable" @click="run('ssr')">{{
                        tr('Configure SSR')
                    }}</Button></template
                ></PropertyRow
            >
            <PropertyRow :label="tr('Modules')">
                {{
                    (row.modules ?? []).map((id) => labels[id] ?? id).join(', ') ||
                    tr('Solo funzioni base', 'Core features only')
                }}
                <template #actions>
                    <Button size="sm" variant="secondary" :disabled="!manageable" @click="run('modules')">{{
                        tr('Manage modules')
                    }}</Button>
                </template>
            </PropertyRow>
            <ShopAI
                v-if="manageable && row.modules?.includes('ai-assistant')"
                :key="row.node + row.reference + row.generation + ':' + row.revision"
                :store="row"
                :node="row.node"
                :generation="row.generation"
                :open="aiOpen"
                @toggle="aiOpen = !aiOpen"
            />
            <PropertyRow :label="tr('Media storage')">
                {{ row.space ? mib(row.space.used) : '—' }}
                <template v-if="row.space?.limit"> {{ tr('of') }} {{ mib(row.space.limit) }}</template>
            </PropertyRow>
        </PropertyGroup>

        <PropertyGroup :title="tr('Infrastructure')">
            <PropertyRow :label="tr('Node')">
                {{ nodeName }} · {{ row.release }} · gen. {{ row.generation || '—' }}
                <template v-if="movable" #actions>
                    <Button size="sm" variant="secondary" @click="emit('transfer')">{{ tr('Transfers') }}</Button>
                </template>
            </PropertyRow>
            <PropertyRow :label="tr('Last backup')">
                {{ date(row.backup) }}
                <template #actions>
                    <Button size="sm" variant="secondary" :disabled="!manageable" @click="run('backup')">{{
                        tr('Create backup')
                    }}</Button>
                </template>
            </PropertyRow>
            <PropertyRow :label="tr('Last reading')">
                {{ date(row.seen) }}
            </PropertyRow>
        </PropertyGroup>

        <PropertyGroup v-if="row.load" :title="tr('Loading')">
            <PropertyRow :label="tr('Requests')">{{ traffic }}</PropertyRow>
            <PropertyRow label="Database"
                >{{ mib(row.load.database) }} · {{ row.load.connections }}
                {{ tr('connections connections') }}</PropertyRow
            >
            <PropertyRow :label="tr('Jobs')">
                {{ row.load.jobs }} {{ tr('in the tail ·') }}
                <span :class="{ 'text-red-700': row.load.failed }">{{ row.load.failed }} {{ tr('failed') }}</span> ·
                {{ row.load.imports }} {{ tr('imports') }}
            </PropertyRow>
            <PropertyRow :label="tr('Orders 24 h')">{{ row.load.orders }}</PropertyRow>
            <PropertyRow :label="tr('Relevated the')">{{ date(row.load.at) }}</PropertyRow>
        </PropertyGroup>
    </article>
</template>
