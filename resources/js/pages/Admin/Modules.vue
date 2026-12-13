<script setup lang="ts">
import ModuleMount, { type ModuleExtension } from '../../components/ModuleMount.vue';
import { useAdminLanguage } from '../../composables/adminLanguage';
import ModelInput from '../../components/catalog/ModelInput.vue';
import { Head, Link, setLayoutProps } from '@inertiajs/vue3';
import { computed, ref, watch } from 'vue';

import Badge from '../../components/Badge.vue';
import Button from '../../components/Button.vue';
import Card from '../../components/Card.vue';
import FormField from '../../components/FormField.vue';
import ModulePublishers from '../../components/admin/ModulePublishers.vue';
import ModuleReadiness from '../../components/admin/ModuleReadiness.vue';
import { useAdminPermissions } from '../../composables/adminPermissions';
import { jsonRequest } from '../../types/requests';

const states = {
    not_installed: { label: 'Da installare', variant: 'sabbia' },
    disabled: { label: 'Disabilitato', variant: 'sabbia' },
    unavailable: { label: 'Servizio non raggiungibile', variant: 'secondary' },
    ready: { label: 'Operativo', variant: 'cielo' },
    embedded: { label: 'Integrato', variant: 'cielo' },
    unknown: { label: 'Stato sconosciuto', variant: 'secondary' },
} as const;

const modules = {
    stripe: {
        name: 'Stripe',
        description: 'Pagamenti con carta, verifica degli incassi e rimborsi.',
        href: '/admin/catalog/checkout-methods',
        action: 'Spedizioni e pagamenti',
    },
    'product-configurator': {
        name: 'Configuratore prodotti',
        description: 'Preventivi per prodotti con varianti, codici stampa e listini.',
        href: '',
        action: '',
    },
    'koala-import': {
        name: 'Importazione Koala',
        description: 'Prodotti, categorie, marchi e immagini dalla sorgente Koala.',
        href: '/admin/settings/koala',
        action: 'Impostazioni sorgente',
    },
} as const;

function moduleInfo(id: string) {
    if (id === 'stripe' || id === 'koala-import' || id === 'product-configurator') return modules[id];
    return {
        name: id,
        description: 'Modulo di pagamento online.',
        href: '/admin/catalog/checkout-methods',
        action: 'Spedizioni e pagamenti',
    };
}

const actions = {
    enable: 'Abilita',
    disable: 'Disabilita',
    restart: 'Riavvia',
    remove: 'Rimuovi',
    install: 'Installa',
    update: 'Aggiorna',
} as const;

const phases = {
    queued: 'Richiesta in coda',
    preparing: 'Verifica in corso',
    stopping: 'Arresto dei servizi',
    activating: 'Modifica del modulo',
    starting: 'Verifica dopo il riavvio',
    succeeded: 'Operazione completata',
    failed: 'Operazione non riuscita',
    recovery: 'Serve il ripristino sul server',
} as const;

type Proposal = {
    id: string;
    action: keyof typeof actions;
    digest: string;
    enabled: boolean;
};

type PackagePreview = {
    token: string;
    proposal: Proposal;
    version: string;
    current_version?: string;
    platform: string;
    signer_sha256: string;
};

type Inventory = {
    configuratorImpact?: { carts: number; groups: number };
    packages?: boolean;
    installation?: 'panel' | 'cli';
    retry?: { attempt: string };
    publishers?: { fingerprints: string[]; editable: boolean };
    registry: 'ready' | 'unconfigured' | 'invalid';
    readinessError?: boolean;
    modules: {
        id: string;
        version?: string;
        extension?: ModuleExtension;
        pricing_engine?: boolean;
        state: keyof typeof states;
        actions?: Proposal[];
        required?: boolean;
        readiness?: { id: string; digest: string; installation: string; required: boolean };
    }[];
    job?: { proposal: Proposal; phase: keyof typeof phases; incompatible?: boolean };
};

const props = defineProps<{ inventory: Inventory }>();
const inventory = ref(props.inventory);
watch(
    () => props.inventory,
    (value) => (inventory.value = value),
);

