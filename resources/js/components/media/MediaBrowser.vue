<script setup lang="ts">
import FormCheckbox from '../FormCheckbox.vue';
import { useAdminLanguage } from '../../composables/adminLanguage';
import { useAdminPermissions } from '../../composables/adminPermissions';
import { Link } from '@inertiajs/vue3';
import { computed, onBeforeUnmount, onMounted, reactive, ref, useId } from 'vue';

import Badge from '../Badge.vue';
import Button from '../Button.vue';
import FormInput from '../FormInput.vue';
import FormSelect from '../FormSelect.vue';
import Icon from '../Icon.vue';
import MediaMaintenance from './MediaMaintenance.vue';
import type { Page } from '../../types/catalog';
import {
    mediaPath as sharedMediaPath,
    mediaRef,
    mediaRequest,
    personalMediaPath,
    type MediaFile,
    type MediaFilter,
    type MediaFolder,
    type MediaListing,
    type MediaUsage,
} from '../../types/media';

const props = defineProps<{
    selectionLimit?: number;
    excluded?: string[];
    personal?: boolean;
    initialListing?: MediaListing;
    initialFilter?: MediaFilter;
}>();
const emit = defineEmits<{ select: [files: string[]] }>();
const uid = useId();
const { t } = useAdminLanguage();
const mediaPath = props.personal ? personalMediaPath : sharedMediaPath;
const mediaFilePath = (id: number) => `${mediaPath}/files/${id}`;
const preview = (id: number, original = false) => `${mediaFilePath(id)}/preview${original ? '?original=1' : ''}`;
const root = ref(props.initialListing?.root_id ?? (props.personal ? 0 : 1));
const folder = ref(props.initialFilter?.folder || root.value);
const all = ref(props.initialFilter?.all ?? true);
const folders = ref<MediaFolder[]>(props.initialListing?.folders ?? []);
const files = ref<Page<MediaFile> | undefined>(props.initialListing?.files);
const page = ref(props.initialListing?.files.current_page ?? 1);
const defaultFilters = { q: '', format: '', usage: '', sort: 'newest' };
const filters = reactive({
    q: props.initialFilter?.q ?? '',
    format: props.initialFilter?.format ?? '',
    usage: props.initialFilter?.usage ?? '',
    sort: props.initialFilter?.sort || 'newest',
});
const appliedFilters = ref({ ...filters });
const filtering = computed(() =>
    Boolean(appliedFilters.value.q || appliedFilters.value.format || appliedFilters.value.usage),
);
const trash = ref(props.initialFilter?.trash ?? false);
const busy = ref(false);
const loading = ref(!props.initialListing);
const error = ref('');
const notice = ref('');
const selection = ref<number[]>([]);
const detail = ref<{ file: MediaFile; uses: MediaUsage[]; in_use: boolean }>();
const fileName = ref('');
const fileFolder = ref(root.value);
const folderName = ref('');
const folderAction = ref<'create' | 'edit'>();
const folderParent = ref(root.value);
const confirmPurge = ref(false);
let request: AbortController | undefined;
let detailRequest: AbortController | undefined;

const picker = computed(() => props.selectionLimit !== undefined);
const currentFolder = computed(() => folders.value.find(({ id }) => id === folder.value));
const children = computed(() => folders.value.filter(({ parent_id }) => parent_id === folder.value));
const foldersByID = computed(() => new Map(folders.value.map((item) => [item.id, item])));
function folderPath(id: number) {
    const path: MediaFolder[] = [];
    const visited = new Set<number>();
    let item = foldersByID.value.get(id);
    while (item && !visited.has(item.id)) {
        visited.add(item.id);
        path.unshift(item);
        item = item.parent_id === null ? undefined : foldersByID.value.get(item.parent_id);
    }
    return path;
}
const crumbs = computed(() => folderPath(folder.value));
function folderLabel(item: MediaFolder) {
    if (item.parent_id !== null) return item.name;
    return props.personal ? t('File personali', 'Personal files') : t('Libreria', 'Library');
}

