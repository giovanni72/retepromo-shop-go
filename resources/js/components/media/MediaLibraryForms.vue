<script setup lang="ts">
import { Link, usePage } from '@inertiajs/vue3';
import { computed } from 'vue';

import { useAdminLanguage } from '../../composables/adminLanguage';
import { useAdminPermissions } from '../../composables/adminPermissions';
import {
    mediaPath,
    personalMediaPath,
    type MediaFilter,
    type MediaFolder,
    type MediaListing,
    type MediaMaintenanceRun,
} from '../../types/media';
import Button from '../Button.vue';
import FormInput from '../FormInput.vue';
import MediaLibraryForm from './MediaLibraryForm.vue';

const props = defineProps<{
    personal: boolean;
    listing: MediaListing;
    filter: MediaFilter;
    csrfToken: string;
    maintenance?: MediaMaintenanceRun | null;
}>();

const page = usePage();
const { t } = useAdminLanguage();
const allowed = useAdminPermissions();
const path = props.personal ? personalMediaPath : mediaPath;
const canWrite = computed(() => props.personal || allowed('media.write'));
const folders = computed(() => props.listing.folders ?? []);
const current = computed(() => folders.value.find(({ id }) => id === props.filter.folder));
const folderIndex = computed(() => new Map(folders.value.map((folder) => [folder.id, folder])));
const errorMessages = computed(() => Object.values(page.props.errors ?? {}).flat());
const operationPending = computed(() => props.maintenance && props.maintenance.state !== 'completed');

function folderLabel(folder: MediaFolder) {
    const names: string[] = [];
    const visited = new Set<number>();
    for (
        let entry: MediaFolder | undefined = folder;
        entry && !visited.has(entry.id);
        entry = folderIndex.value.get(entry.parent_id ?? 0)
    ) {
        visited.add(entry.id);
        names.unshift(
            entry.parent_id
                ? entry.name
                : props.personal
                  ? t('File personali', 'Personal files')
                  : t('Libreria', 'Library'),
        );
    }
    return names.join(' / ');
}

function libraryURL(endpoint: string, trash = props.filter.trash, folder = props.filter.folder) {
    const query = new URLSearchParams();
    if (trash) query.set('trash', 'true');
    if (folder) query.set('folder', String(folder));
    for (const key of ['q', 'format', 'usage', 'sort'] as const) {
        if (props.filter[key]) query.set(key, props.filter[key]);
    }
    return query.size ? `${endpoint}?${query}` : endpoint;
}
</script>

