<script setup lang="ts">
import { useRegionalFormat } from '../../composables/regionalFormat';
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';

import { computed } from 'vue';
import type { Store } from '../../composables/shopProvisioning';
import { commercialLabel, storeIssues } from '../../composables/shopNetwork';
import ShopAI from './ShopAI.vue';
import ShopContract from './ShopContract.vue';
import ShopDatabaseHistory from './ShopDatabaseHistory.vue';
import ShopHeader from './ShopHeader.vue';
import ShopInvitations from './ShopInvitations.vue';
import ShopManagement from './ShopManagement.vue';
import ShopRendering from './ShopRendering.vue';
import StorefrontState from './StorefrontState.vue';
import Button from '../Button.vue';
import PropertyGroup from '../PropertyGroup.vue';
import PropertyRow from '../PropertyRow.vue';
const formats = useRegionalFormat();

const tr = useInterfaceLanguage(messagesIT);
export type ShopAction = 'assist-open' | 'assist-revoke' | 'credentials' | 'code' | 'restart';
const props = defineProps<{
    invitationRevision: number;
    store: Store;
    nodeName: string;
    labels: Record<string, string>;
    available: string[];
    plans: string[];
    target: number;
    busy: boolean;
    checking: string;
    checkError: string;
    domains: string[];
    backup: string;
    movable: boolean;
}>();
const emit = defineEmits<{
    action: [ShopAction];
    refresh: [];
    backup: [];
    transfer: [];
    removed: [backup: string];
    assigned: [state: Partial<Store>];
}>();

const section = defineModel<string>('section', { default: 'generale' });
const live = computed(() => !props.store.removal && ['active', 'assisted'].includes(props.store.status));
const pending = computed(() => ['setup', 'assisted'].includes(props.store.status));
const issues = computed(() => storeIssues(props.store));
const statuses = {
    setup: tr('Da configurare', 'To set up'),
    assisted: tr('Da consegnare', 'To hand over'),
    active: tr('Configurato', 'Configured'),
    unavailable: tr('Non disponibile', 'Unavailable'),
};
const storefronts = {
    '': tr('Aperta', 'Open storefront'),
    maintenance: tr('In manutenzione', 'Under maintenance'),
    suspended: tr('Sospesa', 'Suspended'),
};
const mail = computed(() => {
    if (!props.store.healthAt) return tr('In Verification');
    return props.store.smtpReady ? 'SMTP configurato' : tr('To set up');
});
const checking = computed(() => props.checking === props.store.reference);

function toggle(id: string) {
    section.value = section.value === id ? 'generale' : id;
}
function dateTime(value?: string) {
    if (!value) return '—';
    return new Date(value).toLocaleString(formats.locale.value, {
        dateStyle: 'short',
        timeStyle: 'short',
        timeZone: formats.zone.value,
    });
}
</script>

