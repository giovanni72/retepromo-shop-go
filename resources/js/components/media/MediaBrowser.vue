<script setup lang="ts">
import { Link } from '@inertiajs/vue3';
import { computed, onBeforeUnmount, onMounted, ref, useId } from 'vue';

import Badge from '../Badge.vue';
import Button from '../Button.vue';
import FormInput from '../FormInput.vue';
import FormSelect from '../FormSelect.vue';
import Icon from '../Icon.vue';
import type { Page } from '../../types/catalog';
import {
    mediaFilePath,
    mediaPath,
    mediaRef,
    mediaRequest,
    previewUrl,
    type MediaFile,
    type MediaFolder,
    type MediaUsage,
} from '../../types/media';

const props = defineProps<{ selectionLimit?: number; excluded?: string[] }>();
const emit = defineEmits<{ select: [files: string[]] }>();
const uid = useId();
const root = 1;
const folder = ref(root);
const folders = ref<MediaFolder[]>([]);
const files = ref<Page<MediaFile>>();
const page = ref(1);
const search = ref('');
const activeSearch = ref('');
const trash = ref(false);
const busy = ref(false);
const loading = ref(true);
const error = ref('');
const notice = ref('');
const selection = ref<number[]>([]);
const detail = ref<{ file: MediaFile; uses: MediaUsage[] }>();
const fileName = ref('');
const fileFolder = ref(root);
const folderName = ref('');
const folderAction = ref<'create' | 'rename'>();
const confirmPurge = ref(false);
let request: AbortController | undefined;
let detailRequest: AbortController | undefined;

const picker = computed(() => props.selectionLimit !== undefined);
const currentFolder = computed(() => folders.value.find(({ id }) => id === folder.value));
const children = computed(() => folders.value.filter(({ parent_id }) => parent_id === folder.value));
const crumbs = computed(() => {
    const path: MediaFolder[] = [];
    let item = currentFolder.value;
    while (item) {
        path.unshift(item);
        const parent = item.parent_id;
        item = folders.value.find(({ id }) => id === parent);
    }
    return path;
});
const folderOptions = computed(() =>
    folders.value.map((item) => {
        const path = [item.name];
        let parent = folders.value.find(({ id }) => id === item.parent_id);
        while (parent) {
            path.unshift(parent.name);
            const parentID = parent.parent_id;
            parent = folders.value.find(({ id }) => id === parentID);
        }
        return { value: String(item.id), label: path.join(' / ') };
    }),
);

function message(cause: unknown) {
    return cause instanceof Error ? cause.message : 'Operazione non riuscita.';
}

