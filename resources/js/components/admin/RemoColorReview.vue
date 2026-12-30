<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, useId, useTemplateRef } from 'vue';
import { useAdminPermissions } from '../../composables/adminPermissions';
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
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

type Proposal = {
    id: number;
    name: string;
    hex_codes: string[];
    photo_id: number;
    source: 'palette' | 'photo' | 'name' | 'pattern' | '';
    example: string;
};
type Row = Proposal & { selected: boolean; modified: boolean; chosenImage: number };
type Preview = { rows: Proposal[]; token: string; next: number };

const props = defineProps<{ palette: string; brand: number; search: string }>();
const emit = defineEmits<{ close: []; applied: [ids: number[]] }>();
const can = useAdminPermissions();
const tr = useInterfaceLanguage({});
const dialog = useTemplateRef<HTMLDialogElement>('dialog');
const list = useTemplateRef<HTMLElement>('list');
const title = useId();
const endpoint = '/admin/remo/color-matches';
const controller = new AbortController();
const rows = ref<Row[]>([]);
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
const isHex = (value: string) => /^#[0-9a-f]{6}$/i.test(value);

function valid(row: Row) {
    return !!(row.chosenImage || row.hex_codes.length) && row.hex_codes.every(isHex);
}
function source(row: Row) {
    if (row.source === 'pattern' && !row.modified)
        return tr('Fantasia · verifica il campione', 'Pattern · check the swatch');
    if (!valid(row)) return tr('Da completare', 'Needs input');
    if (row.modified) return tr('Modificato a mano', 'Edited manually');
    if (row.source === 'palette') return tr('Da palette · :name', 'From palette · :name', { name: row.example });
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
async function load(after = 0) {
    if (loading.value || saving.value) return;
    loading.value = true;
    error.value = '';
    confirmSelection(false);
    const params = new URLSearchParams({ brand: String(props.brand), q: props.search });
    try {
        const data = await jsonRequest<Preview>(endpoint + '?' + params, 'post', { after }, controller.signal);
        token.value = data.token;
        next.value = data.next;
        rows.value = data.rows.map((row) => ({
            ...row,
            chosenImage: 0,
            selected: row.source === 'palette' && row.hex_codes.length > 0 && row.hex_codes.every(isHex),
            modified: false,
        }));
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
        const result = await jsonRequest<{ count: number }>(endpoint, 'put', {
            token: token.value,
            confirm: true,
            selected: choices,
        });
        toast.success(tr('Colori impostati da Remo · :n', 'Colours saved by Remo · :n', { n: result.count }));
        emit(
            'applied',
            choices.map((item) => item.id),
        );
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
    dialog.value?.close();
});
</script>

<template>
    <Teleport to="body">
        <dialog
            ref="dialog"
            :aria-labelledby="title"
            class="m-auto max-h-[92dvh] w-[min(94vw,51rem)] max-w-none flex-col overflow-hidden rounded-2xl bg-white text-sm text-zinc-900 shadow-xl backdrop:bg-zinc-950/50 open:flex"
            @cancel.prevent="!saving && emit('close')"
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
                    :disabled="saving"
                    @click="emit('close')"
                />
            </header>
            <div v-if="loading" role="status" class="p-6">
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
                    tr(
                        'Nessun colore usato da completare con questi filtri.',
                        'No colours in use need a swatch for these filters.',
                    )
                }}
            </p>
            <template v-else>
                <div class="space-y-2 bg-zinc-50 px-4 py-3 sm:px-6">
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
                        <p class="text-zinc-600">
                            {{
                                tr(
                                    'Remo propone solo esadecimali. Verifica le stime. Se serve un’immagine, sceglila in Modifica.',
                                    'Remo suggests hex codes only. Check estimates. If you need an image, choose one under Edit.',
                                )
                            }}
                        </p>
                        <div class="flex flex-wrap items-center justify-between gap-1">
                            <strong>{{
                                tr('Colori in questo gruppo · :n', 'Colours in this batch · :n', { n: rows.length })
                            }}</strong>
                            <Button v-if="suggested.length" variant="text" @click="toggleSuggestions">
                                {{
                                    allSuggested
                                        ? tr('Deseleziona proposte', 'Deselect suggestions')
                                        : tr('Seleziona da palette e nome', 'Select palette and name matches')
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
                            <Button :disabled="!ready" @click="confirmSelection(true)">{{
                                tr('Rivedi selezione', 'Review selection')
                            }}</Button>
                        </template>
                    </div>
                </footer>
            </template>
        </dialog>
    </Teleport>
</template>
