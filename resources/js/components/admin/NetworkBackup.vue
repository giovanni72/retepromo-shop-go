<script setup lang="ts">
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';

import { computed, onMounted, onUnmounted, ref, watch } from 'vue';
import { logLine } from '../../composables/shopConsole';
import { jsonRequest } from '../../types/requests';
import type { Store } from '../../composables/shopProvisioning';
import type { NodeInfo } from './NetworkNodes.vue';
import Icon from '../Icon.vue';
import Button from '../Button.vue';
import Card from '../Card.vue';
import { router } from '@inertiajs/vue3';

const tr = useInterfaceLanguage(messagesIT);
const props = defineProps<{ stores: Store[]; preferred?: string; node?: NodeInfo }>();
const available = computed(() => props.stores.filter((s) => !s.removal && s.status !== 'unavailable'));
const reference = ref<string>();
const store = computed(() => available.value.find((s) => s.reference === reference.value));
const domain = ref('');
const archive = ref('');
const password = ref('');
const restore = ref(false);
const chosen = ref('');
const options = computed(() =>
    (props.node?.backups ?? []).filter(
        (b) => b.verified && ['database', 'media'].includes(b.kind) && /^[a-f0-9]{64}$/.test(b.snapshot),
    ),
);
const point = computed(() => options.value.find((b) => chosen.value === b.kind + ':' + b.snapshot));
const ready = computed(
    () =>
        !chosen.value ||
        (!!point.value &&
            (point.value.kind === 'database'
                ? props.node?.resources.box?.databaseTarget
                : props.node?.resources.box?.mediaTarget)),
);
const busy = ref(false);
const notice = ref('');
watch(
    () => props.preferred,
    (value) => {
        if (!value) return;
        restore.value = false;
        reference.value = value;
    },
    { immediate: true },
);
type Backup = {
    id: string;
    domain: string;
    state: string;
    stage: string;
    archive: string;
    restore: boolean;
    started: string;
};
const job = ref<Backup>();
const running = computed(() => job.value?.state === 'running');
const path = '/admin/shops/backups';
let timer: ReturnType<typeof setTimeout>;
let gone = false;
function schedule() {
    clearTimeout(timer);
    if (!gone) timer = setTimeout(refresh, 3000);
}
async function refresh() {
    try {
        const result = await jsonRequest<Backup>(path);
        if (gone) return;
        const finished = running.value && result.id === job.value?.id && result.state !== 'running';
        job.value = result;
        notice.value = '';
        if (finished) {
            logLine(
                result.state === 'done' ? 'ok' : 'error',
                result.restore && result.state === 'done' && !result.archive.includes(':')
                    ? tr('Store restored.')
                    : result.stage,
            );
            if (result.restore && result.state === 'done') router.reload();
        }
        if (result.state === 'running') schedule();
    } catch {
        notice.value = tr('Stato non disponibile, nuovo tentativo in corso.', 'Status unavailable, retrying.');
        schedule();
    } finally {
        busy.value = false;
    }
}
onMounted(() => {
    busy.value = true;
    void refresh();
});
onUnmounted(() => {
    gone = true;
    clearTimeout(timer);
});
async function cancelJob() {
    try {
        await jsonRequest(path, 'delete', { id: job.value?.id });
        await refresh();
    } catch {
        notice.value = tr('The operation failed.');
    }
}
function repeat() {
    const b = job.value;
    if (!b) return;
    restore.value = b.restore;
    domain.value = b.domain;
    chosen.value = /^(media|database):/.test(b.archive) ? b.archive : '';
    archive.value = chosen.value ? '' : b.archive;
    reference.value = available.value.find((s) => s.domain === b.domain)?.reference;
    password.value = '';
}
async function save() {
    if (busy.value || running.value || (restore.value && !ready.value) || (!restore.value && !store.value)) return;
    busy.value = true;
    notice.value = '';
    try {
        clearTimeout(timer);
        job.value = await jsonRequest<Backup>(path, 'post', {
            restore: restore.value,
            domain: restore.value ? (point.value?.domain ?? domain.value) : store.value?.domain,
            reference: restore.value ? undefined : store.value?.reference,
            archive: restore.value ? chosen.value || archive.value.split('/').pop() : undefined,
            password: password.value,
        });
        schedule();
    } catch (e) {
        notice.value = e instanceof Error ? e.message : tr('The operation failed.');
        logLine('error', 'backup: ' + notice.value);
    } finally {
        busy.value = false;
        password.value = '';
    }
}
</script>
<template>
    <Card :title="tr('Backup and restore manual')" icon="layers" class="min-w-0 text-sm">
        <div v-if="job?.id" role="status" class="mb-4 grid gap-2 rounded-xl border border-zinc-200 p-4">
            <div class="flex flex-wrap justify-between gap-2">
                <strong>{{ job.restore ? tr('Restore') : tr('Full backup') }} · {{ job.domain }}</strong
                ><time>{{ new Date(job.started).toLocaleString() }}</time>
            </div>
            <span :class="running ? 'text-mare-800' : job.state === 'done' ? 'text-green-800' : 'text-red-700'">{{
                job.stage
            }}</span>
            <code v-if="job.archive" class="break-all text-xs">{{ job.archive }}</code>
            <template v-if="running">
                <progress class="w-full" :aria-label="job.stage"></progress>
                <div class="flex flex-wrap items-center justify-between gap-2">
                    {{ tr('Puoi chiudere questa pagina.', 'You can close this page.')
                    }}<Button type="button" @click="cancelJob">{{ tr('Interrompi', 'Stop') }}</Button>
                </div>
            </template>
            <button
                v-else-if="job.state !== 'done'"
                class="justify-self-start font-medium text-mare-800 underline"
                @click="repeat"
            >
                {{ tr('Prepara nuovo tentativo', 'Prepare retry') }}
            </button>
        </div>
        <p v-if="notice" class="mb-3 break-all" role="status">{{ notice }}</p>
        <form @submit.prevent="save">
            <fieldset :disabled="busy || running" class="grid min-w-0 gap-5">
                <fieldset class="grid min-w-0 grid-cols-2 gap-1 rounded-xl bg-zinc-100 p-1 sm:w-fit">
                    <legend class="sr-only">{{ tr('Operation') }}</legend>
                    <label v-for="mode in [false, true]" :key="String(mode)" class="relative cursor-pointer">
                        <input
                            type="radio"
                            name="operation"
                            class="peer sr-only"
                            v-model="restore"
                            :value="mode"
                            @change="
                                password = '';
                                notice = '';
                            "
                        />
                        <span
                            class="flex h-full items-center justify-center rounded-lg px-3 py-2 text-center font-medium text-zinc-600 peer-checked:bg-white peer-checked:text-mare-800 peer-checked:shadow-sm peer-focus-visible:ring-2 peer-focus-visible:ring-mare-600 sm:px-6"
                            >{{ mode ? tr('Restore') : tr('Full backup') }}</span
                        >
                    </label>
                </fieldset>
                <div class="grid min-w-0 items-start gap-5 lg:grid-cols-[minmax(0,1.65fr)_minmax(0,1fr)]">
                    <div class="grid min-w-0 gap-4 sm:grid-cols-2">
                        <template v-if="restore">
                            <label class="grid min-w-0 gap-1.5 font-medium sm:col-span-2"
                                >{{ tr('Punto di recupero del nodo centrale', 'Central node recovery point') }}
                                <select v-model="chosen" class="form-field min-w-0 font-normal" @change="password = ''">
                                    <option value="">{{ tr('Full backup') }}</option>
                                    <option v-for="b in options" :key="b.snapshot" :value="b.kind + ':' + b.snapshot">
                                        {{ b.domain }} · {{ b.kind }} · {{ new Date(b.verified!).toLocaleString() }}
                                    </option>
                                </select></label
                            >
                            <p v-if="chosen && !ready" class="text-amber-900 sm:col-span-2">
                                {{
                                    tr(
                                        'Configura sul nodo una destinazione isolata per il recupero.',
                                        'Configure an isolated recovery destination on the node.',
                                    )
                                }}
                            </p>
                            <template v-if="!chosen">
                                <label class="grid min-w-0 gap-1.5 font-medium"
                                    >{{ tr('Original domain')
                                    }}<input
                                        v-model.trim="domain"
                                        required
                                        class="form-field font-normal"
                                        :placeholder="tr('shop.example.it')"
                                /></label>
                                <label class="grid min-w-0 gap-1.5 font-medium"
                                    >{{ tr('Full archive name in deleted-backups') + ' / Storage Box'
                                    }}<input v-model.trim="archive" required class="form-field font-normal"
                                /></label> </template
                        ></template>
                        <label v-else class="grid min-w-0 gap-1.5 font-medium"
                            >{{ tr('Store') }}
                            <select
                                v-model="reference"
                                required
                                class="form-field min-w-0 font-normal"
                                :disabled="!available.length"
                            >
                                <option :value="undefined" disabled>
                                    {{ available.length ? tr('Select a store') : tr('No shop available') }}
                                </option>
                                <option v-for="s in available" :key="s.reference" :value="s.reference">
                                    {{ s.domain }}
                                </option>
                            </select>
                        </label>
                        <label class="grid min-w-0 gap-1.5 font-medium"
                            >{{ tr('Password central administrator') }}
                            <input
                                v-model="password"
                                type="password"
                                autocomplete="current-password"
                                required
                                class="form-field font-normal"
                            />
                        </label>
                    </div>
                    <aside class="flex min-w-0 items-start gap-3 rounded-lg bg-amber-50 p-4 text-amber-950">
                        <Icon name="warning" class="mt-0.5 shrink-0 text-amber-700" />
                        <div>
                            <strong class="font-semibold">{{
                                restore && chosen
                                    ? tr('Ripristino isolato', 'Isolated restore')
                                    : restore
                                      ? tr('The store will be back online')
                                      : tr('Short service interruption')
                            }}</strong>
                            <p class="mt-1 text-xs leading-5">
                                {{
                                    restore && chosen
                                        ? tr(
                                              'Il database o i media saranno recuperati separatamente. Il negozio rimarrà attivo.',
                                              'The database or media will be recovered separately. The store will stay online.',
                                          )
                                        : restore
                                          ? tr(
                                                'The original domain must be free. Check orders, payments and transactions in the queue at the date of the copy.',
                                            )
                                          : tr(
                                                'The selected store will be offline during the copy. You will find the name of the archive in the historical activity.',
                                            )
                                }}
                            </p>
                        </div>
                    </aside>
                </div>
                <div class="flex flex-wrap items-center gap-3 border-t border-zinc-100 pt-4">
                    <Button type="submit" :disabled="restore ? !ready : !store">{{
                        busy
                            ? tr('Working…')
                            : restore && chosen
                              ? tr('Ripristino isolato', 'Isolated restore')
                              : restore
                                ? tr('Restore store')
                                : tr('Create backup')
                    }}</Button>
                </div>
            </fieldset>
        </form>
    </Card>
</template>
