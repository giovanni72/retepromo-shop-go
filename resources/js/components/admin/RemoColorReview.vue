<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, useId, useTemplateRef } from 'vue';
import { useAdminPermissions } from '../../composables/adminPermissions';
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import {
    useRemoColors,
    applyEstimate,
    colorEndpoint,
    isHex,
    type Proposal,
    type Scope,
} from '../../composables/remoColors';
import RemoColorRun from './RemoColorRun.vue';
import { assistantIdentity } from '../../types/assistantIdentity';
import { mediaRef, previewUrl } from '../../types/media';
import { jsonRequest } from '../../types/requests';
import Alert from '../Alert.vue';
import Button from '../Button.vue';
import FormCheckbox from '../FormCheckbox.vue';
import AssistantAvatar from '../catalog/AssistantAvatar.vue';
import ColorSwatch from '../catalog/ColorSwatch.vue';
import ImagePickerButton from '../media/ImagePickerButton.vue';
import { toast } from '../toast';

type Row = Proposal & { selected: boolean; modified: boolean; chosenImage: number };
const props = defineProps<{ palette: string; brand: number; search: string }>();
const emit = defineEmits<{ close: []; applied: [ids: number[], more: boolean] }>();
const can = useAdminPermissions();
const tr = useInterfaceLanguage({});
const dialog = useTemplateRef<HTMLDialogElement>('dialog');
const list = useTemplateRef<HTMLElement>('list');
const title = useId();
const controller = new AbortController();
const { preview, analyze, aiFailure } = useRemoColors(props.brand, props.search, controller.signal);
const automatic = ref(false);
const running = ref(false);
const pending = ref<Proposal[]>([]);
const rows = ref<Row[]>([]);
const scope = ref<Scope>('used');
const remaining = ref(0);
const aiCount = ref(0);
const processed = ref(0);
const model = ref('');
const generating = ref(false);
const aiError = ref('');
let inference: AbortController | undefined;
const token = ref('');
const next = ref(0);
const loading = ref(false);
const saving = ref(false);
const error = ref('');
const editing = ref(0);
const confirming = ref(false);
const selected = computed(() => rows.value.filter((row) => row.selected));
const ready = computed(() => selected.value.length > 0 && selected.value.every(valid));
const suggested = computed(() => rows.value.filter((row) => row.source !== 'photo' && !row.modified && valid(row)));
const allSuggested = computed(() => suggested.value.every((row) => row.selected));
const image = (id: number) => (id ? previewUrl(mediaRef(id)) : '');

function valid(row: Row) {
    return !!(row.chosenImage || row.hex_codes.length) && row.hex_codes.every(isHex);
}
function source(row: Row) {
    if (row.source === 'pattern' && !row.modified)
        return tr('Fantasia · verifica il campione', 'Pattern · check the swatch');
    if (!valid(row)) return tr('Da completare', 'Needs input');
    if (row.modified) return tr('Modificato a mano', 'Edited manually');
    if (row.source === 'palette') return tr('Da palette · :name', 'From palette · :name', { name: row.example });
    if (row.source === 'ai') return tr('AI locale', 'Local AI');
    if (row.source === 'photo') return tr('Stima dalla foto · da verificare', 'Photo estimate · check first');
    return tr('Stima dal nome', 'Name estimate');
}
function edited(row: Row) {
    row.modified = true;
    row.selected = valid(row);
}
function setImage(row: Row, id: number) {
    row.chosenImage = id;
    edited(row);
}
function toggleSuggestions() {
    const select = !allSuggested.value;
    for (const row of suggested.value) row.selected = select;
}
function confirmSelection(value: boolean) {
    editing.value = 0;
    confirming.value = value;
    if (list.value) list.value.scrollTop = 0;
}
function stop() {
    inference?.abort();
    generating.value = false;
}

