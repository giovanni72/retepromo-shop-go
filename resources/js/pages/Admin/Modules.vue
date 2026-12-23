<script setup lang="ts">
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';

import { describeModule } from '../../components/admin/moduleInfo';
import ModuleMount, { type ModuleExtension } from '../../components/ModuleMount.vue';
import { useAdminLanguage } from '../../composables/adminLanguage';
import ModelInput from '../../components/catalog/ModelInput.vue';
import { Head, Link } from '@inertiajs/vue3';
import PageHeader from '../../components/PageHeader.vue';
import { computed, nextTick, onMounted, ref, useTemplateRef, watch } from 'vue';

import { toast } from '../../components/toast';
import Alert from '../../components/Alert.vue';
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

const tr = useInterfaceLanguage(messagesIT);
const states = {
    not_installed: { label: tr('To install'), variant: 'sabbia' },
    disabled: { label: tr('Disabled'), variant: 'sabbia' },
    unavailable: { label: tr('Non-reachable service'), variant: 'secondary' },
    ready: { label: tr('Operational'), variant: 'primary' },
    embedded: { label: tr('Integrated'), variant: 'cielo' },
    unknown: { label: tr('Unknown State'), variant: 'secondary' },
} as const;

function moduleInfo(id: string) {
    return describeModule(id, props.labels);
}

const coreFeatures = [
    tr('Catalogo', 'Catalogue'),
    tr('Clienti', 'Customers'),
    tr('Carrello', 'Cart'),
    tr('Ordini', 'Orders'),
    tr('Fiscalità', 'Taxes'),
    tr('Contenuti', 'Content'),
];

const actions = {
    enable: tr('Abilita', 'Enable'),
    disable: tr('Disabilita', 'Disable'),
    restart: tr('Riavvia', 'Restart'),
    remove: tr('Rimuovi', 'Remove'),
    install: tr('Installa', 'Install'),
    update: tr('Aggiorna', 'Update'),
} as const;

const phases = {
    queued: tr('Richiesta in coda', 'Request queued'),
    preparing: tr('Verifica in corso', 'Check in progress'),
    stopping: tr('Arresto dei servizi', 'Stopping services'),
    activating: tr('Modifica del modulo', 'Changing the module'),
    starting: tr('Verifica dopo il riavvio', 'Check after restart'),
    succeeded: tr('Operazione completata', 'Operation completed'),
    failed: tr('Operazione non riuscita', 'Operation failed'),
    recovery: tr('Serve il ripristino sul server', 'Recovery on the server is required'),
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

const props = defineProps<{ inventory: Inventory; labels: Record<string, string> }>();
const inventory = ref(props.inventory);
watch(
    () => props.inventory,
    (value) => (inventory.value = value),
);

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
    const items: TabItem[] = [{ id: 'modules', label: tr('Modules'), count: inventory.value.modules.length }];
    if (inventory.value.packages || inventory.value.installation) items.push({ id: 'install', label: tr('Packages') });
    if (inventory.value.publishers) items.push({ id: 'publishers', label: tr('Signers') });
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
        uploadError.value = cause instanceof Error ? cause.message : tr("Can't read the package.");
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
        error.value = cause instanceof Error ? cause.message : tr('The operation failed.');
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
            refreshError.value = tr("Waiting for the supervisor's status…");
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
        refreshError.value = tr('Temporarily unavailable state. Try again shortly.');
    } finally {
        refreshing.value = false;
    }
}
</script>

