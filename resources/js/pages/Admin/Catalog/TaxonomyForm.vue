<script setup lang="ts">
import { Head, Link, setLayoutProps } from '@inertiajs/vue3';
import { computed, ref } from 'vue';

import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import FormField from '../../../components/FormField.vue';
import FormInput from '../../../components/FormInput.vue';
import FormSelect from '../../../components/FormSelect.vue';
import NativeImagePicker from '../../../components/media/NativeImagePicker.vue';
import { useAdminPermissions } from '../../../composables/adminPermissions';
import { previewUrl } from '../../../types/media';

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
setLayoutProps({ title: title.value });
const can = useAdminPermissions();
const parent = ref(props.entry.parent_id ? String(props.entry.parent_id) : '');
const active = ref(String(props.entry.active));
const parentChoices = computed(() => [
    { value: '', label: 'Nessuna' },
    ...(props.parents ?? []).map(({ id, name }) => ({ value: String(id), label: name })),
]);
const fromLibrary = computed(() => props.entry.logo_key?.startsWith('media:') ?? false);
const error = (name: string) => props.issues?.[name]?.[0];
</script>

<template>
    <Head :title="title" />
    <Link :href="directoryPath + querySuffix" class="self-start text-sm font-semibold text-brand-800 hover:underline">
        {{ category ? 'Torna alle categorie' : 'Torna ai marchi' }}
    </Link>
    <p
        v-if="notice"
        role="status"
        class="rounded-lg border border-emerald-200 bg-emerald-50 px-4 py-3 text-emerald-900"
    >
        {{ notice }}
    </p>
    <p
        v-if="issues && Object.keys(issues).some((field) => field !== 'confirm')"
        role="alert"
        class="rounded-lg border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-900"
    >
        Controlla i campi evidenziati e riprova.
    </p>
    <form :action="editorPath" method="post" class="grid max-w-4xl gap-4">
        <input type="hidden" name="_token" :value="csrfToken" />
        <Card :title="entry.id ? (category ? 'Dati della categoria' : 'Dati del marchio') : title">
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
                <FormField
                    id="description"
                    label="Descrizione"
                    :error="error('description')"
                    class="sm:col-span-2"
                    v-slot="{ describedBy }"
                >
                    <textarea
                        id="description"
                        name="description"
                        rows="3"
                        maxlength="4000"
                        :value="entry.description"
                        :aria-describedby="describedBy"
                        :aria-invalid="error('description') ? true : undefined"
                        class="form-field"
                    />
                </FormField>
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
        <Card title="Versione inglese">
            <fieldset :disabled="!canWrite" class="grid gap-3">
                <FormInput
                    id="name_en"
                    name="name_en"
                    label="Nome inglese"
                    :value="entry.english?.name"
                    maxlength="120"
                    :error="error('english.name')"
                />
                <FormField
                    id="description_en"
                    label="Descrizione inglese"
                    :error="error('english.description')"
                    v-slot="{ describedBy }"
                >
                    <textarea
                        id="description_en"
                        name="description_en"
                        rows="3"
                        maxlength="4000"
                        :value="entry.english?.description"
                        :aria-describedby="describedBy"
                        :aria-invalid="error('english.description') ? true : undefined"
                        class="form-field"
                    />
                </FormField>
            </fieldset>
        </Card>
        <Card v-if="!category" title="Logo">
            <fieldset :disabled="!canWrite" class="grid gap-3">
                <div v-if="fromLibrary" class="flex flex-wrap items-center gap-3">
                    <input type="hidden" name="logo_key" :value="entry.logo_key" />
                    <img
                        v-if="entry.logo_key && can('media.read')"
                        :src="previewUrl(entry.logo_key)"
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
                    :value="entry.logo_key ?? ''"
                    maxlength="2048"
                    :error="error('logo_key')"
                />
                <Button
                    v-if="canWrite && entry.logo_key"
                    class="justify-self-start"
                    type="submit"
                    variant="sabbia"
                    name="editor_action"
                    value="image-clear"
                    formnovalidate
                    >Rimuovi logo</Button
                >
                <NativeImagePicker
                    v-if="canBrowse"
                    :search="imageSearch"
                    :candidates="imageCandidates"
                    :primary="entry.logo_key ?? ''"
                    choose-label="Usa come logo"
                />
            </fieldset>
        </Card>
        <Button v-if="canWrite" class="justify-self-start" type="submit">
            {{ entry.id ? 'Salva modifiche' : category ? 'Crea categoria' : 'Crea marchio' }}
        </Button>
    </form>
    <div v-if="entry.id && canWrite" class="mt-2 max-w-4xl">
        <Card title="Eliminazione">
            <form method="post" :action="editorPath" class="grid gap-3">
                <input type="hidden" name="_method" value="DELETE" />
                <input type="hidden" name="_token" :value="csrfToken" />
                <label class="flex items-center gap-2 text-sm">
                    <input type="checkbox" name="confirm" value="true" required />
                    Confermo l’eliminazione di {{ savedName }}
                </label>
                <p v-if="error('confirm')" role="alert" class="text-sm text-red-700">{{ error('confirm') }}</p>
                <Button class="justify-self-start" variant="sabbia" type="submit">
                    {{ category ? 'Elimina categoria' : 'Elimina marchio' }}
                </Button>
            </form>
        </Card>
    </div>
</template>