async function generate() {
    if (generating.value || processed.value >= aiCount.value || !token.value) return;
    inference = new AbortController();
    const { signal } = inference;
    generating.value = true;
    aiError.value = '';
    try {
        while (processed.value < aiCount.value && !signal.aborted) {
            const result = await analyze(token.value, processed.value, signal);
            if (signal.aborted) return;
            model.value = result.model;
            for (const estimate of result.rows) {
                const row = rows.value.find((item) => item.id === estimate.id);
                if (!row || row.modified || row.selected || editing.value === row.id || !estimate.hex_codes.length)
                    continue;
                applyEstimate(row, estimate);
            }
            processed.value += result.rows.length;
        }
    } catch (e) {
        if (signal.aborted) return;
        const status = (e as Error).cause;
        if (status === 409) {
            error.value = tr(
                'Anteprima scaduta o dati cambiati. Nessun colore salvato.',
                'Preview expired or data changed. No colours saved.',
            );
            token.value = '';
        } else {
            aiError.value = aiFailure(status);
        }
    } finally {
        if (!signal.aborted) generating.value = false;
    }
}

function startAutomatic() {
    stop();
    editing.value = 0;
    automatic.value = true;
}
function reviewUncertain(items: Proposal[]) {
    pending.value = items;
    automatic.value = false;
    void load();
}
function changeScope(value: Scope) {
    if (value === scope.value || loading.value || saving.value) return;
    if (
        rows.value.some((row) => row.modified || (row.selected && row.source !== 'palette')) &&
        !window.confirm(
            tr('Cambiare gruppo e scartare le modifiche non salvate?', 'Change group and discard unsaved changes?'),
        )
    )
        return;
    scope.value = value;
    void load();
}

async function load(after = 0) {
    if (loading.value || saving.value) return;
    stop();
    loading.value = true;
    error.value = '';
    aiError.value = '';
    processed.value = 0;
    model.value = '';
    confirmSelection(false);
    try {
        const reviewing = pending.value.length > 0;
        const group = pending.value.slice(after, after + 50);
        const data = await preview(scope.value, reviewing ? { ids: group.map((row) => row.id) } : { after });
        if (controller.signal.aborted) return;
        remaining.value = reviewing ? pending.value.length - after : data.remaining;
        aiCount.value = reviewing ? 0 : data.ai_count;
        token.value = data.token;
        next.value = reviewing ? (remaining.value > group.length ? after + group.length : 0) : data.next;
        rows.value = data.rows.map((row) => {
            const previous = group.find(
                (item) =>
                    item.id === row.id &&
                    item.name === row.name &&
                    item.name_en === row.name_en &&
                    item.photo_id === row.photo_id,
            );
            if (previous?.source === 'ai') {
                row.hex_codes = [...previous.hex_codes];
                row.source = 'ai';
            }
            return {
                ...row,
                chosenImage: 0,
                selected:
                    !reviewing && row.source === 'palette' && row.hex_codes.length > 0 && row.hex_codes.every(isHex),
                modified: false,
            };
        });
        if (!reviewing) void generate();
    } catch (e) {
        error.value = (e as Error).message;
    } finally {
        loading.value = false;
    }
}
async function apply() {
    if (!confirming.value || !ready.value || saving.value || !token.value) return;
    saving.value = true;
    const choices = selected.value.map(({ id, hex_codes, chosenImage }) => ({
        id,
        hex_codes,
        ...(chosenImage ? { use_image: true, media_id: chosenImage } : {}),
    }));
    try {
        const result = await jsonRequest<{ count: number }>(colorEndpoint, 'put', {
            token: token.value,
            confirm: true,
            selected: choices,
        });
        toast.success(tr('Colori impostati da Remo · :n', 'Colours saved by Remo · :n', { n: result.count }));
        emit(
            'applied',
            choices.map((item) => item.id),
            !!next.value,
        );
        if (next.value) {
            saving.value = false;
            await load(next.value);
        }
    } catch (e) {
        error.value =
            (e as Error).cause === 409
                ? tr(
                      'Anteprima scaduta o dati cambiati. Nessun colore salvato.',
                      'Preview expired or data changed. No colours saved.',
                  )
                : (e as Error).message;
        token.value = '';
    } finally {
        saving.value = false;
    }
}
onMounted(() => {
    dialog.value?.showModal();
    void load();
});
onBeforeUnmount(() => {
    controller.abort();
    stop();
    dialog.value?.close();
});
</script>