const folderOptions = computed(() =>
    folders.value.map((item) => {
        const path = folderPath(item.id);
        return { value: String(item.id), label: path.map(folderLabel).join(' / '), path };
    }),
);
const parentOptions = computed(() =>
    folderOptions.value.filter(({ path }) => !path.some(({ id }) => id === folder.value)),
);
const formats = computed(() => [
    { value: '', label: t('Tutti', 'All') },
    ...['png', 'jpeg', 'webp'].map((value) => ({ value, label: value.toUpperCase() })),
    ...(picker.value ? [] : [{ value: 'document', label: t('Documenti', 'Documents') }]),
]);
const imageFormats = 'image/jpeg,image/png,image/webp,.jpeg,.jpg,.png,.webp';
const documentFormats = '.pdf,.txt,.md,.log,.csv,.tsv,.zip,.doc,.docx,.xls,.xlsx';
const usages = computed(() => [
    { value: '', label: t('Tutti', 'All') },
    { value: 'used', label: t('In uso', 'In use') },
    { value: 'unused', label: t('Non assegnate', 'Unassigned') },
]);
const sortOptions = computed(() => [
    { value: 'newest', label: t('Più recenti', 'Newest') },
    { value: 'name', label: t('Nome', 'Name') },
    { value: 'size', label: t('Peso del file', 'File size') },
    { value: 'dimensions', label: t('Dimensioni', 'Dimensions') },
]);

function message(cause: unknown) {
    return cause instanceof Error ? cause.message : t('Operazione non riuscita.', 'The operation failed.');
}

function isImage(file: MediaFile) {
    return file.width > 0 && file.height > 0;
}

function extension(file: MediaFile) {
    return file.name.split('.').at(-1)?.toUpperCase();
}

async function load() {
    request?.abort();
    const current = new AbortController();
    request = current;
    loading.value = true;
    const params = new URLSearchParams({
        ...appliedFilters.value,
        folder: String(folder.value),
        page: String(page.value),
        all: String(all.value),
        trash: String(trash.value),
        images_only: String(picker.value),
    });
    try {
        const result = await mediaRequest<MediaListing>(
            `${mediaPath}/files?${params}`,
            'get',
            undefined,
            current.signal,
        );
        if (current.signal.aborted) return;
        files.value = result.files;
        folders.value = result.folders;
        if (folder.value === root.value) folder.value = result.root_id;
        root.value = result.root_id;
        if (page.value > result.files.last_page) {
            page.value = result.files.last_page;
            await load();
        }
    } catch (cause) {
        if (!current.signal.aborted) {
            files.value = undefined;
            error.value = message(cause);
        }
    } finally {
        if (!current.signal.aborted) loading.value = false;
    }
}

function closeDetail() {
    detailRequest?.abort();
    detail.value = undefined;
    confirmPurge.value = false;
}

function refreshAfterMaintenance() {
    closeDetail();
    void load();
}

function browse(id: number, inTrash = false, acrossFolders = false) {
    closeDetail();
    error.value = notice.value = '';
    folderAction.value = undefined;
    folder.value = id;
    all.value = acrossFolders;
    trash.value = inTrash;
    page.value = 1;
    void load();
}

function find() {
    closeDetail();
    error.value = notice.value = '';
    appliedFilters.value = { ...filters, q: filters.q.trim() };
    page.value = 1;
    void load();
}

function resetFilters() {
    Object.assign(filters, defaultFilters);
    appliedFilters.value = { ...defaultFilters };
}

function goToPage(number: number) {
    closeDetail();
    page.value = number;
    void load();
}