<template>
    <article
        :id="'shop-' + store.reference"
        tabindex="-1"
        class="scroll-mt-24 pb-6 outline-none"
        :aria-label="tr('Dettaglio di', 'Details of') + ' ' + store.name"
    >
        <ShopHeader :name="store.name" :domain="store.domain" :url="store.url" :issues="issues">
            <template v-if="!store.removal">
                <Button
                    v-if="store.status !== 'unavailable'"
                    size="sm"
                    variant="secondary"
                    :disabled="!!props.checking"
                    @click="emit('refresh')"
                    >{{ checking ? tr('Check in progress…') : tr('Verification of services') }}</Button
                >
                <Button size="sm" variant="secondary" :disabled="busy" @click="emit('action', 'restart')">{{
                    tr('Restart shop')
                }}</Button>
            </template>
            <Button
                v-if="live"
                icon="external"
                size="sm"
                :disabled="busy"
                :aria-label="
                    tr('Entra in assistenza in', 'Open support session in') +
                    ' ' +
                    store.name +
                    ' (' +
                    tr('nuova scheda', 'new tab') +
                    ')'
                "
                @click="emit('action', 'assist-open')"
                >{{ tr('Get in assistance') }}</Button
            >
        </ShopHeader>

        <div :id="'shop-operation-' + store.reference" class="p-4 empty:hidden" />

        <PropertyGroup :title="tr('Customer')">
            <PropertyRow :label="tr('Owner')" :open="section === 'accessi'">
                {{ store.email }}
                <template v-if="!store.removal" #actions>
                    <Button
                        v-if="store.status === 'assisted'"
                        size="sm"
                        variant="secondary"
                        :disabled="busy"
                        @click="emit('action', 'credentials')"
                        >{{ tr('Show Credentials') }}</Button
                    >
                    <Button
                        v-if="pending"
                        size="sm"
                        variant="secondary"
                        :disabled="busy"
                        @click="emit('action', 'code')"
                        >{{
                            store.status === 'assisted' ? tr('Delivery to customer') : tr('Send invitation or code')
                        }}</Button
                    >
                    <Button
                        size="sm"
                        variant="secondary"
                        :aria-expanded="section === 'accessi'"
                        @click="toggle('accessi')"
                        >{{ tr('Historical invitations') }}</Button
                    >
                </template>
                <template #panel><ShopInvitations :domain="store.domain" :revision="invitationRevision" /></template>
            </PropertyRow>
            <PropertyRow :label="tr('Plan')" :open="section === 'contratto' && !store.removal">
                {{ store.contract.plan || tr('Nessun piano', 'No plan') }} ·
                {{ commercialLabel(store.commercial || 'Da assegnare') }}
                {{ store.contract.ends }}
                <template v-if="!store.removal" #actions>
                    <Button
                        size="sm"
                        variant="secondary"
                        :aria-expanded="section === 'contratto'"
                        @click="toggle('contratto')"
                        >{{ tr('Contract and quota') }}</Button
                    >
                </template>
                <template #panel>
                    <ShopContract
                        :available="available"
                        :key="store.reference + store.contract.version"
                        :store="store"
                        :labels="labels"
                        :plans="plans"
                    />
                </template>
            </PropertyRow>
            <PropertyRow v-if="live" :label="tr('Support')">
                {{ tr('45 minutes maximum session') }}
                <template #actions>
                    <Button size="sm" variant="secondary" :disabled="busy" @click="emit('action', 'assist-revoke')">{{
                        tr('Revoca assistance')
                    }}</Button>
                </template>
            </PropertyRow>
        </PropertyGroup>

        <PropertyGroup :title="tr('Service')">
            <PropertyRow :label="tr('Status')">
                {{ store.removal ? tr('Unexpected elimination') : statuses[store.status] }}
                <template #actions>
                    <a
                        :href="store.url + '/admin/login'"
                        target="_blank"
                        rel="noreferrer"
                        class="text-xs font-semibold text-mare-800 hover:underline"
                        >{{ tr('Shop panel ') }}</a
                    >
                </template>
            </PropertyRow>
            <PropertyRow v-if="store.status !== 'unavailable'" :label="tr('Last Verification')">
                <span v-if="checkError === store.reference" role="alert" class="text-red-700">{{
                    tr('Unsuccessful verification')
                }}</span>
                <template v-else>{{ store.healthAt ? dateTime(store.healthAt) : tr('Pending') }}</template>
            </PropertyRow>
            <PropertyRow v-if="!store.removal" :label="tr('Storefront')" :open="section === 'vetrina'">
                <span :class="store.storefront && 'text-amber-800'">{{ storefronts[store.storefront] }}</span>
                <template #actions>
                    <Button
                        size="sm"
                        variant="secondary"
                        :aria-expanded="section === 'vetrina'"
                        @click="toggle('vetrina')"
                        >{{ tr('Changes') }}</Button
                    >
                </template>
                <template #panel>
                    <StorefrontState
                        :key="store.storefront"
                        :store="store"
                        @changed="emit('assigned', { storefront: $event })"
                    />
                </template>
            </PropertyRow>
            <PropertyRow :label="tr('Rendering SSR', 'SSR rendering')" :open="section === 'ssr' && !store.removal">
                {{ store.ssrMode === 'on' ? tr('Active') : store.ssrMode === 'off' ? tr('Inactive') : tr('Inherit') }} ·
                {{ store.rendering?.state ?? tr('Stato sconosciuto', 'Unknown status') }}
                <span v-if="store.rendering">
                    · Media {{ store.rendering.meanMS }} ms · Fallback {{ store.rendering.fallbacks }}</span
                >
                <template v-if="!store.removal" #actions
                    ><Button size="sm" variant="secondary" @click="toggle('ssr')">{{
                        tr('Configure SSR')
                    }}</Button></template
                >
                <template #panel
                    ><ShopRendering
                        :key="store.reference + store.ssrMode"
                        :store="store"
                        @changed="emit('assigned', $event)" /></template
            ></PropertyRow>
            <PropertyRow :label="tr('Modules')" :open="section === 'gestione' && !store.removal">
                {{
                    store.modules.map((id) => labels[id] ?? id).join(', ') ||
                    tr('Solo funzioni base', 'Core features only')
                }}
                <template v-if="!store.removal" #actions>
                    <Button
                        size="sm"
                        variant="secondary"
                        :aria-expanded="section === 'gestione'"
                        @click="toggle('gestione')"
                        >{{ tr('Manage modules') }}</Button
                    >
                </template>
                <template #panel>
                    <ShopManagement
                        :key="store.reference"
                        action="modules"
                        :store="store"
                        :available="available"
                        :labels="labels"
                        @assigned="emit('assigned', $event)"
                        @close="section = 'generale'"
                    />
                </template>
            </PropertyRow>
            <PropertyRow v-if="live" :label="tr('Send email')">
                <span :class="store.healthAt && !store.smtpReady && 'text-amber-800'">{{ mail }}</span>
                <template #actions>
                    <a
                        :href="store.url + '/admin/settings/email'"
                        target="_blank"
                        rel="noreferrer"
                        class="text-xs font-semibold text-mare-800 hover:underline"
                        >{{ tr('Email Settings ') }}</a
                    >
                </template>
            </PropertyRow>
            <ShopAI
                v-if="!store.removal && store.modules.includes('ai-assistant') && available.includes('ai-assistant')"
                :key="store.reference + ':' + store.revision"
                :store="store"
                :open="section === 'ai'"
                @toggle="toggle('ai')"
            />
            <PropertyRow label="Database" :open="section === 'database'">
                <span :class="store.database.failure && 'text-red-700'">
                    <template v-if="!store.database.failure || store.database.applied"
                        >{{ store.database.applied }}/{{ target }} {{ tr('migration')
                        }}<template v-if="store.database.added"> (+{{ store.database.added }})</template></template
                    ><template v-else>{{ tr('Verification request') }}</template>
                </span>
                <p v-if="store.database.failure" class="text-red-700">{{ store.database.failure }}</p>
                <template #actions>
                    <Button
                        size="sm"
                        variant="secondary"
                        :aria-expanded="section === 'database'"
                        @click="toggle('database')"
                        >{{ tr('Historical updates') }}</Button
                    >
                </template>
                <template #panel>
                    <div class="grid gap-3">
                        <p>{{ tr('Control of') }} {{ dateTime(store.database.checkedAt) }}</p>
                        <p v-if="store.database.next" class="break-all">
                            {{ tr('To be applied ·') }} {{ store.database.next }}
                        </p>
                        <p v-if="store.database.backup" class="break-all">
                            {{ tr('Verified backup ·') }} {{ store.database.backup }}
                        </p>
                        <ShopDatabaseHistory
                            :key="store.reference"
                            :initial-domain="store.domain"
                            :domains="domains"
                            @close="section = 'generale'"
                        />
                    </div>
                </template>
            </PropertyRow>
        </PropertyGroup>

        <PropertyGroup :title="tr('Infrastructure')">
            <PropertyRow :label="tr('Node')">
                {{ nodeName }}
                <template v-if="movable" #actions>
                    <Button size="sm" variant="secondary" @click="emit('transfer')">{{ tr('Transfers') }}</Button>
                </template>
            </PropertyRow>
            <PropertyRow :label="tr('Last backup')">
                {{ backup ? dateTime(backup) : tr('No planned copy') }}
                <template v-if="!store.removal && store.status !== 'unavailable'" #actions>
                    <Button size="sm" variant="secondary" @click="emit('backup')">{{ tr('Create backup') }}</Button>
                </template>
            </PropertyRow>
            <PropertyRow :label="tr('Created on')">
                {{
                    new Date(store.createdAt).toLocaleDateString(formats.locale.value, { timeZone: formats.zone.value })
                }}
                <template v-if="store.deliveredAt">
                    {{ tr('· delivered the') }}
                    {{
                        new Date(store.deliveredAt).toLocaleDateString(formats.locale.value, {
                            timeZone: formats.zone.value,
                        })
                    }}</template
                >
            </PropertyRow>
            <PropertyRow :label="tr('Removal')" :open="section === 'elimina'">
                {{ store.removal ? tr('Incomplete') : tr('Definitive, with optional backup') }}
                <template #actions>
                    <Button
                        size="sm"
                        variant="danger-text"
                        :aria-expanded="section === 'elimina'"
                        @click="toggle('elimina')"
                        >{{ store.removal ? tr('Complete deletion') : tr('Delete store') }}</Button
                    >
                </template>
                <template #panel>
                    <ShopManagement
                        :key="store.reference"
                        action="deletions"
                        :store="store"
                        :available="available"
                        :labels="labels"
                        @removed="emit('removed', $event)"
                        @close="section = 'generale'"
                    />
                </template>
            </PropertyRow>
        </PropertyGroup>
    </article>
</template>
