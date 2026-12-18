<script setup lang="ts">
import FormCheckbox from '../../../components/FormCheckbox.vue';
import { Head } from '@inertiajs/vue3';
import ButtonLink from '../../../components/ButtonLink.vue';
import FormActionBar from '../../../components/FormActionBar.vue';
import PageNotices from '../../../components/PageNotices.vue';
import PageHeader from '../../../components/PageHeader.vue';

import Alert from '../../../components/Alert.vue';
import { computed, onMounted, reactive, ref } from 'vue';

import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import FormInput from '../../../components/FormInput.vue';
import Tabs from '../../../components/Tabs.vue';
import PageBodyEditor from '../../../components/admin/PageBodyEditor.vue';
import { useAdminLanguage } from '../../../composables/adminLanguage';
import type { Page } from '../../../types/catalog';
import type { PageBody } from '../../../types/content';
import { mediaRef, previewUrl } from '../../../types/media';

type Image = { id: number; name: string };
const props = defineProps<{
    entry: PageBody;
    form: PageBody;
    action: string;
    publicPath?: string;
    activeLanguage: 'it' | 'en';
    csrfToken: string;
    canWrite: boolean;
    canReadMedia: boolean;
    notice?: string | null;
    issues?: Record<string, string[]>;
    picker?: { locale: 'it' | 'en'; search: string; alt: string; images?: Page<Image>; selected?: Image } | null;
}>();

const { t } = useAdminLanguage();
const path = '/admin/content/pages';
const form = reactive({ ...props.form });
const active = ref<string>(props.activeLanguage);
const enhanced = ref(false);
onMounted(() => (enhanced.value = true));
const title = computed(() => (props.entry.id ? t('Modifica pagina', 'Edit page') : t('Nuova pagina', 'New page')));
const error = (key: string) => props.issues?.[key]?.[0];
const stale = computed(() => error('revision'));
const tabs = computed(() =>
    [
        { id: 'it', label: t('Italiano', 'Italian') },
        { id: 'en', label: t('Inglese', 'English') },
    ].map((tab) => ({
        ...tab,
        indicator: Object.keys(props.issues ?? {}).some((key) => key.endsWith('_en') === (tab.id === 'en'))
            ? ('error' as const)
            : undefined,
    })),
);
const fields = {
    it: { name: 'name', body: 'body', rich: 'rich', title: 'seo_title', description: 'seo_description' },
    en: { name: 'name_en', body: 'body_en', rich: 'rich_en', title: 'seo_title_en', description: 'seo_description_en' },
} as const;
const publicationError = computed(() => error('header_menu') || error('footer_menu'));
</script>