<template>
    <Head :title="tr('Modules')" />

    <div class="grid w-full min-w-0 grid-cols-1 gap-6" :aria-busy="refreshing">
        <PageHeader
            :title="tr('Modules')"
            :description="tr('Additional features of the store: installation, activation and updates.')"
        />
        <Alert v-if="refreshError" tone="error">{{ refreshError }}</Alert>
        <Alert v-if="inventory.registry === 'unconfigured'">
            {{ tr('To install the modules configure the log on the server.') }}
        </Alert>
        <Alert v-else-if="inventory.registry === 'invalid'" tone="error">
            {{ tr('The module log is not readable. Check the configuration on the server.') }}
        </Alert>
        <Alert v-if="inventory.readinessError" tone="error">
            {{ tr('The availability configuration is unreadable. The enabled modules are treated as necessary.') }}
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
                            {{
                                tr(
                                    'Incompatible Configurator. Check API versions, interface and schema before installing another package.',
                                )
                            }}</span
                        >
                    </p>
                </div>
                <Button
                    v-if="operation.phase === 'failed' && inventory.retry"
                    type="button"
                    size="sm"
                    variant="secondary"
                    icon="refresh"
                    :disabled="uploading || submitting"
                    @click="chooseRetry"
                >
                    {{ tr('Retry') }}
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

        <Tabs v-model="section" :label="tr('Module Management')" :items="tabs">
            <template #panel-modules>
                <div class="grid gap-5">
                    <header class="flex flex-wrap items-end justify-between gap-3">
                        <div class="grid gap-0.5">
                            <h2 class="text-base font-semibold text-zinc-950">{{ tr('Store Modules') }}</h2>
                            <p class="text-sm text-zinc-600">
                                {{ tr('Installed extensions, status and availability.') }}
                            </p>
                        </div>
                        <Button size="sm" icon="refresh" variant="secondary" :disabled="refreshing" @click="refresh">{{
                            refreshing ? tr('Check in progress…') : tr('Refresh status')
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
                                                :aria-label="tr('Versione :a', 'Version :a', { a: module.version })"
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
                                        <Icon name="check" size="sm" />{{ tr('Active motor for quotes and lists') }}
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
                                    (moduleInfo(module.id).href &&
                                        can(
                                            moduleInfo(module.id).href.endsWith('/koala')
                                                ? 'integrations.read'
                                                : 'payment_methods.read',
                                        )) ||
                                    (module.state === 'not_installed' && inventory.packages && !submission)
                                "
                                class="flex flex-wrap items-center justify-between gap-3 rounded-b-xl border-t border-zinc-100 bg-zinc-50/70 px-5 py-3"
                            >
                                <Link
                                    v-if="
                                        moduleInfo(module.id).href &&
                                        can(
                                            moduleInfo(module.id).href.endsWith('/koala')
                                                ? 'integrations.read'
                                                : 'payment_methods.read',
                                        )
                                    "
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
                                        >{{ tr('Loading package') }}</Button
                                    >
                                </div>
                            </footer>
                        </article>
                    </div>

                    <section
                        class="flex flex-wrap items-center gap-x-4 gap-y-3 rounded-xl border border-dashed border-zinc-300 px-5 py-4"
                    >
                        <div class="grid gap-0.5">
                            <h3 class="text-sm font-semibold text-zinc-900">
                                {{ tr('Included in RetePromo Shop') }}
                            </h3>
                            <p class="text-xs text-zinc-600">
                                {{ tr('Basic functions always active, without modules.') }}
                            </p>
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
                <Card :title="tr('Install or update a form')" icon="box">
                    <template v-if="inventory.packages && !submission">
                        <p class="text-sm text-zinc-600">
                            {{
                                tr(
                                    'Upload a package signed up to 128 MB. You can verify version and signatories before confirming.',
                                )
                            }}
                        </p>
                        <form
                            class="grid max-w-2xl min-w-0 grid-cols-1 gap-4"
                            ref="packagePanel"
                            @submit.prevent="inspectPackage"
                        >
                            <fieldset :disabled="uploading" class="min-w-0">
                                <FormFile
                                    v-model="packageFile"
                                    :label="tr('Package .rpmodule')"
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
                                >{{ uploading ? tr('Check in progress…') : tr('Check package') }}</Button
                            >
                        </form>
                    </template>
                    <Alert v-else-if="inventory.installation === 'cli'">
                        {{ tr('The installation and updating of the modules are only available from terminal.') }}
                    </Alert>
                    <Alert v-else tone="warning">{{ tr('Packing is not available at the moment.') }}</Alert>
                    <Link
                        v-if="inventory.installation"
                        href="/admin/settings?section=modules"
                        class="mt-2 inline-flex w-fit items-center gap-2 text-sm font-semibold text-mare-800 hover:underline"
                        ><Icon name="settings" size="md" />{{ tr('Installation mode') }}</Link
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
                    {{ selectedRetry ? tr('Retry') : actions[selected.action] }} · {{ moduleInfo(selected.id).name }}
                </h2>
                <Alert v-if="disablingConfigurator" tone="warning">
                    <p v-if="impactPending">
                        {{
                            refreshing
                                ? tr('Checking carts in progress…')
                                : tr('Update the status to check the trucks involved.')
                        }}
                    </p>
                    <template v-else-if="inventory.configuratorImpact">
                        <p class="font-semibold">
                            {{ tr('Active trolleys involved') }} {{ inventory.configuratorImpact.carts }}
                            {{ tr('· Configurations') }}
                            {{ inventory.configuratorImpact.groups }}
                        </p>
                        <p>
                            {{
                                tr(
                                    'The configurations and attachments will remain saved. To complete the purchase, you will need to re-activate the configurator and recalculate the prices or remove the configurations from the shopping cart.',
                                )
                            }}
                        </p>
                    </template>
                </Alert>
                <dl
                    v-if="packagePreview"
                    class="grid gap-3 rounded-xl bg-zinc-50 p-4 text-sm text-zinc-700 ring-1 ring-zinc-200 ring-inset sm:grid-cols-2"
                >
                    <div>
                        <dt class="text-xs font-medium text-zinc-500">{{ tr('Version') }}</dt>
                        <dd>
                            <template v-if="packagePreview.current_version"
                                >{{ packagePreview.current_version }} →
                            </template>
                            {{ packagePreview.version }}
                        </dd>
                    </div>
                    <div>
                        <dt class="text-xs font-medium text-zinc-500">{{ tr('Platform') }}</dt>
                        <dd>{{ packagePreview.platform }}</dd>
                    </div>
                    <div class="sm:col-span-2">
                        <dt class="text-xs font-medium text-zinc-500">
                            {{ tr('Approval of the authorized signatory') }}
                        </dt>
                        <dd class="font-mono text-xs break-all">{{ packagePreview.signer_sha256 }}</dd>
                    </div>
                </dl>
                <p v-if="selectedRetry" class="text-sm text-zinc-700">
                    {{
                        tr(
                            'The supervisor rechecks the form status and uses the package already approved, if provided by the operation.',
                        )
                    }}
                </p>
                <p class="text-sm text-zinc-700">{{ tr('The operation restarts the store’s services.') }}</p>
                <p v-if="selected.action === 'remove'" class="text-sm text-zinc-700">
                    {{ tr('Removes the form from the register. Store data is stored.') }}
                </p>
                <form class="grid max-w-md gap-4" @submit.prevent="submit">
                    <ModelInput
                        id="module-owner-password"
                        autofocus
                        :label="tr('Confirm with your password')"
                        :error="error"
                        v-model="password"
                        type="password"
                        autocomplete="current-password"
                        required
                    />
                    <div class="flex flex-wrap gap-2">
                        <Button type="submit" :disabled="submitting || impactPending">
                            {{ selectedRetry ? tr('Confirmed attempt') : actions[selected.action] }}
                        </Button>
                        <Button type="button" variant="secondary" :disabled="submitting" @click="cancel">{{
                            tr('Cancel')
                        }}</Button>
                    </div>
                </form>
            </div>
        </dialog>
    </div>
</template>
