<script setup lang="ts">
import ModuleMount, { type ModuleExtension } from '../../components/ModuleMount.vue';
import { useAdminLanguage } from '../../composables/adminLanguage';
import ModelInput from '../../components/catalog/ModelInput.vue';
import { Head, Link, setLayoutProps } from '@inertiajs/vue3';
import { computed, nextTick, onMounted, ref, useTemplateRef, watch } from 'vue';

import { toast } from '../../components/toast';
import Alert from '../../components/Alert.vue';
import Badge from '../../components/Badge.vue';
import Button from '../../components/Button.vue';
import Card from '../../components/Card.vue';
import FormFile from '../../components/FormFile.vue';
import Icon from '../../components/Icon.vue';
import type { IconName } from '../../components/icons';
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

type ModuleInfo = {
    name: string;
    description: string;
    href: string;
    action: string;
    icon: IconName;
    tone: string;
};

const modules: Record<string, ModuleInfo> = {
    stripe: {
        name: 'Stripe',
        description: 'Pagamenti con carta, verifica degli incassi e rimborsi.',
        href: '/admin/catalog/checkout-methods',
        action: 'Spedizioni e pagamenti',
        icon: 'card',
        tone: 'from-indigo-50 to-indigo-100 text-indigo-700 ring-indigo-600/15',
    },
    'product-configurator': {
        name: 'Configuratore prodotti',
        description: 'Preventivi per prodotti con varianti, codici stampa e listini.',
        href: '',
        action: '',
        icon: 'sliders',
        tone: 'from-mare-500/5 to-mare-500/15 text-mare-800 ring-mare-600/15',
    },
    'central-catalog': {
        name: 'Catalogo centrale',
        description: 'Importazione e sincronizzazione per i negozi abilitati, anche senza configuratore.',
        href: '',
        action: '',
        icon: 'box',
        tone: 'from-mare-500/5 to-mare-500/15 text-mare-800 ring-mare-600/15',
    },
    'koala-import': {
        name: 'Importazione Koala',
        description: 'Prodotti, categorie, marchi e immagini dalla sorgente Koala.',
        href: '/admin/settings/koala',
        action: 'Impostazioni sorgente',
        icon: 'box',
        tone: 'from-amber-50 to-amber-100 text-amber-800 ring-amber-600/15',
    },
};

function moduleInfo(id: string): ModuleInfo {
    return (
        modules[id] ?? {
            name: id,
            description: 'Modulo di pagamento online.',
            href: '/admin/catalog/checkout-methods',
            action: 'Spedizioni e pagamenti',
            icon: 'card',
            tone: 'from-zinc-50 to-zinc-100 text-zinc-700 ring-zinc-600/15',
        }
    );
}

const coreFeatures = ['Catalogo', 'Clienti', 'Carrello', 'Ordini', 'Fiscalità', 'Contenuti'];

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

const steps = ['queued', 'preparing', 'stopping', 'activating', 'starting'] as const;

