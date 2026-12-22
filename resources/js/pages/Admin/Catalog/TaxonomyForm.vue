<script setup lang="ts">
import Alert from '../../../components/Alert.vue';
import FormCheckbox from '../../../components/FormCheckbox.vue';
import { Head } from '@inertiajs/vue3';
import PageNotices from '../../../components/PageNotices.vue';
import PageHeader from '../../../components/PageHeader.vue';
import { computed, ref } from 'vue';

import ImagePickerButton from '../../../components/media/ImagePickerButton.vue';
import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import FormTextarea from '../../../components/FormTextarea.vue';
import FormInput from '../../../components/FormInput.vue';
import FormSelect from '../../../components/FormSelect.vue';
import NativeImagePicker from '../../../components/media/NativeImagePicker.vue';
import { useAdminPermissions } from '../../../composables/adminPermissions';
import { mediaRef, previewUrl } from '../../../types/media';

const props = defineProps<{
    kind: 'categories' | 'brands';
    directoryPath: string;
    querySuffix: string;
    editorPath: string;
    entry: {
        id: number;
        name: string;
        slug: string;
        parent_id: number | null;
        sort_order: number;
        active: boolean;
        description: string;
        english: { name: string; description: string } | null;
        logo_key: string | null;
    };
    parents?: { id: number; name: string }[];
    savedName: string;
    csrfToken: string;
    canWrite: boolean;
    canBrowse: boolean;
    issues?: Record<string, string[]>;
    notice: string | null;
    imageSearch?: string;
    imageCandidates?: { id: number; name: string }[];
}>();
const category = computed(() => props.kind === 'categories');
const title = computed(() => props.savedName || (category.value ? 'Nuova categoria' : 'Nuovo marchio'));
const can = useAdminPermissions();
const parent = ref(props.entry.parent_id ? String(props.entry.parent_id) : '');
const active = ref(String(props.entry.active));
const parentChoices = computed(() => [
    { value: '', label: 'Nessuna' },
    ...(props.parents ?? []).map(({ id, name }) => ({ value: String(id), label: name })),
]);
const logo = ref(props.entry.logo_key ?? '');
const fromLibrary = computed(() => logo.value.startsWith('media:'));
const error = (name: string) => props.issues?.[name]?.[0];
</script>

<template>
    <Head :title="title" />
    <PageHeader
        :title="title"
        :back-href="directoryPath + querySuffix"
        :back-label="category ? 'Categorie' : 'Marchi'"
    />
    <PageNotices
        :notice="notice"
        :error="
            issues && Object.keys(issues).some((field) => field !== 'confirm')
                ? 'Controlla i campi evidenziati e riprova.'
                : null
        "
    />
    <form :action="editorPath" method="post" class="grid grid-cols-1 gap-6">
        <input type="hidden" name="_token" :value="csrfToken" />
        <Card :title="entry.id ? (category ? 'Dati della categoria' : 'Dati del marchio') : title" icon="box">
            <fieldset :disabled="!canWrite" class="grid gap-4 sm:grid-cols-2">
                <FormInput
                    id="name"
                    name="name"
                    label="Nome"
                    :value="entry.name"
                    maxlength="120"
                    :error="error('name')"
                    required
                />
                <FormInput
                    id="slug"
                    name="slug"
                    label="Slug"
                    :value="entry.slug"
                    hint="Se vuoto viene generato dal nome."
                    maxlength="160"
                    :error="error('slug')"
                />
                <FormTextarea
                    id="description"
                    label="Descrizione"
                    :error="error('description')"
                    class="sm:col-span-2"
                    name="description"
                    rows="3"
                    maxlength="4000"
                    :value="entry.description"
                />
                <FormSelect
                    v-if="category"
                    id="parent_id"
                    v-model="parent"
                    name="parent_id"
                    label="Categoria superiore"
                    :options="parentChoices"
                    :error="error('parent_id')"
                    class="sm:col-span-2"
                />
                <FormInput
                    id="sort_order"
                    name="sort_order"
                    label="Posizione"
                    type="number"
                    min="0"
                    max="999999"
                    :value="entry.sort_order"
                    :error="error('sort_order')"
                    required
                />
                <FormSelect
                    id="active"
                    v-model="active"
                    name="active"
                    label="Stato"
                    :options="[
                        { value: 'true', label: 'Attivo' },
                        { value: 'false', label: 'Disattivato' },
                    ]"
                />
            </fieldset>
        </Card>
        <Card title="Versione inglese" icon="box">
            <fieldset :disabled="!canWrite" class="grid gap-3">
                <FormInput
                    id="name_en"
                    name="name_en"
                    label="Nome inglese"
                    :value="entry.english?.name"
                    maxlength="120"
                    :error="error('english.name')"
                />
                <FormTextarea
                    id="description_en"
                    label="Descrizione inglese"
                    :error="error('english.description')"
                    name="description_en"
                    rows="3"
                    maxlength="4000"
                    :value="entry.english?.description"
                />
            </fieldset>
        </Card>
        <Card v-if="!category" title="Logo" icon="image">
            <fieldset :disabled="!canWrite" class="grid gap-3">
                <div v-if="fromLibrary" class="flex flex-wrap items-center gap-3">
                    <input type="hidden" name="logo_key" :value="logo" />
                    <img
                        v-if="logo && can('media.read')"
                        :src="previewUrl(logo)"
                        alt=""
                        class="size-14 rounded-md border border-zinc-200 object-contain p-1"
                    />
                    <p class="text-sm font-semibold text-zinc-800">Logo dalla libreria</p>
                    <p v-if="error('logo_key')" class="text-sm text-red-700">{{ error('logo_key') }}</p>
                </div>
                <FormInput
                    v-else
                    id="logo_key"
                    name="logo_key"
                    label="Indirizzo del logo"
                    :value="logo"
                    maxlength="2048"
                    :error="error('logo_key')"
                />
                <Button
                    v-if="canWrite && logo"
                    class="justify-self-start"
                    type="submit"
                    variant="secondary"
                    name="editor_action"
                    value="image-clear"
                    formnovalidate
                    >Rimuovi logo</Button
                >
                <ImagePickerButton v-if="canBrowse" :replace="!!logo" @select="logo = mediaRef($event.id)">
                    <template #native>
                        <NativeImagePicker
                            :search="imageSearch"
                            :candidates="imageCandidates"
                            :primary="logo"
                            choose-label="Usa come logo"
                        />
                    </template>
                </ImagePickerButton>
            </fieldset>
        </Card>
        <Button v-if="canWrite" class="justify-self-start" type="submit">
            {{ entry.id ? 'Salva modifiche' : category ? 'Crea categoria' : 'Crea marchio' }}
        </Button>
    </form>
    <Card v-if="entry.id && canWrite" title="Eliminazione" icon="trash" tone="danger">
        <form method="post" :action="editorPath" class="grid gap-3">
            <input type="hidden" name="_method" value="DELETE" />
            <input type="hidden" name="_token" :value="csrfToken" />
            <label class="flex items-center gap-2 text-sm">
                <FormCheckbox name="confirm" value="true" required />
                Confermo l’eliminazione di {{ savedName }}
            </label>
            <Alert v-if="error('confirm')" tone="error">{{ error('confirm') }}</Alert>
            <Button class="justify-self-start" variant="danger" type="submit">
                {{ category ? 'Elimina categoria' : 'Elimina marchio' }}
            </Button>
        </form>
    </Card>
</template>
