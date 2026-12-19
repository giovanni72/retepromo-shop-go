<script setup lang="ts">
import Alert from '../Alert.vue';
import FormSelect from '../FormSelect.vue';
import FormCheckbox from '../FormCheckbox.vue';
import CatalogPager from '../catalog/CatalogPager.vue';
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
const { t, locale } = useAdminLanguage();
const allowed = useAdminPermissions();
const path = props.personal ? personalMediaPath : mediaPath;
const canPurge = computed(() => props.personal || allowed('media.purge'));
const canWrite = computed(() => props.personal || allowed('media.write'));
const folders = computed(() => props.listing.folders ?? []);
const folderOptions = computed(() =>
    folders.value.map((folder) => ({ value: String(folder.id), label: folderLabel(folder) })),
);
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

    <Alert v-if="errorMessages.length" tone="error">
        <p v-for="(message, index) in errorMessages" :key="index">{{ message }}</p>
    </Alert>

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
        <FormSelect
            v-if="!filter.trash"
            id="media-folder"
            name="folder"
            :label="t('Cartella', 'Folder')"
            :model-value="String(filter.folder ?? 0)"
            :options="[{ value: '0', label: t('Tutte le cartelle', 'All folders') }, ...folderOptions]"
        />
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
                <FormSelect
                    id="media-folder-parent"
                    name="parent_id"
                    :label="t('Cartella superiore', 'Parent folder')"
                    :model-value="String(current.parent_id)"
                    :options="folderOptions.filter((f) => f.value !== String(current?.id))"
                />
                <Button type="submit" variant="secondary">{{ t('Salva cartella', 'Save folder') }}</Button>
            </MediaLibraryForm>
            <MediaLibraryForm
                :action="libraryURL(`${path}/folders/${current.id}`, false, current.parent_id)"
                method-override="DELETE"
                :csrf-token="csrfToken"
                class="mt-3 flex flex-wrap items-center gap-3"
            >
                <label class="flex items-center gap-2 text-sm"
                    ><FormCheckbox required />{{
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
        v-if="canPurge && (filter.trash || !personal)"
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
            <FormSelect
                v-else
                id="media-operation"
                name="kind"
                :label="t('Operazione', 'Operation')"
                model-value="repair"
                :options="[
                    {
                        value: 'repair',
                        label: t('Ripara copie mancanti o danneggiate', 'Repair missing or damaged copies'),
                    },
                    { value: 'rebuild', label: t('Rigenera tutte le copie', 'Regenerate all copies') },
                    { value: 'clear', label: t('Svuota e ricrea la cache', 'Clear and rebuild the cache') },
                ]"
            />
            <label class="flex items-center gap-2 text-sm">
                <FormCheckbox name="confirm" value="true" required />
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
                        v-if="canPurge"
                        :action="libraryURL(`${path}/files/${file.id}/purge`)"
                        :csrf-token="csrfToken"
                        class="mt-3 flex flex-wrap items-center gap-3"
                    >
                        <label class="flex items-center gap-2 text-sm"
                            ><FormCheckbox name="confirm" value="true" required />{{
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
                        <FormSelect
                            :id="`media-destination-${file.id}`"
                            name="folder_id"
                            :label="t('Cartella di destinazione', 'Destination folder')"
                            :model-value="String(file.folder_id)"
                            :options="folderOptions"
                        />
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

    <CatalogPager
        v-if="listing.files.last_page > 1"
        :page="listing.files"
        :label="t('Pagine dei file', 'File pages')"
        :locale="locale"
        :preserve-scroll="false"
    />
</template>