<template>
    <Teleport to="body">
        <dialog
            ref="dialog"
            :aria-labelledby="title"
            class="m-auto max-h-[92dvh] w-[min(94vw,51rem)] max-w-none flex-col overflow-hidden rounded-2xl bg-white text-sm text-zinc-900 shadow-xl backdrop:bg-zinc-950/50 open:flex"
            @cancel.prevent="!saving && !running && emit('close')"
        >
            <header class="flex items-center gap-3 border-b border-zinc-200 p-4 sm:px-6">
                <AssistantAvatar class="size-11 shrink-0" :avatar="assistantIdentity()" />
                <div class="min-w-0 grow">
                    <h2 :id="title" class="text-lg font-semibold">
                        {{ tr('Remo · Colori mancanti', 'Remo · Missing colours') }}
                    </h2>
                    <p class="truncate text-mare-800">
                        {{ palette }}<template v-if="search"> · «{{ search }}»</template>
                    </p>
                </div>
                <Button
                    icon="close"
                    size="sm"
                    variant="secondary"
                    :aria-label="tr('Chiudi', 'Close')"
                    :disabled="saving || running"
                    @click="emit('close')"
                />
            </header>
            <div v-if="!automatic && !confirming && !pending.length" class="flex flex-wrap gap-2 px-4 pt-3 sm:px-6">
                <Button
                    size="sm"
                    :variant="scope === 'used' ? 'primary' : 'secondary'"
                    :aria-pressed="scope === 'used'"
                    :disabled="loading"
                    @click="changeScope('used')"
                >
                    {{ tr('Colori utilizzati', 'Colours in use') }}
                </Button>
                <Button
                    size="sm"
                    :variant="scope === 'all' ? 'primary' : 'secondary'"
                    :aria-pressed="scope === 'all'"
                    :disabled="loading"
                    @click="changeScope('all')"
                >
                    {{ tr('Tutti i mancanti', 'All missing colours') }}
                </Button>
                <Button
                    v-if="rows.length && !loading && !error"
                    size="sm"
                    class="sm:ms-auto"
                    :disabled="rows.some((row) => row.modified)"
                    @click="startAutomatic"
                    >{{ tr('Elabora in automatico', 'Process automatically') }}</Button
                >
            </div>
            <RemoColorRun
                v-if="automatic"
                :scope="scope"
                :brand="brand"
                :search="search"
                :palette="palette"
                @busy="running = $event"
                @back="
                    automatic = false;
                    generate();
                "
                @close="emit('close')"
                @applied="emit('applied', $event, true)"
                @review="reviewUncertain"
            />
            <div v-else-if="loading" role="status" class="p-6">
                {{ tr('Cerco i colori senza campione…', 'Looking for colours without a swatch…') }}
            </div>
            <div v-else-if="error" class="space-y-4 p-5">
                <Alert tone="error">{{ error }}</Alert>
                <Button variant="secondary" icon="refresh" @click="load()">{{
                    tr('Ripeti ricerca', 'Search again')
                }}</Button>
            </div>
            <p v-else-if="!rows.length" role="status" class="p-6">
                {{
                    tr('Nessun colore da completare con questi filtri.', 'No colours need a swatch for these filters.')
                }}
                <Button v-if="next" variant="secondary" @click="load(next)">{{
                    tr('Lotto successivo', 'Next batch')
                }}</Button>
            </p>
            <template v-else>
                <div class="space-y-1 px-4 py-2 sm:px-6">
                    <p v-if="confirming" class="font-medium">
                        {{
                            tr(
                                'Confermi questi campioni per «:palette»? Saranno attivi in vetrina.',
                                'Confirm these swatches for “:palette”? They will be live in the shop.',
                                { palette },
                            )
                        }}
                    </p>
                    <template v-else>
                        <p v-if="pending.length" class="font-medium text-amber-800">
                            {{ tr('Da verificare', 'To review') }}
                        </p>
                        <p v-else class="text-zinc-600">
                            {{
                                tr(
                                    'Remo propone solo esadecimali. Verifica le stime. Se serve un’immagine, sceglila in Modifica.',
                                    'Remo suggests hex codes only. Check estimates. If you need an image, choose one under Edit.',
                                )
                            }}
                        </p>
                        <div
                            v-if="aiCount"
                            class="flex flex-wrap items-center justify-between gap-1 rounded-lg bg-mare-50 px-3 py-1 text-mare-900"
                        >
                            <span role="status" class="min-w-0 break-words font-medium">
                                {{
                                    tr('AI locale · :current di :total', 'Local AI · :current of :total', {
                                        current: processed,
                                        total: aiCount,
                                    })
                                }}
                                <span v-if="model" class="text-xs"> · {{ model }}</span>
                            </span>
                            <Button v-if="generating" variant="text" size="sm" @click="stop">{{
                                tr('Interrompi analisi', 'Stop analysis')
                            }}</Button>
                            <Button v-else-if="processed < aiCount" variant="text" size="sm" @click="generate">{{
                                tr('Riprova con AI', 'Retry with AI')
                            }}</Button>
                        </div>
                        <p v-if="aiError" role="alert" class="text-amber-800">{{ aiError }}</p>
                        <div class="flex flex-wrap items-center justify-between gap-1">
                            <strong>{{
                                tr('Nel lotto · :n di :total rimanenti', 'In this batch · :n of :total remaining', {
                                    n: rows.length,
                                    total: remaining,
                                })
                            }}</strong>
                            <Button
                                v-if="suggested.length"
                                :disabled="generating"
                                variant="text"
                                size="sm"
                                @click="toggleSuggestions"
                            >
                                {{
                                    allSuggested
                                        ? tr('Deseleziona proposte', 'Deselect suggestions')
                                        : tr('Seleziona proposte', 'Select suggestions')
                                }}
                            </Button>
                        </div>
                    </template>
                </div>
                <ul ref="list" class="min-h-0 divide-y divide-zinc-100 overflow-y-auto overscroll-contain px-4 sm:px-6">
                    <li v-for="row in confirming ? selected : rows" :key="row.id" class="py-3">
                        <div class="flex flex-wrap items-center gap-3">
                            <label class="flex min-w-0 flex-1 items-center gap-3">
                                <FormCheckbox
                                    v-if="!confirming"
                                    v-model="row.selected"
                                    :disabled="!valid(row)"
                                    :aria-label="row.name"
                                />
                                <img
                                    v-if="row.photo_id"
                                    :src="image(row.photo_id)"
                                    alt=""
                                    class="size-12 shrink-0 rounded-lg border border-zinc-100 object-contain max-sm:hidden"
                                    loading="lazy"
                                />
                                <span class="min-w-0 break-words">
                                    <strong class="block font-semibold">{{ row.name }}</strong>
                                    <span
                                        class="text-xs"
                                        :class="
                                            !valid(row) || (row.source === 'photo' && !row.modified)
                                                ? 'text-amber-800'
                                                : 'text-zinc-500'
                                        "
                                        >{{ source(row) }}</span
                                    >
                                </span>
                            </label>
                            <div class="flex w-44 items-center gap-3 max-sm:order-last max-sm:w-full max-sm:ps-7">
                                <ColorSwatch
                                    v-if="valid(row)"
                                    :swatch="{ code: '', hex_codes: row.hex_codes, image: image(row.chosenImage) }"
                                />
                                <span
                                    v-else
                                    class="grid size-8 shrink-0 place-items-center rounded-full border border-dashed border-zinc-300 text-zinc-500"
                                    >?</span
                                >
                                <span class="flex flex-wrap gap-x-2 font-mono text-xs text-zinc-700">
                                    <span v-for="(hex, i) in row.hex_codes" :key="i">{{ hex }}</span>
                                    <span v-if="row.chosenImage" class="font-sans">{{ tr('Immagine', 'Image') }}</span>
                                </span>
                            </div>
                            <Button
                                v-if="!confirming"
                                variant="secondary"
                                size="sm"
                                :aria-expanded="editing === row.id"
                                :aria-label="tr('Modifica :name', 'Edit :name', { name: row.name })"
                                @click="editing = editing === row.id ? 0 : row.id"
                            >
                                {{ editing === row.id ? tr('Fine', 'Done') : tr('Modifica', 'Edit') }}
                            </Button>
                        </div>
                        <div v-if="editing === row.id" class="mt-3 grid gap-3 rounded-xl bg-zinc-50 p-3 sm:grid-cols-2">
                            <div class="space-y-2">
                                <p class="font-semibold">{{ tr('Esadecimali', 'Hex codes') }}</p>
                                <div v-for="(hex, i) in row.hex_codes" :key="i" class="flex items-center gap-2">
                                    <input
                                        type="color"
                                        :value="isHex(hex) ? hex : '#000000'"
                                        class="size-9 cursor-pointer"
                                        :aria-label="tr('Scegli colore :i', 'Choose colour :i', { i: i + 1 })"
                                        @input="
                                            row.hex_codes[i] = ($event.target as HTMLInputElement).value;
                                            edited(row);
                                        "
                                    />
                                    <input
                                        v-model="row.hex_codes[i]"
                                        class="form-field max-w-28 font-mono"
                                        maxlength="7"
                                        :aria-label="tr('Esadecimale :i', 'Hex code :i', { i: i + 1 })"
                                        :aria-invalid="!isHex(hex)"
                                        @input="edited(row)"
                                    />
                                    <Button
                                        icon="close"
                                        size="sm"
                                        variant="secondary"
                                        :aria-label="tr('Togli colore :i', 'Remove colour :i', { i: i + 1 })"
                                        @click="
                                            row.hex_codes.splice(i, 1);
                                            edited(row);
                                        "
                                    />
                                </div>
                                <p v-if="row.hex_codes.some((hex) => !isHex(hex))" class="text-xs text-red-700">
                                    {{ tr('Usa il formato #RRGGBB.', 'Use #RRGGBB format.') }}
                                </p>
                                <Button
                                    v-if="row.hex_codes.length < 3"
                                    size="sm"
                                    variant="secondary"
                                    icon="plus"
                                    @click="
                                        row.hex_codes.push('');
                                        edited(row);
                                    "
                                    >{{ tr('Aggiungi colore', 'Add colour') }}</Button
                                >
                            </div>
                            <div v-if="can('media.read')" class="grid content-start justify-items-start gap-2">
                                <p class="font-semibold">{{ tr('Immagine facoltativa', 'Optional image') }}</p>
                                <div v-if="row.photo_id || row.chosenImage" class="flex items-center gap-2">
                                    <img
                                        :src="image(row.chosenImage || row.photo_id)"
                                        class="size-20 rounded-lg bg-white object-contain"
                                        :alt="
                                            row.chosenImage
                                                ? tr('Campione', 'Swatch')
                                                : tr('Foto variante', 'Variant photo')
                                        "
                                    />
                                    <Button v-if="row.chosenImage" variant="text" @click="setImage(row, 0)">{{
                                        tr('Rimuovi immagine', 'Remove image')
                                    }}</Button>
                                    <Button v-else variant="text" @click="setImage(row, row.photo_id)">{{
                                        tr('Usa foto variante', 'Use variant photo')
                                    }}</Button>
                                </div>
                                <ImagePickerButton :replace="!!row.chosenImage" @select="setImage(row, $event.id)" />
                                <p v-if="row.chosenImage" class="text-xs text-zinc-600">
                                    {{
                                        tr(
                                            'Il campione mostrerà l’immagine. I codici restano utili per i filtri.',
                                            'The swatch will show the image. Hex codes still feed the filters.',
                                        )
                                    }}
                                </p>
                            </div>
                        </div>
                    </li>
                </ul>
                <footer class="flex flex-wrap items-center justify-between gap-2 border-t border-zinc-200 p-4 sm:px-6">
                    <span class="font-medium" aria-live="polite">{{
                        tr('Selezionati · :n', 'Selected · :n', { n: selected.length })
                    }}</span>
                    <div class="flex flex-wrap items-center gap-2">
                        <template v-if="confirming">
                            <Button variant="secondary" :disabled="saving" @click="confirmSelection(false)">{{
                                tr('Indietro', 'Back')
                            }}</Button>
                            <Button :disabled="saving || !ready" @click="apply">{{
                                saving ? tr('Salvataggio…', 'Saving…') : tr('Conferma e applica', 'Confirm and apply')
                            }}</Button>
                        </template>
                        <template v-else>
                            <Button v-if="next" variant="secondary" :disabled="!!selected.length" @click="load(next)">{{
                                tr('Lotto successivo', 'Next batch')
                            }}</Button>
                            <Button :disabled="!ready || generating" @click="confirmSelection(true)">{{
                                tr('Rivedi selezione', 'Review selection')
                            }}</Button>
                        </template>
                    </div>
                </footer>
            </template>
        </dialog>
    </Teleport>
</template>