async function mutate(action: () => Promise<void>, refreshDetailOnError = false) {
    if (busy.value) return;
    busy.value = true;
    error.value = notice.value = '';
    try {
        await action();
        await load();
    } catch (cause) {
        const file = detail.value?.file;
        if (file && refreshDetailOnError) {
            await show(file);
            await load();
        }
        error.value = message(cause);
    } finally {
        busy.value = false;
    }
}

function upload(event: Event) {
    const input = event.target as HTMLInputElement;
    const pending = Array.from(input.files ?? []);
    input.value = '';
    if (!pending.length) return;
    const destination = folder.value;
    void mutate(async () => {
        const failures: string[] = [];
        const uploaded: MediaFile[] = [];
        for (const file of pending) {
            const data = new FormData();
            data.append(picker.value || /^image\/(?:jpeg|png|webp)$/.test(file.type) ? 'image' : 'file', file);
            data.append('folder_id', String(destination));
            try {
                uploaded.push(await mediaRequest<MediaFile>(`${mediaPath}/files`, 'post', data));
            } catch (cause) {
                failures.push(`${file.name} — ${message(cause)}`);
            }
        }
        error.value = failures.join('\n');
        if (uploaded.length) {
            notice.value = uploaded.every(isImage)
                ? uploaded.length === 1
                    ? t('Immagine caricata.', 'Image uploaded.')
                    : t(`${uploaded.length} immagini caricate.`, `${uploaded.length} images uploaded.`)
                : uploaded.length === 1
                  ? t('File caricato.', 'File uploaded.')
                  : t(`${uploaded.length} file caricati.`, `${uploaded.length} files uploaded.`);
            page.value = 1;
            resetFilters();
            if (props.selectionLimit === 1) selection.value = [uploaded[0]!.id];
            else if (props.selectionLimit)
                selection.value = [...selection.value, ...uploaded.map(({ id }) => id)].slice(0, props.selectionLimit);
        }
    });
}

async function show(file: MediaFile) {
    closeDetail();
    error.value = notice.value = '';
    const current = new AbortController();
    detailRequest = current;
    try {
        const result = await mediaRequest<{ file: MediaFile; uses: MediaUsage[]; in_use: boolean }>(
            mediaFilePath(file.id),
            'get',
            undefined,
            current.signal,
        );
        if (current.signal.aborted) return;
        detail.value = result;
        fileName.value = result.file.name;
        fileFolder.value = result.file.folder_id;
    } catch (cause) {
        if (!current.signal.aborted) error.value = message(cause);
    }
}

function toggle(file: MediaFile) {
    if (!picker.value) {
        void show(file);
        return;
    }
    if (selection.value.includes(file.id)) {
        selection.value = selection.value.filter((id) => id !== file.id);
    } else if (props.selectionLimit === 1) {
        selection.value = [file.id];
    } else if (selection.value.length < (props.selectionLimit ?? 0)) {
        selection.value = [...selection.value, file.id];
    }
}

function openFolderForm(action: 'create' | 'edit') {
    folderName.value = action === 'edit' ? (currentFolder.value?.name ?? '') : '';
    folderParent.value = currentFolder.value?.parent_id ?? root.value;
    folderAction.value = action;
}

function saveFolder() {
    const action = folderAction.value;
    const path = `${mediaPath}/folders`;
    void mutate(async () => {
        if (action === 'create') {
            const created = await mediaRequest<MediaFolder>(path, 'post', {
                name: folderName.value,
                parent_id: folder.value,
            });
            folder.value = created.id;
            all.value = false;
            page.value = 1;
            resetFilters();
        } else {
            await mediaRequest(`${path}/${folder.value}`, 'put', {
                name: folderName.value,
                parent_id: folderParent.value,
            });
        }
        folderAction.value = undefined;
        notice.value = t('Cartella salvata.', 'Folder saved.');
    });
}

