<script setup lang="ts">
import ShopInvitations from './ShopInvitations.vue';
import { computed, ref, watch } from 'vue';
import type { Store } from '../../composables/shopProvisioning';
import { storeIssues } from '../../composables/shopNetwork';
import ShopContract from './ShopContract.vue';
import StorefrontState from './StorefrontState.vue';
import ShopManagement from './ShopManagement.vue';
import ShopDatabaseHistory from './ShopDatabaseHistory.vue';
import ShopHeader from './ShopHeader.vue';
import Tabs, { type TabItem } from '../Tabs.vue';
import Alert from '../Alert.vue';
import Badge from '../Badge.vue';
import Button from '../Button.vue';
import Card from '../Card.vue';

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
}>();
const emit = defineEmits<{
    back: [];
    action: [ShopAction];
    refresh: [];
    removed: [backup: string];
    assigned: [state: Partial<Store>];
}>();

const section = defineModel<string>('section', { default: 'generale' });
const history = ref(false);
watch(
    () => props.store.reference,
    () => {
        history.value = false;
    },
);
const live = computed(() => !props.store.removal && ['active', 'assisted'].includes(props.store.status));
const issues = computed(() => storeIssues(props.store).filter((issue) => issue.tone !== 'info'));
const sections = computed<TabItem[]>(() =>
    props.store.removal
        ? [
              { id: 'generale', label: 'Generale', icon: 'home' },
              { id: 'gestione', label: 'Moduli ed eliminazione', icon: 'settings' },
          ]
        : [
              { id: 'generale', label: 'Generale', icon: 'home' },
              { id: 'contratto', label: 'Contratto', icon: 'card' },
              { id: 'vetrina', label: 'Vetrina', icon: 'shopping-cart' },
              {
                  id: 'database',
                  label: 'Database',
                  icon: 'layers',
                  indicator: props.store.database.failure ? 'error' : undefined,
              },
              { id: 'accessi', label: 'Assistenza e accessi', icon: 'login' },
              { id: 'gestione', label: 'Moduli e azioni', icon: 'settings' },
          ],
);
const statuses = {
    setup: 'Da configurare',
    assisted: 'Da consegnare',
    active: 'Configurato',
    unavailable: 'Non disponibile',
};
function checkedAt(value?: string) {
    if (!value) return '';
    return new Date(value).toLocaleString('it-IT', { dateStyle: 'short', timeStyle: 'short', timeZone: 'Europe/Rome' });
}
</script>