<template>
    <Head :title="title" />
    <PageHeader :title="title" :back-href="path" :back-label="t('Pagine del negozio', 'Store pages')">
        <template v-if="publicPath" #actions>
            <ButtonLink :href="publicPath" variant="secondary" icon="external">{{
                t('Apri nello shop', 'Open in store')
            }}</ButtonLink>
        </template>
    </PageHeader>
    <PageNotices
        :notice="notice"
        :stale="stale"
        :reload-href="action"
        :reload-label="t('Riapri la scheda', 'Reopen the form')"
    />

    <Card :title="title" icon="document">
        <form id="page-editor" :action="action" method="post" class="grid gap-5">
            <input type="hidden" name="_token" :value="csrfToken" />
            <input v-if="entry.id" type="hidden" name="revision" :value="form.revision" />
            <input type="hidden" name="active_language" :value="active" />
            <fieldset :disabled="!canWrite || !!stale" class="grid gap-5">
                <fieldset class="grid gap-3 rounded-lg border border-zinc-200 p-4">
                    <legend class="px-1 text-sm font-semibold">{{ t('Pubblicazione', 'Publication') }}</legend>
                    <div class="grid gap-3 sm:grid-cols-[minmax(0,1fr)_12rem]">
                        <FormInput
                            id="page-slug"
                            name="slug"
                            :label="t('Indirizzo pagina', 'Page address')"
                            maxlength="160"
                            :value="form.slug"
                            :hint="
                                t(
                                    'Se vuoto viene generato dal titolo italiano.',
                                    'If empty, it is generated from the Italian title.',
                                )
                            "
                            :error="error('slug')"
                        />
                        <FormInput
                            id="page-order"
                            name="sort_order"
                            :label="t('Ordine nei menu', 'Menu position')"
                            type="number"
                            min="-999999"
                            max="999999"
                            :value="form.sort_order"
                            :error="error('sort_order')"
                            required
                        />
                    </div>
                    <div class="flex flex-wrap gap-4 text-sm">
                        <label class="flex items-center gap-2">
                            <FormCheckbox name="published" value="true" :checked="form.published" />
                            {{ t('Pubblicata', 'Published') }}
                        </label>
                        <label class="flex items-center gap-2">
                            <FormCheckbox name="header_menu" value="true" :checked="form.header_menu" />
                            {{ t('Menu principale', 'Main menu') }}
                        </label>
                        <label class="flex items-center gap-2">
                            <FormCheckbox name="footer_menu" value="true" :checked="form.footer_menu" />
                            {{ t('Menu a piè di pagina', 'Footer menu') }}
                        </label>
                    </div>
                    <Alert v-if="publicationError" tone="error">{{ publicationError }}</Alert>
                </fieldset>

                <Tabs
                    v-model="active"
                    :items="tabs"
                    :label="t('Lingua dei contenuti', 'Content language')"
                    :expanded="!enhanced"
                >
                    <template v-for="language in ['it', 'en'] as const" :key="language" #[`panel-${language}`]>
                        <fieldset class="grid gap-3 rounded-lg border border-zinc-200 p-4">
                            <legend v-if="!enhanced" class="px-1 text-sm font-semibold">
                                {{ language === 'it' ? t('Italiano', 'Italian') : t('Inglese', 'English') }}
                            </legend>
                            <FormInput
                                :id="fields[language].name"
                                :name="fields[language].name"
                                :value="form[fields[language].name]"
                                :label="t('Titolo', 'Title')"
                                maxlength="120"
                                :error="error(fields[language].name)"
                                :required="language === 'it'"
                            />
                            <label class="flex items-center gap-2 text-sm">
                                <FormCheckbox
                                    v-model="form[fields[language].rich]"
                                    :name="fields[language].rich"
                                    value="true"
                                />
                                {{ t('Contenuto HTML', 'HTML content') }}
                            </label>
                            <PageBodyEditor
                                :id="fields[language].body"
                                :name="fields[language].body"
                                v-model="form[fields[language].body]"
                                :rich="form[fields[language].rich]"
                                :can-pick="enhanced && !picker && canWrite && canReadMedia && !stale"
                                :readonly="!canWrite || !!stale"
                                :error="error(fields[language].body)"
                            />
                            <Button
                                v-if="!enhanced && !picker && canWrite && canReadMedia && !stale"
                                type="submit"
                                name="picker_action"
                                :value="'open:' + language"
                                variant="secondary"
                                class="w-fit"
                                formnovalidate
                            >
                                {{ t('Scegli un’immagine dalla libreria', 'Choose an image from the library') }}
                            </Button>
                            <div class="grid gap-3 sm:grid-cols-2">
                                <FormInput
                                    :id="fields[language].title"
                                    :name="fields[language].title"
                                    :value="form[fields[language].title]"
                                    :label="t('Titolo SEO', 'SEO title')"
                                    maxlength="120"
                                    :error="error(fields[language].title)"
                                />
                                <FormInput
                                    :id="fields[language].description"
                                    :name="fields[language].description"
                                    :value="form[fields[language].description]"
                                    :label="t('Descrizione SEO', 'SEO description')"
                                    maxlength="320"
                                    :error="error(fields[language].description)"
                                />
                            </div>
                        </fieldset>
                    </template>
                </Tabs>
                <Alert v-if="!picker && error('image_search')" tone="error">
                    {{ error('image_search') }}
                </Alert>

                <fieldset v-if="picker" class="grid gap-3 rounded-lg border border-zinc-200 p-4">
                    <legend class="px-1 text-sm font-semibold">
                        {{
                            picker.locale === 'it'
                                ? t('Immagine per il testo italiano', 'Image for Italian content')
                                : t('Immagine per il testo inglese', 'Image for English content')
                        }}
                    </legend>
                    <input type="hidden" name="picker_locale" :value="picker.locale" />
                    <template v-if="picker.selected">
                        <input type="hidden" name="image_id" :value="picker.selected.id" />
                        <input type="hidden" name="image_search" :value="picker.search" />
                        <figure class="grid w-fit gap-2">
                            <img
                                :src="previewUrl(mediaRef(picker.selected.id))"
                                alt=""
                                class="h-20 rounded bg-sabbia-100 object-contain"
                            />
                            <figcaption class="text-sm text-zinc-700">{{ picker.selected.name }}</figcaption>
                        </figure>
                        <FormInput
                            id="page-image-alt"
                            name="image_alt"
                            :label="t('Testo alternativo', 'Alternative text')"
                            :hint="t('Lascia vuoto per un’immagine decorativa.', 'Leave empty for a decorative image.')"
                            maxlength="300"
                            :value="picker.alt"
                            :error="error('image_alt')"
                            autofocus
                        />
                        <Button type="submit" name="picker_action" value="insert" class="w-fit" formnovalidate>
                            {{ t('Aggiungi in fondo al testo', 'Add to the end of the content') }}
                        </Button>
                    </template>
                    <template v-else>
                        <FormInput
                            id="page-media-search"
                            name="image_search"
                            :value="picker.search"
                            :label="t('Nome del file', 'Filename')"
                            maxlength="120"
                            type="search"
                            :error="error('image_search')"
                            autofocus
                        />
                        <Button
                            type="submit"
                            name="picker_action"
                            value="search"
                            variant="secondary"
                            class="w-fit"
                            formnovalidate
                            >{{ t('Cerca', 'Search') }}</Button
                        >
                        <ul v-if="picker.images?.data.length" class="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
                            <li
                                v-for="image in picker.images.data"
                                :key="image.id"
                                class="grid gap-2 rounded-lg border border-zinc-200 p-2"
                            >
                                <img
                                    :src="previewUrl(mediaRef(image.id))"
                                    alt=""
                                    class="h-20 w-full rounded bg-sabbia-100 object-contain"
                                    loading="lazy"
                                />
                                <Button
                                    type="submit"
                                    name="picker_action"
                                    :value="'choose:' + image.id"
                                    :aria-label="t('Scegli', 'Choose') + ' ' + image.name"
                                    variant="secondary"
                                    size="sm"
                                    formnovalidate
                                >
                                    <span class="break-all">{{ image.name }}</span>
                                </Button>
                            </li>
                        </ul>
                        <p v-else-if="picker.images" class="text-sm text-zinc-600">
                            {{ t('Nessuna immagine trovata.', 'No images found.') }}
                        </p>
                        <div
                            v-if="picker.images && picker.images.last_page > 1"
                            class="flex flex-wrap items-center gap-3 text-sm text-zinc-700"
                        >
                            <Button
                                v-if="picker.images.current_page > 1"
                                type="submit"
                                name="picker_action"
                                :value="'page:' + (picker.images.current_page - 1)"
                                variant="secondary"
                                size="sm"
                                formnovalidate
                                >{{ t('Precedente', 'Previous') }}</Button
                            >
                            <span>{{ picker.images.current_page }} / {{ picker.images.last_page }}</span>
                            <Button
                                v-if="picker.images.current_page < picker.images.last_page"
                                type="submit"
                                name="picker_action"
                                :value="'page:' + (picker.images.current_page + 1)"
                                variant="secondary"
                                size="sm"
                                formnovalidate
                                >{{ t('Successiva', 'Next') }}</Button
                            >
                        </div>
                    </template>
                    <Button
                        type="submit"
                        name="picker_action"
                        value="close"
                        variant="secondary"
                        class="w-fit"
                        formnovalidate
                        >{{ t('Chiudi la libreria', 'Close the library') }}</Button
                    >
                </fieldset>
            </fieldset>
        </form>
    </Card>
    <FormActionBar
        v-if="canWrite && !picker"
        :message="
            stale
                ? t('Riapri la scheda per salvare.', 'Reopen the form to save.')
                : t('Salva per pubblicare le modifiche.', 'Save to publish your changes.')
        "
        :cancel-href="path"
    >
        <Button form="page-editor" type="submit" icon="check" :disabled="!!stale">{{
            t('Salva pagina', 'Save page')
        }}</Button>
    </FormActionBar>

    <Card
        v-if="canWrite && entry.id && !picker && !stale"
        :title="t('Eliminazione', 'Removal')"
        icon="trash"
        tone="danger"
    >
        <Alert v-if="error('confirm')" tone="error">{{ error('confirm') }}</Alert>
        <details :open="!!error('confirm')" class="text-sm text-zinc-700">
            <summary class="w-fit cursor-pointer font-semibold text-mare-800">
                {{ t('Elimina pagina', 'Delete page') }}
            </summary>
            <form :action="action + '/delete'" method="post" class="grid gap-3 pt-3">
                <input type="hidden" name="_token" :value="csrfToken" />
                <input type="hidden" name="revision" :value="entry.revision" />
                <label class="flex items-center gap-2">
                    <FormCheckbox name="confirm" value="true" required />
                    {{
                        t(
                            'Confermo l’eliminazione della pagina e dei suoi indirizzi precedenti.',
                            'I confirm removal of this page and its previous addresses.',
                        )
                    }}
                </label>
                <Button type="submit" variant="danger" class="w-fit">{{ t('Elimina pagina', 'Delete page') }}</Button>
            </form>
        </details>
    </Card>
</template>