setLayoutProps({ title: 'Moduli' });
const can = useAdminPermissions();
const { locale } = useAdminLanguage();
const refreshing = ref(false);
const refreshError = ref('');
const selected = ref<Proposal>();
const selectedRetry = ref<{ attempt: string }>();
const packagePreview = ref<PackagePreview>();
const uploading = ref(false);
const uploadError = ref('');
const submission = ref<Proposal>();
const password = ref('');
const submitting = ref(false);
const error = ref('');
const operation = computed(() => {
    if (submission.value) return { proposal: submission.value, phase: 'queued' as const };
    return inventory.value.job;
});

const disablingConfigurator = computed(
    () => selected.value?.id === 'product-configurator' && selected.value.action === 'disable',
);
const impactPending = computed(
    () =>
        disablingConfigurator.value &&
        (refreshing.value || !!refreshError.value || !inventory.value.configuratorImpact),
);
function choose(proposal: Proposal) {
    selected.value = proposal;
    if (disablingConfigurator.value) void refresh();
    selectedRetry.value = undefined;
    packagePreview.value = undefined;
    password.value = '';
    error.value = '';
}

function chooseRetry() {
    const { retry, job } = inventory.value;
    if (!retry || job?.phase !== 'failed') return;
    choose(job.proposal);
    selectedRetry.value = retry;
}

function cancel() {
    selected.value = undefined;
    selectedRetry.value = undefined;
    packagePreview.value = undefined;
    password.value = '';
    error.value = '';
}

async function inspectPackage(event: SubmitEvent) {
    if (uploading.value || submitting.value || !event.currentTarget) return;
    const form = event.currentTarget as HTMLFormElement;
    uploading.value = true;
    uploadError.value = '';
    cancel();
    try {
        const preview = await jsonRequest<PackagePreview>('/admin/modules/packages', 'post', new FormData(form));
        selected.value = preview.proposal;
        packagePreview.value = preview;
        form.reset();
    } catch (cause) {
        uploadError.value = cause instanceof Error ? cause.message : 'Impossibile leggere il pacchetto.';
    } finally {
        uploading.value = false;
    }
}

async function submit() {
    const proposal = selected.value;
    if (impactPending.value || !proposal || !password.value || submitting.value) return;
    submitting.value = true;
    error.value = '';
    try {
        const preview = packagePreview.value;
        if (selectedRetry.value) {
            await jsonRequest('/admin/modules/operations/retry', 'post', {
                ...selectedRetry.value,
                password: password.value,
            });
        } else if (preview) {
            await jsonRequest('/admin/modules/packages/approval', 'post', {
                token: preview.token,
                password: password.value,
            });
        } else {
            await jsonRequest('/admin/modules/operations', 'post', { ...proposal, password: password.value });
        }
        submission.value = proposal;
        cancel();
    } catch (cause) {
        error.value = cause instanceof Error ? cause.message : 'Operazione non riuscita.';
    } finally {
        password.value = '';
        submitting.value = false;
    }
}

async function refresh() {
    refreshing.value = true;
    refreshError.value = '';
    try {
        inventory.value = await jsonRequest<Inventory>('/admin/modules');
        const preview = packagePreview.value;
        const publishers = inventory.value.publishers;
        if (preview && publishers && !publishers.fingerprints.includes(preview.signer_sha256)) cancel();
        if (
            inventory.value.installation === 'cli' &&
            (selected.value?.action === 'install' || selected.value?.action === 'update')
        )
            cancel();
        submission.value = undefined;
    } catch {
        refreshError.value = 'Stato temporaneamente non disponibile. Riprova tra poco.';
    } finally {
        refreshing.value = false;
    }
}
</script>