<template>
    <nav class="flex flex-wrap gap-4 text-sm font-medium" :aria-label="t('Vista della libreria', 'Library view')">
        <Link
            :href="libraryURL(path, false)"
            :aria-current="!filter.trash ? 'page' : undefined"
            class="text-mare-800 underline underline-offset-4"
        >
            {{ t('File', 'Files') }}
        </Link>
        <Link
            :href="libraryURL(path, true, null)"
            :aria-current="filter.trash ? 'page' : undefined"
            class="text-mare-800 underline underline-offset-4"
        >
            {{ t('Cestino', 'Trash') }}
        </Link>
    </nav>

    <ul
        v-if="errorMessages.length"
        role="alert"
        class="grid gap-1 rounded-lg border border-red-300 bg-red-50 px-4 py-3 text-sm text-red-900"
    >
        <li v-for="(message, index) in errorMessages" :key="index">{{ message }}</li>
    </ul>

    <form method="get" :action="path" class="flex flex-wrap items-end gap-3">
        <input v-if="filter.trash" type="hidden" name="trash" value="true" />
        <input v-if="filter.format" type="hidden" name="format" :value="filter.format" />
        <input v-if="filter.usage" type="hidden" name="usage" :value="filter.usage" />
        <input v-if="filter.sort" type="hidden" name="sort" :value="filter.sort" />
        <FormInput
            id="media-search"
            name="q"
            type="search"
            :label="t('Cerca per nome', 'Search by name')"
            :value="filter.q"
            maxlength="180"
        />
        <div v-if="!filter.trash" class="grid min-w-0 gap-1 text-sm font-medium">
            <label for="media-folder">{{ t('Cartella', 'Folder') }}</label>
            <select id="media-folder" name="folder" class="form-field">
                <option value="0" :selected="!filter.folder">{{ t('Tutte le cartelle', 'All folders') }}</option>
                <option
                    v-for="folder in folders"
                    :key="folder.id"
                    :value="folder.id"
                    :selected="folder.id === filter.folder"
                >
                    {{ folderLabel(folder) }}
                </option>
            </select>
        </div>
        <Button type="submit" variant="secondary">{{ t('Cerca', 'Search') }}</Button>
    </form>

    <div v-if="canWrite && !filter.trash" class="grid gap-3 rounded-xl border border-sabbia-400/60 bg-white p-4">
        <MediaLibraryForm
            :action="libraryURL(`${path}/files`)"
            :csrf-token="csrfToken"
            enctype="multipart/form-data"
            class="flex flex-wrap items-end gap-3"
        >
            <input type="hidden" name="folder_id" :value="filter.folder ?? listing.root_id" />
            <FormInput
                id="media-upload"
                name="file"
                type="file"
                :label="t('File da caricare', 'File to upload')"
                required
            />
            <Button type="submit">{{ t('Carica file', 'Upload file') }}</Button>
        </MediaLibraryForm>
        <details>
            <summary class="cursor-pointer text-sm font-medium">{{ t('Nuova cartella', 'New folder') }}</summary>
            <MediaLibraryForm
                :action="libraryURL(`${path}/folders`)"
                :csrf-token="csrfToken"
                class="mt-3 flex flex-wrap items-end gap-3"
            >
                <input type="hidden" name="parent_id" :value="filter.folder ?? listing.root_id" />
                <FormInput
                    id="media-folder-new"
                    name="name"
                    :label="t('Nome della cartella', 'Folder name')"
                    maxlength="120"
                    required
                />
                <Button type="submit" variant="secondary">{{ t('Crea cartella', 'Create folder') }}</Button>
            </MediaLibraryForm>
        </details>
        <details v-if="current?.parent_id">
            <summary class="cursor-pointer text-sm font-medium">
                {{ t('Gestisci la cartella', 'Manage folder') }}
            </summary>
            <MediaLibraryForm
                :action="libraryURL(`${path}/folders/${current.id}`)"
                method-override="PUT"
                :csrf-token="csrfToken"
                class="mt-3 flex flex-wrap items-end gap-3"
            >
                <FormInput
                    id="media-folder-name"
                    name="name"
                    :value="current.name"
                    :label="t('Nome della cartella', 'Folder name')"
                    maxlength="120"
                    required
                />
                <div class="grid gap-1 text-sm font-medium">
                    <label for="media-folder-parent">{{ t('Cartella superiore', 'Parent folder') }}</label>
                    <select id="media-folder-parent" name="parent_id" class="form-field">
                        <option
                            v-for="folder in folders.filter(({ id }) => id !== current?.id)"
                            :key="folder.id"
                            :value="folder.id"
                            :selected="folder.id === current.parent_id"
                        >
                            {{ folderLabel(folder) }}
                        </option>
                    </select>
                </div>
                <Button type="submit" variant="secondary">{{ t('Salva cartella', 'Save folder') }}</Button>
            </MediaLibraryForm>
            <MediaLibraryForm
                :action="libraryURL(`${path}/folders/${current.id}`, false, current.parent_id)"
                method-override="DELETE"
                :csrf-token="csrfToken"
                class="mt-3 flex flex-wrap items-center gap-3"
            >
                <label class="flex items-center gap-2 text-sm"
                    ><input type="checkbox" required />{{
                        t('Confermo l’eliminazione della cartella vuota', 'I confirm deletion of the empty folder')
                    }}</label
                >
                <Button type="submit" variant="secondary" size="sm">{{
                    t('Elimina cartella', 'Delete folder')
                }}</Button>
            </MediaLibraryForm>
        </details>
    </div>

    <details
        v-if="canWrite && (filter.trash || !personal)"
        class="rounded-xl border border-sabbia-400/60 bg-white px-4 py-3"
    >
        <summary class="cursor-pointer text-sm font-medium">
            {{ filter.trash ? t('Svuota cestino', 'Empty trash') : t('Manutenzione immagini', 'Image maintenance') }}
        </summary>
        <p v-if="maintenance" role="status" class="mt-3 text-sm">
            {{
                operationPending
                    ? t('Operazione in attesa o in corso.', 'Operation queued or in progress.')
                    : t('Ultima operazione completata.', 'Last operation completed.')
            }}
            <span v-if="!operationPending">
                {{
                    t(
                        `${maintenance.changed} elaborati, ${maintenance.skipped} ignorati, ${maintenance.failed} errori.`,
                        `${maintenance.changed} processed, ${maintenance.skipped} skipped, ${maintenance.failed} errors.`,
                    )
                }}
            </span>
            <Link :href="libraryURL(path)" class="font-medium text-mare-800 underline underline-offset-4">{{
                t('Aggiorna stato', 'Refresh status')
            }}</Link>
        </p>
        <MediaLibraryForm
            :action="libraryURL(`${path}/maintenance`)"
            :csrf-token="csrfToken"
            class="mt-3 flex flex-wrap items-end gap-3"
        >
            <input v-if="filter.trash" type="hidden" name="kind" value="purge" />
            <div v-else class="grid gap-1 text-sm font-medium">
                <label for="media-operation">{{ t('Operazione', 'Operation') }}</label>
                <select id="media-operation" name="kind" class="form-field">
                    <option value="repair">
                        {{ t('Ripara copie mancanti o danneggiate', 'Repair missing or damaged copies') }}
                    </option>
                    <option value="rebuild">{{ t('Rigenera tutte le copie', 'Regenerate all copies') }}</option>
                    <option value="clear">{{ t('Svuota e ricrea la cache', 'Clear and rebuild the cache') }}</option>
                </select>
            </div>
            <label class="flex items-center gap-2 text-sm">
                <input type="checkbox" name="confirm" value="true" required />
                {{
                    filter.trash
                        ? t(
                              'Confermo di eliminare definitivamente tutti i file nel cestino',
                              'I confirm permanent deletion of all files in the trash',
                          )
                        : t('Confermo la manutenzione delle copie', 'I confirm maintenance of the image copies')
                }}
            </label>
            <Button type="submit" variant="secondary" :disabled="Boolean(operationPending)">{{
                t('Avvia', 'Start')
            }}</Button>
        </MediaLibraryForm>
    </details>

    <p v-if="!listing.files.data.length" class="rounded-xl border border-dashed border-sabbia-500 p-6 text-sm">
        {{ t('Nessun file in questa vista.', 'No files in this view.') }}
    </p>
    <ul v-else class="divide-y divide-sabbia-300 overflow-hidden rounded-xl border border-sabbia-400/60 bg-white">
        <li v-for="file in listing.files.data" :key="file.id" class="grid gap-3 p-4">
            <div class="flex min-w-0 items-center gap-3">
                <a
                    v-if="!file.purging && file.width > 0"
                    :href="`${path}/files/${file.id}/preview?original=1`"
                    class="shrink-0 rounded-lg text-mare-800"
                >
                    <img
                        :src="`${path}/files/${file.id}/preview`"
                        :alt="file.name"
                        loading="lazy"
                        class="size-12 rounded-lg border border-sabbia-300 object-contain"
                    />
                </a>
                <div class="min-w-0 flex-1">
                    <p class="break-all font-medium">{{ file.name }}</p>
                    <p class="text-sm text-sabbia-800">
                        {{ file.width ? `${file.width} × ${file.height} px` : file.content_type }}
                    </p>
                </div>
                <a
                    v-if="!file.purging"
                    :href="`${path}/files/${file.id}/download`"
                    class="text-sm font-medium text-mare-800 underline underline-offset-4"
                    >{{ t('Scarica', 'Download') }}</a
                >
            </div>
            <details v-if="canWrite">
                <summary class="cursor-pointer text-sm font-medium">{{ t('Azioni file', 'File actions') }}</summary>
                <template v-if="filter.trash">
                    <MediaLibraryForm
                        v-if="!file.purging"
                        :action="libraryURL(`${path}/files/${file.id}/restore`)"
                        :csrf-token="csrfToken"
                        class="mt-3"
                    >
                        <Button type="submit" size="sm">{{ t('Ripristina', 'Restore') }}</Button>
                    </MediaLibraryForm>
                    <MediaLibraryForm
                        :action="libraryURL(`${path}/files/${file.id}/purge`)"
                        :csrf-token="csrfToken"
                        class="mt-3 flex flex-wrap items-center gap-3"
                    >
                        <label class="flex items-center gap-2 text-sm"
                            ><input name="confirm" type="checkbox" value="true" required />{{
                                t(
                                    'Confermo l’eliminazione definitiva del file',
                                    'I confirm permanent deletion of this file',
                                )
                            }}</label
                        >
                        <Button type="submit" variant="secondary" size="sm">{{
                            t('Elimina definitivamente', 'Delete permanently')
                        }}</Button>
                    </MediaLibraryForm>
                </template>
                <template v-else>
                    <MediaLibraryForm
                        :action="libraryURL(`${path}/files/${file.id}`)"
                        :csrf-token="csrfToken"
                        class="mt-3 flex flex-wrap items-end gap-3"
                    >
                        <FormInput
                            :id="`media-name-${file.id}`"
                            name="name"
                            :value="file.name"
                            :label="t('Nome del file', 'File name')"
                            maxlength="180"
                            required
                        />
                        <div class="grid min-w-0 gap-1 text-sm font-medium">
                            <label :for="`media-destination-${file.id}`">{{
                                t('Cartella di destinazione', 'Destination folder')
                            }}</label>
                            <select :id="`media-destination-${file.id}`" name="folder_id" class="form-field">
                                <option
                                    v-for="folder in folders"
                                    :key="folder.id"
                                    :value="folder.id"
                                    :selected="folder.id === file.folder_id"
                                >
                                    {{ folderLabel(folder) }}
                                </option>
                            </select>
                        </div>
                        <Button type="submit" size="sm" name="_method" value="PUT">{{
                            t('Salva file', 'Save file')
                        }}</Button>
                        <Button
                            type="submit"
                            variant="secondary"
                            size="sm"
                            :formaction="libraryURL(`${path}/files/${file.id}/copies`)"
                            >{{ t('Crea copia', 'Create copy') }}</Button
                        >
                    </MediaLibraryForm>
                    <MediaLibraryForm
                        :action="libraryURL(`${path}/files/${file.id}`)"
                        method-override="DELETE"
                        :csrf-token="csrfToken"
                        class="mt-3"
                    >
                        <Button type="submit" variant="secondary" size="sm">{{
                            t('Sposta nel cestino', 'Move to trash')
                        }}</Button>
                    </MediaLibraryForm>
                </template>
            </details>
        </li>
    </ul>

    <nav
        v-if="listing.files.last_page > 1"
        class="flex flex-wrap items-center gap-4 text-sm"
        :aria-label="t('Pagine dei file', 'File pages')"
    >
        <Link v-if="listing.files.prev_page_url" :href="listing.files.prev_page_url" class="text-mare-800 underline">{{
            t('Precedente', 'Previous')
        }}</Link>
        <span>{{ listing.files.current_page }} / {{ listing.files.last_page }}</span>
        <Link v-if="listing.files.next_page_url" :href="listing.files.next_page_url" class="text-mare-800 underline">{{
            t('Successiva', 'Next')
        }}</Link>
    </nav>
</template>