function stepState(phase: keyof typeof phases, step: (typeof steps)[number]) {
    const current = steps.indexOf(phase as (typeof steps)[number]);
    const index = steps.indexOf(step);
    if (current < 0) return phase === 'succeeded' ? 'done' : 'idle';
    return index < current ? 'done' : index === current ? 'current' : 'idle';
}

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

    <div class="grid w-full max-w-6xl min-w-0 grid-cols-1 gap-5" :aria-busy="refreshing">
        <Alert v-if="refreshError" tone="error">{{ refreshError }}</Alert>
        <Alert v-if="inventory.registry === 'unconfigured'">
            Per installare i moduli configura il registro sul server.
        </Alert>
        <Alert v-else-if="inventory.registry === 'invalid'" tone="error">
            Il registro dei moduli non è leggibile. Verifica la configurazione sul server.
        </Alert>
        <Alert v-if="inventory.readinessError" tone="error">
            La configurazione di disponibilità è illeggibile. I moduli abilitati sono trattati come necessari.
        </Alert>

        <div
            v-if="operation && operation.phase !== 'succeeded'"
            ref="operationStatus"
            class="surface-frame grid gap-4 overflow-hidden p-4 sm:px-6"
            :class="pending ? 'border-cielo-300' : 'border-corallo-200 bg-corallo-200/10'"
        >
            <div class="flex flex-wrap items-center justify-between gap-3">
                <div class="flex min-w-0 items-center gap-3">
                    <span
                        class="grid size-9 shrink-0 place-items-center rounded-full"
                        :class="pending ? 'bg-cielo-200/60 text-cielo-900' : 'bg-corallo-200/60 text-corallo-800'"
                    >
                        <Icon
                            :name="pending ? 'refresh' : 'warning'"
                            size="md"
                            :class="{ 'motion-safe:animate-spin': pending }"
                        />
                    </span>
                    <p role="status" class="min-w-0 text-sm text-zinc-700">
                        <strong class="font-semibold text-zinc-950">{{
                            moduleInfo(operation.proposal.id).name
                        }}</strong>
                        · {{ actions[operation.proposal.action] }} · {{ phases[operation.phase] }}
                        <span v-if="operation.phase === 'failed' && inventory.job?.incompatible" class="block">
                            Configuratore incompatibile. Verifica le versioni di API, interfaccia e schema prima di
                            installare un altro pacchetto.</span
                        >
                    </p>
                </div>
                <Button
                    v-if="operation.phase === 'failed' && inventory.retry"
                    type="button"
                    size="sm"
                    variant="sabbia"
                    icon="refresh"
                    :disabled="uploading || submitting"
                    @click="chooseRetry"
                >
                    Riprova
                </Button>
            </div>
            <ol v-if="pending" class="grid grid-cols-5 gap-1.5" aria-hidden="true">
                <li v-for="step in steps" :key="step" class="grid gap-1.5">
                    <span
                        class="h-1 rounded-full transition-colors duration-300"
                        :class="{
                            'bg-cielo-700': stepState(operation.phase, step) === 'done',
                            'bg-cielo-700 motion-safe:animate-pulse': stepState(operation.phase, step) === 'current',
                            'bg-zinc-200': stepState(operation.phase, step) === 'idle',
                        }"
                    ></span>
                    <span
                        class="hidden truncate text-xs sm:block"
                        :class="stepState(operation.phase, step) === 'idle' ? 'text-zinc-400' : 'text-zinc-700'"
                        >{{ phases[step] }}</span
                    >
                </li>
            </ol>
        </div>

        <Tabs v-model="section" label="Gestione moduli" :items="tabs">
            <template #panel-modules>
                <div class="grid gap-5">
                    <header class="flex flex-wrap items-end justify-between gap-3">
                        <div class="grid gap-0.5">
                            <h2 class="text-base font-semibold text-zinc-950">Moduli del negozio</h2>
                            <p class="text-sm text-zinc-600">Estensioni installate, stato e disponibilità.</p>
                        </div>
                        <Button size="sm" icon="refresh" variant="secondary" :disabled="refreshing" @click="refresh">{{
                            refreshing ? 'Verifica in corso…' : 'Aggiorna stato'
                        }}</Button>
                    </header>

                    <div class="grid grid-cols-1 gap-4 lg:grid-cols-2">
                        <article
                            v-for="module in inventory.modules"
                            :key="module.id"
                            class="surface-frame flex min-w-0 flex-col transition-shadow hover:shadow-sm"
                            :class="[
                                module.extension ? 'lg:col-span-2' : '',
                                module.state === 'ready' ? 'ring-1 ring-mare-600/10' : '',
                            ]"
                        >
                            <div class="flex min-w-0 grow flex-col gap-4 p-5">
                                <div class="flex min-w-0 items-start gap-4">
                                    <span
                                        class="grid size-12 shrink-0 place-items-center rounded-xl bg-gradient-to-br ring-1 ring-inset"
                                        :class="[
                                            moduleInfo(module.id).tone,
                                            ['not_installed', 'disabled'].includes(module.state)
                                                ? 'opacity-60 grayscale'
                                                : '',
                                        ]"
                                    >
                                        <Icon :name="moduleInfo(module.id).icon" />
                                    </span>
                                    <div class="grid min-w-0 flex-1 gap-1.5">
                                        <div class="flex flex-wrap items-center gap-x-2.5 gap-y-1">
                                            <h3 class="font-semibold wrap-anywhere text-zinc-950">
                                                {{ moduleInfo(module.id).name }}
                                            </h3>
                                            <span
                                                v-if="module.version"
                                                class="rounded-md bg-zinc-100 px-1.5 py-0.5 font-mono text-[11px] leading-4 text-zinc-600 tabular-nums"
                                                :aria-label="`Versione ${module.version}`"
                                                >v{{ module.version }}</span
                                            >
                                        </div>
                                        <Badge dot :variant="states[module.state].variant" class="w-fit">{{
                                            states[module.state].label
                                        }}</Badge>
                                    </div>
                                </div>
                                <p class="text-sm leading-6 text-zinc-600">{{ moduleInfo(module.id).description }}</p>

                                <div
                                    v-if="module.pricing_engine || module.extension || module.required !== undefined"
                                    class="grid min-w-0 gap-3"
                                >
                                    <p
                                        v-if="module.pricing_engine"
                                        class="flex w-fit items-center gap-1.5 rounded-full bg-mare-500/10 px-2.5 py-1 text-xs font-medium text-mare-800"
                                    >
                                        <Icon name="check" size="sm" />Motore attivo per preventivi e listini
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
                            </div>

                            <footer
                                v-if="
                                    module.actions?.length ||
                                    (moduleInfo(module.id).href && can('settings.read')) ||
                                    (module.state === 'not_installed' && inventory.packages && !submission)
                                "
                                class="flex flex-wrap items-center justify-between gap-3 rounded-b-xl border-t border-zinc-100 bg-zinc-50/70 px-5 py-3"
                            >
                                <Link
                                    v-if="moduleInfo(module.id).href && can('settings.read')"
                                    :href="moduleInfo(module.id).href"
                                    class="inline-flex items-center gap-1.5 text-xs font-semibold text-mare-800 hover:underline"
                                    ><Icon name="settings" size="sm" />{{ moduleInfo(module.id).action }}</Link
                                >
                                <span v-else></span>
                                <div class="flex flex-wrap items-center gap-2">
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
                                        :class="proposal.action === 'remove' ? 'px-2 text-xs' : ''"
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
                            </footer>
                        </article>
                    </div>

                    <section
                        class="flex flex-wrap items-center gap-x-4 gap-y-3 rounded-xl border border-dashed border-zinc-300 px-5 py-4"
                    >
                        <div class="grid gap-0.5">
                            <h3 class="text-sm font-semibold text-zinc-900">Incluso in RetePromo Shop</h3>
                            <p class="text-xs text-zinc-600">Funzioni di base sempre attive, senza moduli.</p>
                        </div>
                        <ul class="flex flex-wrap gap-1.5 sm:ml-auto">
                            <li
                                v-for="feature in coreFeatures"
                                :key="feature"
                                class="inline-flex items-center gap-1 rounded-full bg-zinc-100 px-2.5 py-1 text-xs font-medium text-zinc-700"
                            >
                                <Icon name="check" size="sm" class="text-mare-600" />{{ feature }}
                            </li>
                        </ul>
                    </section>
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
                            <Alert v-if="uploadError" tone="error">{{ uploadError }}</Alert>
                            <Button
                                type="submit"
                                icon="check"
                                class="w-fit"
                                :disabled="!packageFile || uploading || submitting"
                                >{{ uploading ? 'Verifica in corso…' : 'Verifica pacchetto' }}</Button
                            >
                        </form>
                    </template>
                    <Alert v-else-if="inventory.installation === 'cli'">
                        L’installazione e l’aggiornamento dei moduli sono disponibili solo da terminale.
                    </Alert>
                    <Alert v-else tone="warning">Il caricamento dei pacchetti non è disponibile al momento.</Alert>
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
            class="m-auto max-h-[92dvh] w-[min(94vw,34rem)] overflow-auto rounded-2xl bg-white p-6 shadow-2xl ring-1 ring-zinc-900/5 backdrop:bg-zinc-950/50 backdrop:backdrop-blur-sm"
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
                <dl
                    v-if="packagePreview"
                    class="grid gap-3 rounded-xl bg-zinc-50 p-4 text-sm text-zinc-700 ring-1 ring-zinc-200 ring-inset sm:grid-cols-2"
                >
                    <div>
                        <dt class="text-xs font-medium text-zinc-500">Versione</dt>
                        <dd>
                            <template v-if="packagePreview.current_version"
                                >{{ packagePreview.current_version }} →
                            </template>
                            {{ packagePreview.version }}
                        </dd>
                    </div>
                    <div>
                        <dt class="text-xs font-medium text-zinc-500">Piattaforma</dt>
                        <dd>{{ packagePreview.platform }}</dd>
                    </div>
                    <div class="sm:col-span-2">
                        <dt class="text-xs font-medium text-zinc-500">Impronta del firmatario autorizzato</dt>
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