<template>
    <Head title="Moduli" />

    <div class="grid max-w-5xl gap-5" :aria-busy="refreshing">
        <div class="flex flex-wrap items-center justify-between gap-3">
            <p class="text-sm text-zinc-600">Funzioni incluse e moduli installabili del negozio.</p>
            <Button size="sm" variant="cielo" :disabled="refreshing" @click="refresh">
                {{ refreshing ? 'Verifica in corso…' : 'Aggiorna stato' }}
            </Button>
        </div>

        <Card title="RetePromo Shop">
            <template #actions><Badge variant="cielo">Base</Badge></template>
            <p class="text-sm text-zinc-700">Catalogo, clienti, carrello, ordini, fiscalità e contenuti del negozio.</p>
        </Card>

        <p v-if="refreshError" role="alert" class="text-sm text-red-700">{{ refreshError }}</p>

        <div v-if="inventory.installation === 'cli'" class="flex flex-wrap items-baseline gap-x-4 gap-y-1 text-sm">
            <p class="text-zinc-700">Installazione e aggiornamento dei moduli da terminale.</p>
            <Link href="/admin/settings?section=modules" class="font-semibold text-brand-800 hover:underline"
                >Cambia modalità</Link
            >
        </div>
        <Link
            v-else-if="inventory.installation === 'panel'"
            href="/admin/settings?section=modules"
            class="w-fit text-sm font-semibold text-brand-800 hover:underline"
        >
            Modalità di installazione
        </Link>

        <p v-if="inventory.registry === 'unconfigured'" class="text-sm text-zinc-600">
            Per installare i moduli configura il registro sul server.
        </p>
        <p v-else-if="inventory.registry === 'invalid'" role="alert" class="text-sm text-red-700">
            Il registro dei moduli non è leggibile. Verifica la configurazione sul server.
        </p>

        <p v-if="inventory.readinessError" role="alert" class="text-sm text-red-700">
            La configurazione di disponibilità è illeggibile. I moduli abilitati sono trattati come necessari.
        </p>

        <div
            v-if="operation"
            class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-zinc-200 bg-white px-4 py-3"
        >
            <p role="status" class="text-sm text-zinc-700">
                <strong>{{ moduleInfo(operation.proposal.id).name }}</strong> · {{ phases[operation.phase] }}
                <span v-if="operation.phase === 'failed' && inventory.job?.incompatible">
                    · Configuratore incompatibile. Verifica le versioni di API, interfaccia e schema prima di installare
                    un altro pacchetto.</span
                >
            </p>
            <Button
                v-if="operation.phase === 'failed' && inventory.retry"
                type="button"
                size="sm"
                variant="sabbia"
                :disabled="uploading || submitting"
                @click="chooseRetry"
            >
                Riprova
            </Button>
        </div>

        <ModulePublishers
            v-if="inventory.publishers"
            :fingerprints="inventory.publishers.fingerprints"
            :editable="inventory.publishers.editable"
            @changed="refresh"
        />

        <Card v-if="inventory.packages && !submission" title="Pacchetto firmato">
            <form class="grid max-w-md gap-3" @submit.prevent="inspectPackage">
                <FormField
                    id="signed-module-package"
                    label="Seleziona un pacchetto .rpmodule"
                    :error="uploadError"
                    v-slot="{ describedBy }"
                >
                    <input
                        id="signed-module-package"
                        name="package"
                        type="file"
                        accept=".rpmodule"
                        class="form-field"
                        :aria-describedby="describedBy"
                        :aria-invalid="!!uploadError"
                        required
                    />
                </FormField>
                <Button type="submit" class="w-fit" :disabled="uploading || submitting">
                    {{ uploading ? 'Verifica in corso…' : 'Verifica pacchetto' }}
                </Button>
            </form>
        </Card>

        <Card
            v-if="selected"
            :title="`${selectedRetry ? 'Riprova' : actions[selected.action]} · ${moduleInfo(selected.id).name}`"
        >
            <div v-if="disablingConfigurator" role="status" class="rounded-lg bg-amber-50 p-3 text-sm text-amber-950">
                <p v-if="impactPending">
                    {{
                        refreshing
                            ? 'Verifica dei carrelli in corso…'
                            : 'Aggiorna lo stato per verificare i carrelli coinvolti.'
                    }}
                </p>
                <template v-else-if="inventory.configuratorImpact">
                    <p class="font-semibold">
                        Carrelli attivi coinvolti {{ inventory.configuratorImpact.carts }} · Configurazioni
                        {{ inventory.configuratorImpact.groups }}
                    </p>
                    <p>
                        Le configurazioni e gli allegati resteranno salvati. Per completare l’acquisto occorrerà
                        riattivare il configuratore e ricalcolare i prezzi oppure rimuovere le configurazioni dal
                        carrello.
                    </p>
                </template>
            </div>
            <dl v-if="packagePreview" class="grid gap-3 text-sm text-zinc-700 sm:grid-cols-2">
                <div>
                    <dt class="font-semibold">Versione</dt>
                    <dd>
                        <template v-if="packagePreview.current_version"
                            >{{ packagePreview.current_version }} →
                        </template>
                        {{ packagePreview.version }}
                    </dd>
                </div>
                <div>
                    <dt class="font-semibold">Piattaforma</dt>
                    <dd>{{ packagePreview.platform }}</dd>
                </div>
                <div class="sm:col-span-2">
                    <dt class="font-semibold">Impronta del firmatario autorizzato</dt>
                    <dd class="font-mono text-xs break-all">{{ packagePreview.signer_sha256 }}</dd>
                </div>
            </dl>
            <p v-if="selectedRetry" class="text-sm text-zinc-700">
                Il supervisore ricontrolla lo stato del modulo e usa il pacchetto già approvato, se previsto
                dall’operazione.
            </p>
            <p class="text-sm text-zinc-700">L’operazione riavvia i servizi del negozio.</p>
            <p v-if="selected.action === 'remove'" class="text-sm text-zinc-700">
                Rimuove il modulo dal registro. I dati del negozio vengono conservati.
            </p>
            <form class="grid max-w-md gap-4" @submit.prevent="submit">
                <ModelInput
                    id="module-owner-password"
                    label="Conferma con la tua password"
                    :error="error"
                    v-model="password"
                    type="password"
                    autocomplete="current-password"
                    required
                />
                <div class="flex flex-wrap gap-2">
                    <Button type="submit" :disabled="submitting || impactPending">
                        {{ selectedRetry ? 'Conferma tentativo' : actions[selected.action] }}
                    </Button>
                    <Button type="button" variant="sabbia" :disabled="submitting" @click="cancel">Annulla</Button>
                </div>
            </form>
        </Card>

        <div class="grid gap-4 xl:grid-cols-2">
            <Card v-for="module in inventory.modules" :key="module.id">
                <div class="flex flex-wrap items-center justify-between gap-2">
                    <h2 class="text-sm font-semibold text-zinc-900">{{ moduleInfo(module.id).name }}</h2>
                    <Badge dot :variant="states[module.state].variant">{{ states[module.state].label }}</Badge>
                </div>
                <p class="text-sm text-zinc-700">{{ moduleInfo(module.id).description }}</p>
                <p v-if="module.version" class="text-xs text-zinc-500">Versione {{ module.version }}</p>
                <p v-if="module.pricing_engine" class="text-sm text-emerald-800">
                    Motore esterno attivo per i preventivi e la gestione dei listini.
                </p>
                <ModuleMount
                    v-if="module.extension"
                    surface="admin"
                    :extension="module.extension"
                    :locale="locale"
                    theme="admin"
                    @refresh="refresh"
                />
                <Link
                    v-if="moduleInfo(module.id).href && can('settings.read')"
                    :href="moduleInfo(module.id).href"
                    class="mt-auto w-fit text-sm font-semibold text-brand-800 hover:underline"
                >
                    {{ moduleInfo(module.id).action }}
                </Link>
                <p
                    v-if="module.id === 'product-configurator' && module.required && module.readiness"
                    class="text-sm text-zinc-700"
                >
                    Per continuare a vendere articoli ordinari anche se il configuratore è irraggiungibile, scegli
                    «Rendi accessorio». Le configurazioni richiederanno comunque il ricalcolo.
                </p>
                <ModuleReadiness
                    v-if="module.required !== undefined"
                    :required="module.required"
                    :change="submission ? undefined : module.readiness"
                    @changed="refresh"
                />
                <div v-if="module.actions?.length" class="flex flex-wrap gap-2">
                    <Button
                        v-for="proposal in module.actions"
                        :key="proposal.action"
                        size="sm"
                        variant="sabbia"
                        :disabled="uploading || submitting || !!submission"
                        @click="choose(proposal)"
                    >
                        {{ actions[proposal.action] }}
                    </Button>
                </div>
            </Card>
        </div>
    </div>
</template>
