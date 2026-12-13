<script setup lang="ts">
import ModuleMount, { type ModuleExtension } from '../../components/ModuleMount.vue';
import { useAdminLanguage } from '../../composables/adminLanguage';
import ModelInput from '../../components/catalog/ModelInput.vue';
import { Head, Link, setLayoutProps } from '@inertiajs/vue3';
import { computed, nextTick, onMounted, ref, useTemplateRef, watch } from 'vue';

import { toast } from '../../components/toast';
import Badge from '../../components/Badge.vue';
import Button from '../../components/Button.vue';
import Card from '../../components/Card.vue';
import FormFile from '../../components/FormFile.vue';
import Icon from '../../components/Icon.vue';
import Tabs, { type TabItem } from '../../components/Tabs.vue';
import ModulePublishers from '../../components/admin/ModulePublishers.vue';
import ModuleReadiness from '../../components/admin/ModuleReadiness.vue';
import { useAdminPermissions } from '../../composables/adminPermissions';
import { jsonRequest } from '../../types/requests';

const states = {
    not_installed: { label: 'Da installare', variant: 'sabbia' },
    disabled: { label: 'Disabilitato', variant: 'sabbia' },
    unavailable: { label: 'Servizio non raggiungibile', variant: 'secondary' },
    ready: { label: 'Operativo', variant: 'primary' },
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
const section = ref('modules');
async function openPackages() {
    section.value = 'install';
    await nextTick();
    packagePanel.value?.scrollIntoView({ block: 'center' });
}
const packagePanel = useTemplateRef<HTMLFormElement>('packagePanel');
const tabs = computed<TabItem[]>(() => {
    const items: TabItem[] = [{ id: 'modules', label: 'Moduli', count: inventory.value.modules.length }];
    if (inventory.value.packages || inventory.value.installation) items.push({ id: 'install', label: 'Pacchetti' });
    if (inventory.value.publishers) items.push({ id: 'publishers', label: 'Firmatari' });
    return items;
});
const packageFile = ref<File>();
const uploadError = ref('');
watch(packageFile, () => {
    uploadError.value = '';
});
const refreshing = ref(false);
const refreshError = ref('');
const selected = ref<Proposal>();
const confirmation = useTemplateRef<HTMLDialogElement>('confirmation');
const operationStatus = useTemplateRef<HTMLDivElement>('operationStatus');
watch(
    selected,
    (proposal) => {
        if (proposal) confirmation.value?.showModal();
    },
    { flush: 'post' },
);
const selectedRetry = ref<{ attempt: string }>();
const packagePreview = ref<PackagePreview>();
const uploading = ref(false);
const submission = ref<Proposal>();
const password = ref('');
const submitting = ref(false);
const error = ref('');
const operation = computed(() => {
    if (submission.value) return { proposal: submission.value, phase: 'queued' as const };
    return inventory.value.job;
});

const pending = computed(
    () => !!operation.value && !['succeeded', 'failed', 'recovery'].includes(operation.value.phase),
);

watch(operation, (current, previous) => {
    if (current?.phase !== 'succeeded' || !previous || ['succeeded', 'failed', 'recovery'].includes(previous.phase))
        return;
    const { id, action, digest } = current.proposal;
    if (previous.proposal.id === id && previous.proposal.action === action && previous.proposal.digest === digest) {
        toast.success(`${moduleInfo(id).name} · ${phases.succeeded}`, { duration: 5000 });
    }
});

onMounted(() => {
    watch(
        pending,
        (busy, _, cleanup) => {
            if (!busy) return;
            const timer = window.setInterval(() => {
                if (!refreshing.value) void refresh();
            }, 2000);
            cleanup(() => window.clearInterval(timer));
        },
        { immediate: true },
    );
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
    confirmation.value?.close();
    selected.value = undefined;
    selectedRetry.value = undefined;
    packagePreview.value = undefined;
    password.value = '';
    error.value = '';
}

async function inspectPackage() {
    if (uploading.value || submitting.value || !packageFile.value) return;
    const form = new FormData();
    form.set('package', packageFile.value);
    uploading.value = true;
    uploadError.value = '';
    cancel();
    try {
        const preview = await jsonRequest<PackagePreview>('/admin/modules/packages', 'post', form);
        selected.value = preview.proposal;
        packagePreview.value = preview;
        packageFile.value = undefined;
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
        section.value = 'modules';
        cancel();
        await nextTick();
        operationStatus.value?.scrollIntoView({ block: 'center' });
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
        const submitted = submission.value;
        const updated = await jsonRequest<Inventory>('/admin/modules');
        if (submission.value !== submitted) return;
        if (pending.value && !updated.job) {
            refreshError.value = 'In attesa dello stato del supervisore…';
            return;
        }
        inventory.value = updated;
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

    <div class="grid w-full max-w-6xl min-w-0 grid-cols-1 gap-4" :aria-busy="refreshing">
        <p v-if="refreshError" role="alert" class="text-sm text-red-700">{{ refreshError }}</p>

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
            v-if="operation && operation.phase !== 'succeeded'"
            ref="operationStatus"
            class="flex flex-wrap items-center justify-between gap-2 rounded-lg border px-4 py-3"
            :class="pending ? 'border-cielo-300 bg-cielo-200/40' : 'border-red-200 bg-red-50'"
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

        <Tabs v-model="section" label="Gestione moduli" :items="tabs">
            <template #panel-modules>
                <div class="surface-frame divide-y divide-zinc-200">
                    <header class="flex flex-wrap items-center justify-between gap-3 px-4 py-4 sm:px-6">
                        <h2 class="text-base font-semibold text-zinc-950">Moduli del negozio</h2>
                        <Button size="sm" icon="refresh" variant="secondary" :disabled="refreshing" @click="refresh">{{
                            refreshing ? 'Verifica in corso…' : 'Aggiorna stato'
                        }}</Button>
                    </header>
                    <article
                        v-for="module in inventory.modules"
                        :key="module.id"
                        class="grid min-w-0 grid-cols-1 gap-3 p-4 sm:px-6 sm:py-5"
                    >
                        <div class="flex flex-wrap items-start gap-x-4 gap-y-3">
                            <div class="flex min-w-0 flex-1 basis-96 items-start gap-3">
                                <span
                                    class="grid size-10 shrink-0 place-items-center rounded-xl"
                                    :class="
                                        module.id === 'stripe'
                                            ? 'bg-indigo-50 text-indigo-700'
                                            : module.id === 'koala-import'
                                              ? 'bg-amber-50 text-amber-800'
                                              : 'bg-mare-600/10 text-mare-800'
                                    "
                                >
                                    <Icon
                                        :name="
                                            module.id === 'stripe'
                                                ? 'card'
                                                : module.id === 'koala-import'
                                                  ? 'box'
                                                  : 'sliders'
                                        "
                                    />
                                </span>
                                <div class="grid min-w-0 gap-1">
                                    <div class="flex flex-wrap items-center gap-x-3 gap-y-1">
                                        <h3 class="font-semibold wrap-anywhere text-zinc-950">
                                            {{ moduleInfo(module.id).name }}
                                        </h3>
                                        <Badge dot :variant="states[module.state].variant">{{
                                            states[module.state].label
                                        }}</Badge>
                                    </div>
                                    <p class="text-sm text-zinc-600">{{ moduleInfo(module.id).description }}</p>
                                    <div class="mt-1 flex flex-wrap items-center gap-x-4 gap-y-2 text-xs">
                                        <span v-if="module.version" class="text-zinc-500 tabular-nums"
                                            >Versione {{ module.version }}</span
                                        >
                                        <Link
                                            v-if="moduleInfo(module.id).href && can('settings.read')"
                                            :href="moduleInfo(module.id).href"
                                            class="inline-flex items-center gap-1 font-semibold text-mare-800 hover:underline"
                                            >{{ moduleInfo(module.id).action }} <Icon name="external" size="sm"
                                        /></Link>
                                    </div>
                                </div>
                            </div>
                            <div class="flex flex-wrap items-center gap-3 sm:pt-1">
                                <Button
                                    v-for="proposal in module.actions"
                                    :key="proposal.action"
                                    size="sm"
                                    :variant="
                                        proposal.action === 'remove'
                                            ? 'danger-text'
                                            : ['enable', 'install', 'update'].includes(proposal.action)
                                              ? 'primary'
                                              : 'secondary'
                                    "
                                    :disabled="uploading || submitting || !!submission"
                                    @click="choose(proposal)"
                                    >{{ actions[proposal.action] }}</Button
                                >
                                <Button
                                    v-if="
                                        module.state === 'not_installed' &&
                                        !module.actions?.length &&
                                        inventory.packages &&
                                        !submission
                                    "
                                    size="sm"
                                    variant="secondary"
                                    icon="plus"
                                    @click="openPackages"
                                    >Carica pacchetto</Button
                                >
                            </div>
                        </div>
                        <div
                            v-if="module.pricing_engine || module.extension || module.required !== undefined"
                            class="grid min-w-0 gap-2 sm:ml-[3.25rem]"
                        >
                            <p v-if="module.pricing_engine" class="flex items-center gap-1.5 text-sm text-mare-800">
                                <Icon name="check" size="md" />Motore attivo per preventivi e listini
                            </p>
                            <ModuleMount
                                v-if="module.extension"
                                surface="admin"
                                :extension="module.extension"
                                :locale="locale"
                                theme="admin"
                                @refresh="refresh"
                            />

                            <ModuleReadiness
                                v-if="module.required !== undefined"
                                :required="module.required"
                                :change="submission ? undefined : module.readiness"
                                @changed="refresh"
                            />
                        </div>
                    </article>
                    <footer class="rounded-b-xl bg-zinc-50 px-4 py-3 text-xs leading-5 text-zinc-600 sm:px-6">
                        <strong class="font-semibold text-zinc-800">RetePromo Shop</strong> include catalogo, clienti,
                        carrello, ordini, fiscalità e contenuti.
                    </footer>
                </div>
            </template>
            <template #panel-install>
                <Card title="Installa o aggiorna un modulo">
                    <template v-if="inventory.packages && !submission">
                        <p class="text-sm text-zinc-600">
                            Carica un pacchetto firmato fino a 128 MB. Potrai verificare versione e firmatario prima di
                            confermare.
                        </p>
                        <form
                            class="grid max-w-2xl min-w-0 grid-cols-1 gap-4"
                            ref="packagePanel"
                            @submit.prevent="inspectPackage"
                        >
                            <fieldset :disabled="uploading" class="min-w-0">
                                <FormFile
                                    v-model="packageFile"
                                    label="Pacchetto .rpmodule"
                                    accept=".rpmodule"
                                    required
                                />
                            </fieldset>
                            <p v-if="uploadError" role="alert" class="text-sm text-red-700">{{ uploadError }}</p>
                            <Button type="submit" class="w-fit" :disabled="!packageFile || uploading || submitting">{{
                                uploading ? 'Verifica in corso…' : 'Verifica pacchetto'
                            }}</Button>
                        </form>
                    </template>
                    <p v-else-if="inventory.installation === 'cli'" class="text-sm text-zinc-700">
                        L’installazione e l’aggiornamento dei moduli sono disponibili solo da terminale.
                    </p>
                    <p v-else class="text-sm text-zinc-600">
                        Il caricamento dei pacchetti non è disponibile al momento.
                    </p>
                    <Link
                        v-if="inventory.installation"
                        href="/admin/settings?section=modules"
                        class="mt-2 inline-flex w-fit items-center gap-2 text-sm font-semibold text-mare-800 hover:underline"
                        ><Icon name="settings" size="md" />Modalità di installazione</Link
                    >
                </Card>
            </template>
            <template #panel-publishers>
                <ModulePublishers
                    v-if="inventory.publishers"
                    :fingerprints="inventory.publishers.fingerprints"
                    :editable="inventory.publishers.editable"
                    @changed="refresh"
                />
            </template>
        </Tabs>
        <dialog
            v-if="selected"
            ref="confirmation"
            aria-labelledby="module-confirmation-title"
            class="m-auto max-h-[92dvh] w-[min(94vw,34rem)] overflow-auto rounded-xl bg-white p-5 shadow-xl backdrop:bg-zinc-950/60"
            @cancel.prevent="!submitting && cancel()"
        >
            <div class="grid gap-4">
                <h2 id="module-confirmation-title" class="text-lg font-semibold text-zinc-900">
                    {{ selectedRetry ? 'Riprova' : actions[selected.action] }} · {{ moduleInfo(selected.id).name }}
                </h2>
                <div
                    v-if="disablingConfigurator"
                    role="status"
                    class="rounded-lg bg-amber-50 p-3 text-sm text-amber-950"
                >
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
                        autofocus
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
            </div>
        </dialog>
    </div>
</template>