<template>
    <article
        :id="'shop-' + store.reference"
        tabindex="-1"
        class="grid scroll-mt-24 gap-5 text-sm outline-none"
        :aria-label="'Dettaglio di ' + store.name"
    >
        <ShopHeader :name="store.name" :domain="store.domain" :url="store.url" :node="nodeName" @back="emit('back')">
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

        <div :id="'shop-operation-' + store.reference" class="contents" />

        <Alert v-if="issues.length" :tone="issues.some((issue) => issue.tone === 'error') ? 'error' : 'warning'">
            {{ issues.map((issue) => issue.text).join(' · ') }}
        </Alert>

        <Tabs v-model="section" :label="'Sezioni di ' + store.name" :items="sections">
            <template #panel-generale>
                <Card>
                    <dl class="grid gap-x-6 gap-y-5 sm:grid-cols-2 xl:grid-cols-3">
                        <div class="min-w-0">
                            <dt class="text-xs text-zinc-600">Proprietario</dt>
                            <dd class="mt-1 font-medium break-all text-zinc-900">{{ store.email }}</dd>
                        </div>
                        <div class="min-w-0">
                            <dt class="text-xs text-zinc-600">Piano</dt>
                            <dd class="mt-1 font-medium text-zinc-900">
                                {{ store.contract.plan || 'Nessun piano' }}
                                <span class="block text-xs font-normal text-zinc-600"
                                    >{{ store.commercial || 'Contratto da assegnare' }} {{ store.contract.ends }}</span
                                >
                            </dd>
                        </div>
                        <div class="min-w-0">
                            <dt class="text-xs text-zinc-600">Creato il</dt>
                            <dd class="mt-1 font-medium text-zinc-900">
                                {{ new Date(store.createdAt).toLocaleDateString('it-IT') }}
                                <span v-if="store.deliveredAt" class="block text-xs font-normal text-zinc-600"
                                    >Allestimento concluso il
                                    {{ new Date(store.deliveredAt).toLocaleDateString('it-IT') }}</span
                                >
                            </dd>
                        </div>
                        <div class="min-w-0">
                            <dt class="text-xs text-zinc-600">Moduli</dt>
                            <dd class="mt-1 flex flex-wrap gap-1.5">
                                <Badge v-for="id in store.modules" :key="id" variant="cielo">{{
                                    labels[id] ?? id
                                }}</Badge>
                                <span v-if="!store.modules.length" class="text-zinc-700">Solo funzioni base</span>
                            </dd>
                        </div>
                        <div v-if="live" class="min-w-0">
                            <dt class="text-xs text-zinc-600">Invio email</dt>
                            <dd class="mt-1 grid justify-items-start gap-1">
                                <span
                                    class="font-medium"
                                    :class="store.smtpReady ? 'text-green-800' : 'text-amber-800'"
                                    >{{
                                        !store.healthAt
                                            ? 'In verifica'
                                            : store.smtpReady
                                              ? 'SMTP configurato'
                                              : 'Da configurare'
                                    }}</span
                                >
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
                        <div v-if="store.status !== 'unavailable'" class="min-w-0">
                            <dt class="text-xs text-zinc-600">Servizi</dt>
                            <dd class="mt-1 grid justify-items-start gap-1.5">
                                <span v-if="checkError === store.reference" role="alert" class="text-red-700"
                                    >Verifica non riuscita</span
                                >
                                <span v-else class="text-xs text-zinc-600">{{
                                    store.healthAt
                                        ? 'Ultima verifica · ' + checkedAt(store.healthAt)
                                        : 'Prima verifica in attesa'
                                }}</span>
                                <Button size="sm" variant="secondary" :disabled="!!checking" @click="emit('refresh')">{{
                                    checking === store.reference ? 'Verifica in corso…' : 'Verifica servizi'
                                }}</Button>
                            </dd>
                        </div>
                    </dl>
                </Card>
            </template>

            <template v-if="!store.removal" #panel-contratto>
                <Card title="Cliente e piano" icon="card">
                    <ShopContract
                        :key="store.reference + store.contract.version"
                        :store="store"
                        :labels="labels"
                        :plans="plans"
                    />
                </Card>
            </template>

            <template v-if="!store.removal" #panel-vetrina>
                <Card title="Stato della vetrina" icon="shopping-cart">
                    <StorefrontState
                        :key="store.storefront"
                        :store="store"
                        @changed="emit('assigned', { storefront: $event })"
                    />
                </Card>
            </template>

            <template v-if="!store.removal" #panel-database>
                <div class="grid gap-5">
                    <Card title="Database del negozio" icon="layers">
                        <p class="font-medium" :class="store.database.failure ? 'text-red-700' : 'text-green-800'">
                            {{
                                store.database.failure
                                    ? 'Verifica richiesta'
                                    : store.database.added
                                      ? 'Aggiornato all’avvio'
                                      : 'In linea'
                            }}
                        </p>
                        <p class="text-xs text-zinc-600">
                            <template v-if="!store.database.failure || store.database.applied"
                                >{{ store.database.applied }}/{{ target }} migrazioni<template
                                    v-if="store.database.added"
                                >
                                    (+{{ store.database.added }})</template
                                >
                                · </template
                            >Controllo del
                            <time :datetime="store.database.checkedAt">{{ checkedAt(store.database.checkedAt) }}</time>
                        </p>
                        <p v-if="store.database.failure" class="break-words text-red-700">
                            {{ store.database.failure }}
                        </p>
                        <p v-if="store.database.next" class="text-xs break-all">
                            Da applicare · {{ store.database.next }}
                        </p>
                        <p v-if="store.database.backup" class="text-xs break-all text-zinc-600">
                            Backup verificato · {{ store.database.backup }}
                        </p>
                        <Button v-if="!history" size="sm" variant="text" class="w-fit" @click="history = true"
                            >Storico aggiornamenti</Button
                        >
                    </Card>
                    <ShopDatabaseHistory
                        v-if="history"
                        :initial-domain="store.domain"
                        :domains="domains"
                        @close="history = false"
                    />
                </div>
            </template>

            <template v-if="!store.removal" #panel-accessi>
                <div class="grid gap-4 lg:grid-cols-2">
                    <Card
                        title="Assistenza"
                        description="Accesso temporaneo al pannello del negozio, registrato nello storico."
                        icon="login"
                    >
                        <p v-if="!live" class="text-zinc-600">
                            Disponibile quando il negozio è configurato o in allestimento assistito.
                        </p>
                        <p v-else class="text-zinc-700">
                            La sessione dura al massimo 45 minuti. Un nuovo accesso sostituisce il precedente.
                        </p>
                        <div v-if="live" class="flex flex-wrap gap-2">
                            <Button
                                icon="external"
                                size="sm"
                                :disabled="busy"
                                :aria-label="'Entra in assistenza in ' + store.name + ' (nuova scheda)'"
                                @click="emit('action', 'assist-open')"
                                >Entra in assistenza</Button
                            >
                            <Button
                                size="sm"
                                variant="secondary"
                                :disabled="busy"
                                @click="emit('action', 'assist-revoke')"
                                >Revoca assistenza</Button
                            >
                        </div>
                    </Card>
                    <Card
                        title="Consegna al cliente"
                        description="Credenziali iniziali e codici monouso per il proprietario."
                        icon="envelope"
                    >
                        <ShopInvitations :domain="store.domain" :revision="invitationRevision" />
                        <template v-if="store.status === 'setup' || store.status === 'assisted'">
                            <p class="text-zinc-700">
                                {{
                                    store.status === 'assisted'
                                        ? 'Quando il negozio è pronto invia l’invito o genera il codice di consegna. il cliente sceglierà la sua password.'
                                        : 'Il cliente non ha ancora completato il setup. Puoi inviare un nuovo invito o generare un codice manuale.'
                                }}
                            </p>
                            <div class="flex flex-wrap gap-2">
                                <Button
                                    v-if="store.status === 'assisted'"
                                    size="sm"
                                    :disabled="busy"
                                    @click="emit('action', 'credentials')"
                                    >Mostra credenziali</Button
                                >
                                <Button
                                    size="sm"
                                    variant="secondary"
                                    :disabled="busy"
                                    @click="emit('action', 'code')"
                                    >{{
                                        store.status === 'assisted'
                                            ? 'Consegna al cliente'
                                            : 'Invia o reinvia invito / codice'
                                    }}</Button
                                >
                            </div>
                        </template>
                        <p v-else class="text-zinc-600">Il negozio è già stato consegnato al proprietario.</p>
                        <a
                            :href="store.url + '/admin/login'"
                            target="_blank"
                            rel="noreferrer"
                            class="w-fit text-xs font-semibold text-mare-800 hover:underline"
                            >Pannello del negozio ↗</a
                        >
                    </Card>
                </div>
            </template>

            <template #panel-gestione>
                <div class="grid gap-4">
                    <Card
                        v-if="!store.removal"
                        title="Riavvio"
                        description="Solo questo negozio resterà brevemente non disponibile."
                        icon="refresh"
                    >
                        <Button
                            size="sm"
                            variant="secondary"
                            class="w-fit"
                            :disabled="busy"
                            @click="emit('action', 'restart')"
                            >Riavvia negozio</Button
                        >
                    </Card>
                    <Card
                        title="Moduli ed eliminazione"
                        description="La gestione dei moduli riavvia il negozio. L’eliminazione è definitiva."
                        icon="settings"
                    >
                        <ShopManagement
                            :store="store"
                            :available="available"
                            :labels="labels"
                            @assigned="emit('assigned', $event)"
                            @removed="emit('removed', $event)"
                        />
                    </Card>
                </div>
            </template>
        </Tabs>
    </article>
</template>