function deleteFolder() {
    const name = currentFolder.value?.name;
    if (!name || !window.confirm(t(`Eliminare la cartella «${name}»?`, `Delete the folder “${name}”?`))) return;
    const parent = currentFolder.value?.parent_id ?? root.value;
    void mutate(async () => {
        await mediaRequest(`${mediaPath}/folders/${folder.value}`, 'delete');
        folder.value = parent;
        page.value = 1;
        notice.value = t('Cartella eliminata.', 'Folder deleted.');
    });
}

function saveFile() {
    if (!detail.value) return;
    const file = detail.value.file;
    void mutate(async () => {
        await mediaRequest(mediaFilePath(file.id), 'put', { name: fileName.value, folder_id: fileFolder.value });
        await show(file);
        notice.value = isImage(file)
            ? t('Immagine aggiornata.', 'Image updated.')
            : t('Documento aggiornato.', 'Document updated.');
    });
}

function copyFile() {
    if (!detail.value) return;
    const source = detail.value.file;
    void mutate(async () => {
        const copy = await mediaRequest<MediaFile>(mediaFilePath(source.id) + '/copies', 'post', {
            name: fileName.value,
            folder_id: fileFolder.value,
        });
        folder.value = copy.folder_id;
        all.value = false;
        page.value = 1;
        resetFilters();
        await show(copy);
        notice.value = t('Copia creata.', 'Copy created.');
    });
}

function changeFile(operation: 'trash' | 'restore' | 'purge') {
    if (!detail.value) return;
    const file = detail.value.file;
    const path = mediaFilePath(file.id);
    void mutate(async () => {
        if (operation === 'trash') await mediaRequest(path, 'delete');
        else
            await mediaRequest(
                `${path}/${operation}`,
                'post',
                operation === 'purge' ? { confirm: confirmPurge.value } : {},
            );
        closeDetail();
        notice.value = {
            trash: isImage(file)
                ? t('Immagine spostata nel cestino.', 'Image moved to trash.')
                : t('Documento spostato nel cestino.', 'Document moved to trash.'),
            restore: isImage(file)
                ? t('Immagine ripristinata.', 'Image restored.')
                : t('Documento ripristinato.', 'Document restored.'),
            purge: isImage(file)
                ? t('Immagine eliminata.', 'Image deleted.')
                : t('Documento eliminato.', 'Document deleted.'),
        }[operation];
    }, true);
}

onMounted(() => {
    if (!props.initialListing || page.value > props.initialListing.files.last_page) void load();
});
onBeforeUnmount(() => {
    request?.abort();
    detailRequest?.abort();
});
const allowed = useAdminPermissions();
const canWrite = () => props.personal || allowed('media.write');
</script>

