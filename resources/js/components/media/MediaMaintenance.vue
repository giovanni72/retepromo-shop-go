<script setup lang="ts">
import FormCheckbox from '../FormCheckbox.vue';
import { computed, onBeforeUnmount, onMounted, ref, useId, watch } from 'vue';

import Button from '../Button.vue';
import FormSelect from '../FormSelect.vue';
import { useAdminLanguage } from '../../composables/adminLanguage';
import { mediaRequest, type MediaMaintenanceRun } from '../../types/media';

const props = defineProps<{ trash: boolean; libraryPath: string }>();
const emit = defineEmits<{ completed: [] }>();
const selectID = useId();
const endpoint = `${props.libraryPath}/maintenance`;
const { t } = useAdminLanguage();
const operations = computed(() => ({
    purge: t('Svuota cestino', 'Empty trash'),
    repair: t('Ripara le copie mancanti o danneggiate', 'Repair missing or damaged copies'),
    rebuild: t('Rigenera tutte le copie', 'Regenerate all copies'),
    clear: t('Svuota e ricrea la cache', 'Clear and rebuild the cache'),
}));
const cacheModes = computed(() =>
    (['repair', 'rebuild', 'clear'] as const).map((value) => ({
        value,
        label: operations.value[value],
    })),
);
const mode = ref('repair');
const confirm = ref(false);
const busy = ref(true);
const error = ref('');
const run = ref<MediaMaintenanceRun | null>(null);
const active = computed(() => Boolean(run.value && run.value.state !== 'completed'));
let request: AbortController | undefined;
let timer: ReturnType<typeof setTimeout>;

watch([() => props.trash, mode], () => (confirm.value = false));

function refreshLater() {
    clearTimeout(timer);
    if (active.value) timer = setTimeout(() => void refresh(), 2500);
}

async function refresh(first = false) {
    request?.abort();
    const current = new AbortController();
    request = current;
    try {
        const previous = run.value;
        const result = await mediaRequest<MediaMaintenanceRun | null>(endpoint, 'get', undefined, current.signal);
        if (current.signal.aborted) return;
        run.value = result;
        if (previous?.state !== 'completed' && previous && result?.state === 'completed') {
            emit('completed');
        }
    } catch (cause) {
        if (!current.signal.aborted) {
            error.value =
                cause instanceof Error
                    ? cause.message
                    : t('Stato della manutenzione non disponibile.', 'Maintenance status is unavailable.');
        }
    } finally {
        if (!current.signal.aborted && first) busy.value = false;
        if (!current.signal.aborted) refreshLater();
    }
}

async function start() {
    if (busy.value || active.value || !confirm.value) return;
    clearTimeout(timer);
    request?.abort();
    const current = new AbortController();
    request = current;
    error.value = '';
    busy.value = true;
    try {
        const result = await mediaRequest<MediaMaintenanceRun>(
            endpoint,
            'post',
            { kind: props.trash ? 'purge' : mode.value, confirm: confirm.value },
            current.signal,
        );
        if (current.signal.aborted) return;
        run.value = result;
        confirm.value = false;
    } catch (cause) {
        if (current.signal.aborted) return;
        error.value = cause instanceof Error ? cause.message : t('Operazione non riuscita.', 'The operation failed.');
        await refresh(true);
    } finally {
        if (!current.signal.aborted) {
            busy.value = false;
            refreshLater();
        }
    }
}

onMounted(() => void refresh(true));
onBeforeUnmount(() => {
    request?.abort();
    clearTimeout(timer);
});
</script>

<template>
    <details class="rounded-xl border border-sabbia-700/30 bg-white px-4 py-3">
        <summary class="cursor-pointer font-semibold text-sabbia-900">
            {{ trash ? operations.purge : t('Manutenzione immagini', 'Image maintenance') }}
        </summary>
        <form class="mt-4 grid max-w-2xl gap-3" @submit.prevent="start">
            <p v-if="trash" class="text-sm text-sabbia-800">
                {{
                    t(
                        'Elimina definitivamente i file già nel cestino in tutte le cartelle, anche fuori dai filtri. I file assegnati vengono conservati.',
                        'Permanently deletes files already in the trash across all folders, regardless of filters. Files in use are kept.',
                    )
                }}
            </p>
            <template v-else>
                <p class="text-sm text-sabbia-800">
                    {{
                        t(
                            'Gestisci miniature e copie responsive della libreria. Le immagini originali e le assegnazioni restano disponibili.',
                            'Manage thumbnails and responsive copies. Original images and their assignments remain available.',
                        )
                    }}
                </p>
                <FormSelect
                    :id="selectID"
                    v-model="mode"
                    :label="t('Operazione', 'Operation')"
                    :options="cacheModes"
                    :disabled="busy || active"
                />
            </template>
            <label class="flex items-center gap-2 text-sm text-sabbia-900">
                <FormCheckbox v-model="confirm" :disabled="busy || active" />
                {{
                    trash
                        ? t('Confermo l’eliminazione definitiva', 'Confirm permanent deletion')
                        : t('Confermo la manutenzione', 'Confirm maintenance')
                }}
            </label>
            <Button
                type="submit"
                :variant="trash ? 'sabbia' : 'primary'"
                :disabled="busy || active || !confirm"
                class="justify-self-start"
                :class="{ 'text-red-800': trash }"
            >
                {{ trash ? operations.purge : t('Avvia manutenzione', 'Start maintenance') }}
            </Button>
        </form>
    </details>
    <p v-if="run" role="status" class="text-sm text-sabbia-800">
        <strong>{{ operations[run.kind] }}</strong>
        <span v-if="run.state === 'queued'"> · {{ t('In coda.', 'Queued.') }}</span>
        <span v-else>
            · {{ run.state === 'running' ? t('In corso', 'In progress') : t('Conclusa', 'Completed') }} ·
            {{
                t(
                    `${run.changed} elaborati, ${run.skipped} saltati, ${run.failed} con errori.`,
                    `${run.changed} processed, ${run.skipped} skipped, ${run.failed} failed.`,
                )
            }}
            <template v-if="run.last_failed_file_id">
                {{
                    t(
                        `Ultimo errore sul file ${run.last_failed_file_id}.`,
                        `Last error on file ${run.last_failed_file_id}.`,
                    )
                }}</template
            >
        </span>
    </p>
    <p v-if="error" role="alert" class="text-sm text-red-800">{{ error }}</p>
</template>