async function load() {
    request?.abort();
    const current = new AbortController();
    request = current;
    loading.value = true;
    const params = new URLSearchParams({
        folder: String(folder.value),
        page: String(page.value),
        q: activeSearch.value,
        trash: String(trash.value),
    });
    try {
        const result = await mediaRequest<{ files: Page<MediaFile>; folders: MediaFolder[] }>(
            `${mediaPath}/files?${params}`,
            'get',
            undefined,
            current.signal,
        );
        if (current.signal.aborted) return;
        files.value = result.files;
        folders.value = result.folders;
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

function browse(id: number, inTrash = false) {
    closeDetail();
    error.value = notice.value = '';
    folderAction.value = undefined;
    folder.value = id;
    trash.value = inTrash;
    page.value = 1;
    search.value = activeSearch.value = '';
    void load();
}

function find() {
    closeDetail();
    error.value = notice.value = '';
    activeSearch.value = search.value.trim();
    page.value = 1;
    void load();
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
            data.append('image', file);
            data.append('folder_id', String(destination));
            try {
                uploaded.push(await mediaRequest<MediaFile>(`${mediaPath}/files`, 'post', data));
            } catch (cause) {
                failures.push(`${file.name} — ${message(cause)}`);
            }
        }
        error.value = failures.join('\n');
        if (uploaded.length) {
            notice.value = uploaded.length === 1 ? 'Immagine caricata.' : `${uploaded.length} immagini caricate.`;
            page.value = 1;
            search.value = activeSearch.value = '';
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
        const result = await mediaRequest<{ file: MediaFile; uses: MediaUsage[] }>(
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

function openFolderForm(action: 'create' | 'rename') {
    folderName.value = action === 'rename' ? (currentFolder.value?.name ?? '') : '';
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
            page.value = 1;
            search.value = activeSearch.value = '';
        } else {
            await mediaRequest(`${path}/${folder.value}`, 'put', { name: folderName.value });
        }
        folderAction.value = undefined;
        notice.value = 'Cartella salvata.';
    });
}

function deleteFolder() {
    if (!window.confirm(`Eliminare la cartella «${currentFolder.value?.name}»?`)) return;
    const parent = currentFolder.value?.parent_id ?? root;
    void mutate(async () => {
        await mediaRequest(`${mediaPath}/folders/${folder.value}`, 'delete');
        folder.value = parent;
        page.value = 1;
        notice.value = 'Cartella eliminata.';
    });
}

function saveFile() {
    if (!detail.value) return;
    const file = detail.value.file;
    void mutate(async () => {
        await mediaRequest(mediaFilePath(file.id), 'put', { name: fileName.value, folder_id: fileFolder.value });
        await show(file);
        notice.value = 'Immagine aggiornata.';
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
            trash: 'Immagine spostata nel cestino.',
            restore: 'Immagine ripristinata.',
            purge: 'Immagine eliminata.',
        }[operation];
    }, true);
}

onMounted(load);
onBeforeUnmount(() => {
    request?.abort();
    detailRequest?.abort();
});
</script>