<template>
    <div class="grid min-w-0 gap-4">
        <div class="flex flex-wrap items-end justify-between gap-3">
            <div v-if="!picker" class="flex gap-2" :aria-label="t('Sezione della libreria', 'Library section')">
                <Button
                    :variant="trash ? 'sabbia' : 'primary'"
                    :aria-pressed="!trash"
                    :disabled="busy"
                    @click="browse(root, false, true)"
                    >{{ t('Libreria', 'Library') }}</Button
                >
                <Button
                    :variant="trash ? 'primary' : 'sabbia'"
                    :aria-pressed="trash"
                    :disabled="busy"
                    @click="browse(root, true)"
                    >{{ t('Cestino', 'Trash') }}</Button
                >
            </div>
            <div v-if="canWrite() && !trash" class="flex flex-wrap gap-2">
                <Button variant="sabbia" icon="plus" :disabled="busy" @click="openFolderForm('create')">{{
                    t('Nuova cartella', 'New folder')
                }}</Button>
                <label
                    class="inline-flex min-h-11 cursor-pointer items-center gap-2 rounded-lg bg-mare-600 px-4 font-semibold text-white hover:bg-mare-800 focus-within:outline-2 focus-within:outline-offset-2 focus-within:outline-mare-800"
                    :class="{ 'opacity-60': busy }"
                >
                    <Icon name="plus" size="sm" />
                    {{
                        busy
                            ? t('Operazione in corso…', 'Working…')
                            : picker
                              ? t('Carica immagini', 'Upload images')
                              : t('Carica file', 'Upload files')
                    }}
                    <input
                        type="file"
                        class="sr-only"
                        multiple
                        :accept="picker ? imageFormats : `${imageFormats},${documentFormats}`"
                        :disabled="busy"
                        @change="upload"
                    />
                </label>
            </div>
        </div>

        <MediaMaintenance
            v-if="!picker && canWrite() && (!personal || trash)"
            :trash="trash"
            :library-path="mediaPath"
            @completed="refreshAfterMaintenance"
        />

        <form
            class="grid min-w-0 grid-cols-2 items-end gap-3 rounded-xl border border-sabbia-700/30 bg-white p-3 lg:grid-cols-[minmax(0,1.3fr)_repeat(3,minmax(0,1fr))_auto]"
            role="search"
            :aria-label="
                picker ? t('Cerca immagini', 'Search images') : t('Cerca nella libreria', 'Search the library')
            "
            @submit.prevent="find"
        >
            <div class="col-span-2 lg:col-span-1">
                <FormInput
                    :id="`${uid}-search`"
                    :label="t('Cerca per nome', 'Search by name')"
                    type="search"
                    :value="filters.q"
                    maxlength="180"
                    @input="filters.q = ($event.target as HTMLInputElement).value"
                />
            </div>
            <FormSelect
                :id="`${uid}-format`"
                v-model="filters.format"
                :label="t('Formato', 'Format')"
                :options="formats"
            />
            <FormSelect
                :id="`${uid}-usage`"
                v-model="filters.usage"
                :label="t('Utilizzo', 'Usage')"
                :options="usages"
            />
            <FormSelect
                :id="`${uid}-sort`"
                v-model="filters.sort"
                :label="t('Ordina per', 'Sort by')"
                :options="sortOptions"
            />
            <Button type="submit" variant="cielo" :disabled="busy">{{ t('Applica filtri', 'Apply filters') }}</Button>
            <button
                v-if="filtering || appliedFilters.sort !== defaultFilters.sort"
                type="button"
                class="col-span-2 w-fit text-sm font-medium text-mare-800 hover:underline lg:col-span-full"
                :disabled="busy"
                @click="
                    resetFilters();
                    find();
                "
            >
                {{ t('Azzera filtri', 'Reset filters') }}
            </button>
        </form>

        <p
            v-if="error"
            class="rounded-md border border-red-200 bg-red-50 px-3 py-2 text-sm whitespace-pre-line text-red-800"
            role="alert"
        >
            {{ error }}
        </p>
        <p v-if="notice" class="text-sm font-medium text-mare-800" role="status">{{ notice }}</p>

        <div
            v-if="!trash"
            class="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-sabbia-700/30 bg-sabbia-200/30 px-3 py-2"
        >
            <nav class="flex flex-wrap items-center gap-2 text-sm" :aria-label="t('Percorso cartella', 'Folder path')">
                <button
                    type="button"
                    class="font-semibold text-mare-800 hover:underline"
                    :aria-current="all ? 'page' : undefined"
                    :disabled="busy"
                    @click="browse(root, false, true)"
                >
                    {{ picker ? t('Tutte le immagini', 'All images') : t('Tutti i file', 'All files') }}
                </button>
                <template v-for="item in all ? [] : crumbs" :key="item.id">
                    <span aria-hidden="true" class="text-sabbia-800">/</span>
                    <button
                        type="button"
                        class="wrap-anywhere font-semibold text-mare-800 hover:underline"
                        :aria-current="item.id === folder ? 'page' : undefined"
                        :disabled="busy"
                        @click="browse(item.id)"
                    >
                        {{ folderLabel(item) }}
                    </button>
                </template>
            </nav>
            <div v-if="canWrite() && !picker && folder !== root" class="flex flex-wrap gap-3 text-sm">
                <button
                    type="button"
                    class="font-medium text-mare-800 hover:underline"
                    :disabled="busy"
                    @click="openFolderForm('edit')"
                >
                    {{ t('Sposta o rinomina', 'Move or rename') }}
                </button>
                <button
                    type="button"
                    class="font-medium text-red-700 hover:underline"
                    :disabled="busy"
                    @click="deleteFolder"
                >
                    {{ t('Elimina cartella', 'Delete folder') }}
                </button>
            </div>
        </div>

        <form v-if="folderAction" class="flex flex-wrap items-end gap-3" @submit.prevent="saveFolder">
            <FormInput
                :id="`${uid}-folder`"
                :label="t('Nome cartella', 'Folder name')"
                required
                maxlength="120"
                :value="folderName"
                @input="folderName = ($event.target as HTMLInputElement).value"
            />
            <FormSelect
                v-if="folderAction === 'edit'"
                :id="`${uid}-folder-parent`"
                :label="t('Cartella di destinazione', 'Destination folder')"
                :options="parentOptions"
                :model-value="String(folderParent)"
                @update:model-value="folderParent = Number($event)"
            />
            <Button type="submit" :disabled="busy">{{ t('Salva cartella', 'Save folder') }}</Button>
            <Button variant="sabbia" @click="folderAction = undefined">{{ t('Annulla', 'Cancel') }}</Button>
        </form>

        <div
            v-if="!trash && children.length"
            class="flex flex-wrap gap-2"
            :aria-label="t('Sottocartelle', 'Subfolders')"
        >
            <Button
                v-for="child in children"
                :key="child.id"
                variant="sabbia"
                icon="folder"
                :disabled="busy"
                @click="browse(child.id)"
                >{{ child.name }}</Button
            >
        </div>

        <div class="grid gap-4" :class="{ 'xl:grid-cols-[minmax(0,1fr)_minmax(17rem,21rem)]': detail }">
            <section
                class="min-w-0"
                :aria-label="picker ? t('Immagini', 'Images') : t('File della libreria', 'Library files')"
                :aria-busy="loading"
            >
                <p v-if="loading && !files" class="py-6 text-sm text-zinc-600" role="status">
                    {{ t('Caricamento…', 'Loading…') }}
                </p>
                <p
                    v-else-if="files && !files.data.length"
                    class="rounded-xl border border-dashed border-sabbia-700/50 bg-white px-4 py-8 text-center text-sm text-zinc-600"
                >
                    {{
                        trash && !filtering
                            ? t('Il cestino è vuoto.', 'Trash is empty.')
                            : picker
                              ? t('Nessuna immagine trovata.', 'No images found.')
                              : t('Nessun file trovato.', 'No files found.')
                    }}
                </p>
                <ul v-else-if="files" class="grid grid-cols-2 gap-3 sm:grid-cols-[repeat(auto-fill,minmax(9rem,1fr))]">
                    <li v-for="file in files.data" :key="file.id" class="min-w-0">
                        <button
                            type="button"
                            class="group w-full overflow-hidden rounded-xl border bg-white text-left shadow-sm hover:border-mare-600 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-mare-800 disabled:opacity-55"
                            :class="
                                selection.includes(file.id) || detail?.file.id === file.id
                                    ? 'border-mare-600 ring-2 ring-mare-600'
                                    : 'border-sabbia-700/30'
                            "
                            :aria-pressed="selection.includes(file.id) || detail?.file.id === file.id"
                            :disabled="
                                busy ||
                                loading ||
                                (picker &&
                                    (excluded?.includes(mediaRef(file.id)) ||
                                        (selectionLimit !== 1 &&
                                            selection.length >= (selectionLimit ?? 0) &&
                                            !selection.includes(file.id))))
                            "
                            @click="toggle(file)"
                        >
                            <div class="relative grid aspect-[4/3] place-items-center overflow-hidden bg-sabbia-200/30">
                                <img
                                    v-if="isImage(file) && !file.purging"
                                    :src="preview(file.id)"
                                    alt=""
                                    loading="lazy"
                                    decoding="async"
                                    class="h-full w-full object-contain"
                                />
                                <Icon v-else :name="isImage(file) ? 'image' : 'document'" class="text-sabbia-900" />
                                <span
                                    v-if="selection.includes(file.id)"
                                    class="absolute top-2 right-2 grid size-6 place-items-center rounded-full bg-mare-800 text-white"
                                    ><Icon name="check" size="sm"
                                /></span>
                            </div>
                            <span
                                class="block truncate px-3 pt-2 text-sm font-semibold text-zinc-900"
                                :title="file.name"
                                >{{ file.name }}</span
                            >
                            <span class="block px-3 pb-2 text-xs text-zinc-600">{{
                                isImage(file) ? `${file.width} × ${file.height}` : extension(file)
                            }}</span>
                        </button>
                    </li>
                </ul>
                <nav
                    v-if="files && files.last_page > 1"
                    class="mt-4 flex flex-wrap items-center justify-between gap-2 text-sm"
                    :aria-label="t('Pagine della libreria', 'Library pages')"
                >
                    <Button
                        variant="sabbia"
                        size="sm"
                        :disabled="page === 1 || loading || busy"
                        @click="goToPage(page - 1)"
                        >{{ t('Precedente', 'Previous') }}</Button
                    >
                    <span>{{ t(`Pagina ${page} di ${files.last_page}`, `Page ${page} of ${files.last_page}`) }}</span>
                    <Button
                        variant="sabbia"
                        size="sm"
                        :disabled="page === files.last_page || loading || busy"
                        @click="goToPage(page + 1)"
                        >{{ t('Successiva', 'Next') }}</Button
                    >
                </nav>
            </section>

            <aside
                v-if="detail"
                class="grid min-w-0 self-start gap-3 rounded-xl border border-sabbia-700/30 bg-white p-4"
                :aria-label="
                    isImage(detail.file)
                        ? t('Dettaglio immagine', 'Image details')
                        : t('Dettaglio documento', 'Document details')
                "
            >
                <div class="flex flex-wrap items-center justify-between gap-2">
                    <h2 class="text-base font-semibold text-zinc-900">
                        {{
                            isImage(detail.file)
                                ? t('Dettaglio immagine', 'Image details')
                                : t('Dettaglio documento', 'Document details')
                        }}
                    </h2>
                    <Button variant="sabbia" size="sm" :disabled="busy" @click="closeDetail">{{
                        t('Chiudi', 'Close')
                    }}</Button>
                </div>
                <p class="break-all font-medium">{{ detail.file.name }}</p>
                <p class="text-sm text-zinc-600">
                    {{ isImage(detail.file) ? detail.file.content_type : extension(detail.file) }} ·
                    <template v-if="isImage(detail.file)"
                        >{{ detail.file.width }} × {{ detail.file.height }} ·
                    </template>
                    {{ Math.ceil(detail.file.byte_size / 1024) }} KB
                </p>
                <div v-if="!detail.file.purging" class="flex flex-wrap gap-3 text-sm font-medium text-mare-800">
                    <a
                        v-if="isImage(detail.file)"
                        :href="preview(detail.file.id, true)"
                        target="_blank"
                        rel="noopener"
                        class="hover:underline"
                        >{{ t('Apri originale', 'Open original') }}</a
                    >
                    <a :href="`${mediaFilePath(detail.file.id)}/download`" class="hover:underline">{{
                        t('Scarica', 'Download')
                    }}</a>
                </div>
                <div v-if="isImage(detail.file)">
                    <Badge :variant="detail.in_use ? 'cielo' : 'sabbia'">{{
                        detail.in_use ? t('In uso', 'In use') : t('Non assegnata', 'Unassigned')
                    }}</Badge>
                    <ul v-if="detail.uses.length" class="mt-2 grid gap-1 text-sm">
                        <li v-for="(use, index) in detail.uses" :key="index">
                            <Link
                                :href="
                                    use.admin_url ??
                                    (use.variant_sku
                                        ? `/admin/catalog/products/${use.product_id}/variants?q=${encodeURIComponent(use.variant_sku)}`
                                        : `/admin/catalog/products/${use.product_id}#panel-image`)
                                "
                                class="text-mare-800 hover:underline"
                                >{{ use.name }} · {{ use.role }}</Link
                            >
                        </li>
                    </ul>
                </div>
                <template v-if="canWrite() && !detail.file.trashed_at">
                    <form class="grid gap-3 border-t border-sabbia-700/30 pt-3" @submit.prevent="saveFile">
                        <FormInput
                            :id="`${uid}-file-name`"
                            :label="
                                isImage(detail.file)
                                    ? t('Nome immagine', 'Image name')
                                    : t('Nome documento', 'Document name')
                            "
                            :value="fileName"
                            required
                            maxlength="180"
                            @input="fileName = ($event.target as HTMLInputElement).value"
                        />
                        <FormSelect
                            :id="`${uid}-file-folder`"
                            :label="t('Cartella', 'Folder')"
                            :options="folderOptions"
                            :model-value="String(fileFolder)"
                            @update:model-value="fileFolder = Number($event)"
                        />
                        <div class="flex flex-wrap gap-2">
                            <Button type="submit" variant="cielo" :disabled="busy">{{
                                t('Salva nome e cartella', 'Save name and folder')
                            }}</Button>
                            <Button variant="sabbia" :disabled="busy || !fileName.trim()" @click="copyFile">{{
                                t('Copia nella cartella', 'Copy to folder')
                            }}</Button>
                        </div>
                    </form>
                    <Button
                        v-if="canWrite()"
                        variant="sabbia"
                        :disabled="busy || detail.in_use"
                        @click="changeFile('trash')"
                        >{{ t('Sposta nel cestino', 'Move to trash') }}</Button
                    >
                </template>
                <template v-else-if="canWrite() && detail.file.trashed_at">
                    <Button v-if="canWrite() && !detail.file.purging" :disabled="busy" @click="changeFile('restore')">{{
                        t('Ripristina', 'Restore')
                    }}</Button>
                    <p v-else class="text-sm text-zinc-600">
                        {{
                            t(
                                'Eliminazione incompleta. Conferma per riprovare.',
                                'Deletion is incomplete. Confirm to try again.',
                            )
                        }}
                    </p>
                    <label class="flex items-center gap-2 text-sm">
                        <FormCheckbox v-model="confirmPurge" />
                        {{ t('Confermo l’eliminazione definitiva', 'Confirm permanent deletion') }}
                    </label>
                    <Button
                        v-if="canWrite()"
                        variant="sabbia"
                        class="text-red-800"
                        :disabled="busy || !confirmPurge"
                        @click="changeFile('purge')"
                        >{{ t('Elimina definitivamente', 'Delete permanently') }}</Button
                    >
                </template>
            </aside>
        </div>

        <div
            v-if="picker"
            class="sticky bottom-0 flex flex-wrap items-center justify-between gap-3 border-t border-zinc-200 bg-white py-3"
        >
            <span class="text-sm text-zinc-700" aria-live="polite">{{
                selection.length === 1
                    ? t('1 immagine selezionata', '1 image selected')
                    : t(`${selection.length} immagini selezionate`, `${selection.length} images selected`)
            }}</span>
            <Button :disabled="!selection.length || busy" @click="emit('select', selection.map(mediaRef))">{{
                selectionLimit === 1 ? t('Usa immagine', 'Use image') : t('Aggiungi alla galleria', 'Add to gallery')
            }}</Button>
        </div>
    </div>
</template>
