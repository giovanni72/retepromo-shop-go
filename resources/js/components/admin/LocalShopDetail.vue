<script setup lang="ts">
import { computed } from 'vue';
import type { Store } from '../../composables/shopProvisioning';
import { storeIssues } from '../../composables/shopNetwork';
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
    setup: 'Da configurare',
    assisted: 'Da consegnare',
    active: 'Configurato',
    unavailable: 'Non disponibile',
};
const storefronts = { '': 'Aperta', maintenance: 'In manutenzione', suspended: 'Sospesa' };
const mail = computed(() => {
    if (!props.store.healthAt) return 'In verifica';
    return props.store.smtpReady ? 'SMTP configurato' : 'Da configurare';
});
const checking = computed(() => props.checking === props.store.reference);

function toggle(id: string) {
    section.value = section.value === id ? 'generale' : id;
}
function dateTime(value?: string) {
    if (!value) return '—';
    return new Date(value).toLocaleString('it-IT', { dateStyle: 'short', timeStyle: 'short', timeZone: 'Europe/Rome' });
}
</script>

<template>
    <article
        :id="'shop-' + store.reference"
        tabindex="-1"
        class="scroll-mt-24 pb-6 outline-none"
        :aria-label="'Dettaglio di ' + store.name"
    >
        <ShopHeader :name="store.name" :domain="store.domain" :url="store.url" :issues="issues">
            <template v-if="!store.removal">
                <Button
                    v-if="store.status !== 'unavailable'"
                    size="sm"
                    variant="secondary"
                    :disabled="!!props.checking"
                    @click="emit('refresh')"
                    >{{ checking ? 'Verifica in corso…' : 'Verifica servizi' }}</Button
                >
                <Button size="sm" variant="secondary" :disabled="busy" @click="emit('action', 'restart')"
                    >Riavvia negozio</Button
                >
            </template>
            <Button
                v-if="live"
                icon="external"
                size="sm"
                :disabled="busy"
                :aria-label="'Entra in assistenza in ' + store.name + ' (nuova scheda)'"
                @click="emit('action', 'assist-open')"
                >Entra in assistenza</Button
            >
        </ShopHeader>

        <div :id="'shop-operation-' + store.reference" class="p-4 empty:hidden" />

        <PropertyGroup title="Cliente">
            <PropertyRow label="Proprietario" :open="section === 'accessi'">
                {{ store.email }}
                <template v-if="!store.removal" #actions>
                    <Button
                        v-if="store.status === 'assisted'"
                        size="sm"
                        variant="secondary"
                        :disabled="busy"
                        @click="emit('action', 'credentials')"
                        >Mostra credenziali</Button
                    >
                    <Button
                        v-if="pending"
                        size="sm"
                        variant="secondary"
                        :disabled="busy"
                        @click="emit('action', 'code')"
                        >{{ store.status === 'assisted' ? 'Consegna al cliente' : 'Invia invito o codice' }}</Button
                    >
                    <Button
                        size="sm"
                        variant="secondary"
                        :aria-expanded="section === 'accessi'"
                        @click="toggle('accessi')"
                        >Storico inviti</Button
                    >
                </template>
                <template #panel><ShopInvitations :domain="store.domain" :revision="invitationRevision" /></template>
            </PropertyRow>
            <PropertyRow label="Piano" :open="section === 'contratto' && !store.removal">
                {{ store.contract.plan || 'Nessun piano' }} · {{ store.commercial || 'Da assegnare' }}
                {{ store.contract.ends }}
                <template v-if="!store.removal" #actions>
                    <Button
                        size="sm"
                        variant="secondary"
                        :aria-expanded="section === 'contratto'"
                        @click="toggle('contratto')"
                        >Contratto e quota</Button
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
            <PropertyRow v-if="live" label="Assistenza">
                Sessione di 45 minuti al massimo
                <template #actions>
                    <Button size="sm" variant="secondary" :disabled="busy" @click="emit('action', 'assist-revoke')"
                        >Revoca assistenza</Button
                    >
                </template>
            </PropertyRow>
        </PropertyGroup>

        <PropertyGroup title="Servizio">
            <PropertyRow label="Stato">
                {{ store.removal ? 'Eliminazione in sospeso' : statuses[store.status] }}
                <template #actions>
                    <a
                        :href="store.url + '/admin/login'"
                        target="_blank"
                        rel="noreferrer"
                        class="text-xs font-semibold text-mare-800 hover:underline"
                        >Pannello del negozio ↗</a
                    >
                </template>
            </PropertyRow>
            <PropertyRow v-if="store.status !== 'unavailable'" label="Ultima verifica">
                <span v-if="checkError === store.reference" role="alert" class="text-red-700"
                    >Verifica non riuscita</span
                >
                <template v-else>{{ store.healthAt ? dateTime(store.healthAt) : 'In attesa' }}</template>
            </PropertyRow>
            <PropertyRow v-if="!store.removal" label="Vetrina" :open="section === 'vetrina'">
                <span :class="store.storefront && 'text-amber-800'">{{ storefronts[store.storefront] }}</span>
                <template #actions>
                    <Button
                        size="sm"
                        variant="secondary"
                        :aria-expanded="section === 'vetrina'"
                        @click="toggle('vetrina')"
                        >Cambia stato</Button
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
            <PropertyRow label="Rendering SSR" :open="section === 'ssr' && !store.removal">
                {{ store.ssrMode === 'on' ? 'Attivo' : store.ssrMode === 'off' ? 'Disattivato' : 'Eredita' }} ·
                {{ store.rendering?.state ?? 'Stato sconosciuto' }}
                <span v-if="store.rendering">
                    · Media {{ store.rendering.meanMS }} ms · Fallback {{ store.rendering.fallbacks }}</span
                >
                <template v-if="!store.removal" #actions
                    ><Button size="sm" variant="secondary" @click="toggle('ssr')">Configura SSR</Button></template
                >
                <template #panel
                    ><ShopRendering
                        :key="store.reference + store.ssrMode"
                        :store="store"
                        @changed="emit('assigned', $event)" /></template
            ></PropertyRow>
            <PropertyRow label="Moduli" :open="section === 'gestione' && !store.removal">
                {{ store.modules.map((id) => labels[id] ?? id).join(', ') || 'Solo funzioni base' }}
                <template v-if="!store.removal" #actions>
                    <Button
                        size="sm"
                        variant="secondary"
                        :aria-expanded="section === 'gestione'"
                        @click="toggle('gestione')"
                        >Gestisci moduli</Button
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
            <PropertyRow v-if="live" label="Invio email">
                <span :class="store.healthAt && !store.smtpReady && 'text-amber-800'">{{ mail }}</span>
                <template #actions>
                    <a
                        :href="store.url + '/admin/settings/email'"
                        target="_blank"
                        rel="noreferrer"
                        class="text-xs font-semibold text-mare-800 hover:underline"
                        >Impostazioni email ↗</a
                    >
                </template>
            </PropertyRow>
            <PropertyRow label="Database" :open="section === 'database'">
                <span :class="store.database.failure && 'text-red-700'">
                    <template v-if="!store.database.failure || store.database.applied"
                        >{{ store.database.applied }}/{{ target }} migrazioni<template v-if="store.database.added">
                            (+{{ store.database.added }})</template
                        ></template
                    ><template v-else>Verifica richiesta</template>
                </span>
                <p v-if="store.database.failure" class="text-red-700">{{ store.database.failure }}</p>
                <template #actions>
                    <Button
                        size="sm"
                        variant="secondary"
                        :aria-expanded="section === 'database'"
                        @click="toggle('database')"
                        >Storico aggiornamenti</Button
                    >
                </template>
                <template #panel>
                    <div class="grid gap-3">
                        <p>Controllo del {{ dateTime(store.database.checkedAt) }}</p>
                        <p v-if="store.database.next" class="break-all">Da applicare · {{ store.database.next }}</p>
                        <p v-if="store.database.backup" class="break-all">
                            Backup verificato · {{ store.database.backup }}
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

        <PropertyGroup title="Infrastruttura">
            <PropertyRow label="Nodo">
                {{ nodeName }}
                <template v-if="movable" #actions>
                    <Button size="sm" variant="secondary" @click="emit('transfer')">Trasferisci</Button>
                </template>
            </PropertyRow>
            <PropertyRow label="Ultimo backup">
                {{ backup ? dateTime(backup) : 'Nessuna copia programmata' }}
                <template v-if="!store.removal && store.status !== 'unavailable'" #actions>
                    <Button size="sm" variant="secondary" @click="emit('backup')">Crea backup</Button>
                </template>
            </PropertyRow>
            <PropertyRow label="Creato il">
                {{ new Date(store.createdAt).toLocaleDateString('it-IT', { timeZone: 'Europe/Rome' }) }}
                <template v-if="store.deliveredAt">
                    · consegnato il
                    {{ new Date(store.deliveredAt).toLocaleDateString('it-IT', { timeZone: 'Europe/Rome' }) }}</template
                >
            </PropertyRow>
            <PropertyRow label="Eliminazione" :open="section === 'elimina'">
                {{ store.removal ? 'Da completare' : 'Definitiva, con backup facoltativo' }}
                <template #actions>
                    <Button
                        size="sm"
                        variant="danger-text"
                        :aria-expanded="section === 'elimina'"
                        @click="toggle('elimina')"
                        >{{ store.removal ? 'Completa eliminazione' : 'Elimina negozio' }}</Button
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