<template>
    <div class="grid min-w-0 gap-4">
        <div class="flex flex-wrap items-end justify-between gap-3">
            <div v-if="!picker" class="flex gap-2" aria-label="Sezione della libreria">
                <Button
                    :variant="trash ? 'sabbia' : 'primary'"
                    :aria-pressed="!trash"
                    :disabled="busy"
                    @click="browse(root)"
                    >Libreria</Button
                >
                <Button
                    :variant="trash ? 'primary' : 'sabbia'"
                    :aria-pressed="trash"
                    :disabled="busy"
                    @click="browse(root, true)"
                    >Cestino</Button
                >
            </div>
            <form class="flex min-w-0 flex-wrap items-end gap-2" role="search" @submit.prevent="find">
                <FormInput
                    :id="`${uid}-search`"
                    label="Cerca per nome"
                    type="search"
                    :value="search"
                    maxlength="180"
                    @input="search = ($event.target as HTMLInputElement).value"
                />
                <Button type="submit" variant="cielo" :disabled="busy">Cerca</Button>
            </form>
            <div v-if="!trash" class="flex flex-wrap gap-2">
                <Button variant="sabbia" icon="plus" :disabled="busy" @click="openFolderForm('create')"
                    >Nuova cartella</Button
                >
                <label
                    class="inline-flex min-h-11 cursor-pointer items-center gap-2 rounded-lg bg-mare-700 px-4 font-semibold text-white hover:bg-mare-800 focus-within:outline-2 focus-within:outline-offset-2 focus-within:outline-mare-800"
                    :class="{ 'opacity-60': busy }"
                >
                    <Icon name="plus" size="sm" />
                    {{ busy ? 'Operazione in corso…' : 'Carica immagini' }}
                    <input
                        type="file"
                        class="sr-only"
                        multiple
                        accept="image/jpeg,image/png,image/webp"
                        :disabled="busy"
                        @change="upload"
                    />
                </label>
            </div>
        </div>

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
            class="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-sabbia-400/40 bg-sabbia-100 px-3 py-2"
        >
            <nav class="flex flex-wrap items-center gap-2 text-sm" aria-label="Percorso cartella">
                <template v-for="(item, index) in crumbs" :key="item.id">
                    <span v-if="index" aria-hidden="true" class="text-sabbia-800">/</span>
                    <button
                        type="button"
                        class="font-semibold text-mare-800 hover:underline"
                        :aria-current="item.id === folder && !activeSearch ? 'page' : undefined"
                        :disabled="busy"
                        @click="browse(item.id)"
                    >
                        {{ item.name }}
                    </button>
                </template>
            </nav>
            <div v-if="!picker && folder !== root && !activeSearch" class="flex gap-3 text-sm">
                <button
                    type="button"
                    class="font-medium text-mare-800 hover:underline"
                    :disabled="busy"
                    @click="openFolderForm('rename')"
                >
                    Rinomina cartella
                </button>
                <button
                    type="button"
                    class="font-medium text-red-700 hover:underline"
                    :disabled="busy"
                    @click="deleteFolder"
                >
                    Elimina cartella
                </button>
            </div>
        </div>

        <form v-if="folderAction" class="flex flex-wrap items-end gap-3" @submit.prevent="saveFolder">
            <FormInput
                :id="`${uid}-folder`"
                label="Nome cartella"
                required
                maxlength="120"
                :value="folderName"
                @input="folderName = ($event.target as HTMLInputElement).value"
            />
            <Button type="submit" :disabled="busy">Salva cartella</Button>
            <Button variant="sabbia" @click="folderAction = undefined">Annulla</Button>
        </form>

        <div v-if="!trash && !activeSearch && children.length" class="flex flex-wrap gap-2" aria-label="Sottocartelle">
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
            <section class="min-w-0" aria-label="Immagini" :aria-busy="loading">
                <p v-if="loading && !files" class="py-6 text-sm text-zinc-600" role="status">Caricamento…</p>
                <p
                    v-else-if="files && !files.data.length"
                    class="rounded-xl border border-dashed border-sabbia-600 bg-white px-4 py-8 text-center text-sm text-zinc-600"
                >
                    {{ trash ? 'Il cestino è vuoto.' : 'Nessuna immagine trovata.' }}
                </p>
                <ul v-else-if="files" class="grid grid-cols-2 gap-3 sm:grid-cols-[repeat(auto-fill,minmax(9rem,1fr))]">
                    <li v-for="file in files.data" :key="file.id" class="min-w-0">
                        <button
                            type="button"
                            class="group w-full overflow-hidden rounded-xl border bg-white text-left shadow-sm hover:border-mare-600 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-mare-800 disabled:opacity-55"
                            :class="
                                selection.includes(file.id) || detail?.file.id === file.id
                                    ? 'border-mare-600 ring-2 ring-mare-600'
                                    : 'border-sabbia-500/60'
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
                            <div class="relative grid aspect-[4/3] place-items-center overflow-hidden bg-sabbia-100">
                                <img
                                    v-if="!file.purging"
                                    :src="previewUrl(mediaRef(file.id))"
                                    alt=""
                                    loading="lazy"
                                    decoding="async"
                                    class="h-full w-full object-contain"
                                />
                                <Icon v-else name="image" class="text-sabbia-800" />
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
                            <span class="block px-3 pb-2 text-xs text-zinc-600"
                                >{{ file.width }} × {{ file.height }}</span
                            >
                        </button>
                    </li>
                </ul>
                <nav
                    v-if="files && files.last_page > 1"
                    class="mt-4 flex flex-wrap items-center justify-between gap-2 text-sm"
                    aria-label="Pagine della libreria"
                >
                    <Button
                        variant="sabbia"
                        size="sm"
                        :disabled="page === 1 || loading || busy"
                        @click="goToPage(page - 1)"
                        >Precedente</Button
                    >
                    <span>Pagina {{ page }} di {{ files.last_page }}</span>
                    <Button
                        variant="sabbia"
                        size="sm"
                        :disabled="page === files.last_page || loading || busy"
                        @click="goToPage(page + 1)"
                        >Successiva</Button
                    >
                </nav>
            </section>

            <aside
                v-if="detail"
                class="grid min-w-0 self-start gap-3 rounded-xl border border-sabbia-500/60 bg-white p-4"
                aria-label="Dettaglio immagine"
            >
                <div class="flex flex-wrap items-center justify-between gap-2">
                    <h2 class="text-base font-semibold text-zinc-900">Dettaglio immagine</h2>
                    <Button variant="sabbia" size="sm" :disabled="busy" @click="closeDetail">Chiudi</Button>
                </div>
                <p class="break-all font-medium">{{ detail.file.name }}</p>
                <p class="text-sm text-zinc-600">
                    {{ detail.file.content_type }} · {{ detail.file.width }} × {{ detail.file.height }} ·
                    {{ Math.ceil(detail.file.byte_size / 1024) }} KB
                </p>
                <div v-if="!detail.file.purging" class="flex flex-wrap gap-3 text-sm font-medium text-mare-800">
                    <a
                        :href="previewUrl(mediaRef(detail.file.id), true)"
                        target="_blank"
                        rel="noopener"
                        class="hover:underline"
                        >Apri originale</a
                    >
                    <a :href="`${mediaFilePath(detail.file.id)}/download`" class="hover:underline">Scarica</a>
                </div>
                <div>
                    <Badge :variant="detail.uses.length ? 'cielo' : 'sabbia'">{{
                        detail.uses.length ? 'In uso' : 'Non assegnata'
                    }}</Badge>
                    <ul v-if="detail.uses.length" class="mt-2 grid gap-1 text-sm">
                        <li v-for="(use, index) in detail.uses" :key="index">
                            <Link
                                :href="
                                    use.variant_sku
                                        ? `/admin/catalog/products/${use.product_id}/variants?q=${encodeURIComponent(use.variant_sku)}`
                                        : `/admin/catalog/products/${use.product_id}#panel-image`
                                "
                                class="text-mare-800 hover:underline"
                                >{{ use.name }} · {{ use.role }}</Link
                            >
                        </li>
                    </ul>
                </div>
                <template v-if="!detail.file.trashed_at">
                    <form class="grid gap-3 border-t border-sabbia-400/60 pt-3" @submit.prevent="saveFile">
                        <FormInput
                            :id="`${uid}-file-name`"
                            label="Nome immagine"
                            :value="fileName"
                            required
                            maxlength="180"
                            @input="fileName = ($event.target as HTMLInputElement).value"
                        />
                        <FormSelect
                            :id="`${uid}-file-folder`"
                            label="Cartella"
                            :options="folderOptions"
                            :model-value="String(fileFolder)"
                            @update:model-value="fileFolder = Number($event)"
                        />
                        <Button type="submit" variant="cielo" :disabled="busy">Salva nome e cartella</Button>
                    </form>
                    <Button variant="sabbia" :disabled="busy || detail.uses.length > 0" @click="changeFile('trash')"
                        >Sposta nel cestino</Button
                    >
                </template>
                <template v-else>
                    <Button v-if="!detail.file.purging" :disabled="busy" @click="changeFile('restore')"
                        >Ripristina</Button
                    >
                    <p v-else class="text-sm text-zinc-600">Eliminazione incompleta. Conferma per riprovare.</p>
                    <label class="flex items-center gap-2 text-sm">
                        <input v-model="confirmPurge" type="checkbox" class="accent-mare-800" /> Confermo l’eliminazione
                        definitiva
                    </label>
                    <Button
                        variant="sabbia"
                        class="text-red-800"
                        :disabled="busy || !confirmPurge"
                        @click="changeFile('purge')"
                        >Elimina definitivamente</Button
                    >
                </template>
            </aside>
        </div>

        <div
            v-if="picker"
            class="sticky bottom-0 flex flex-wrap items-center justify-between gap-3 border-t border-zinc-200 bg-white py-3"
        >
            <span class="text-sm text-zinc-700" aria-live="polite">{{ selection.length }} selezionate</span>
            <Button :disabled="!selection.length || busy" @click="emit('select', selection.map(mediaRef))">{{
                selectionLimit === 1 ? 'Usa immagine' : 'Aggiungi alla galleria'
            }}</Button>
        </div>
    </div>
</template>
