<script setup lang="ts">
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import messagesIT from '../../../../translations/ui/adminContent.json';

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

const tr = useInterfaceLanguage(messagesIT);
type Image = { id: number; name: string };
const props = defineProps<{
    entry: PageBody;
    form: PageBody;
    action: string;
    publicPath?: string;
    activeLanguage: 'it' | 'en';
    csrfToken: string;
    linked?: boolean;
    termsPage?: boolean;
    changes?: string[];
    reviewToken?: string;
    canWrite: boolean;
    canReadMedia: boolean;
    notice?: string | null;
    issues?: Record<string, string[]>;
    picker?: {
        locale: 'it' | 'en';
        search: string;
        alt: string;
        images?: Page<Image>;
        selected?: Image;
    } | null;
}>();

const { t } = useAdminLanguage();
const path = '/admin/content/pages';
const form = reactive({ ...props.form });
const active = ref<string>(props.activeLanguage);
const enhanced = ref(false);
onMounted(() => (enhanced.value = true));
const title = computed(() => (props.entry.id ? tr('Edit page') : tr('New page')));
const error = (key: string) => props.issues?.[key]?.[0];
const stale = computed(() => error('revision'));
const tabs = computed(() =>
    [
        { id: 'it', label: t('Italiano', 'Italian') },
        { id: 'en', label: tr('English') },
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
const dataLabels = computed<Record<string, string>>(() => ({
    nome_negozio: tr('Store name'),
    ragione_sociale: tr('Social reasons'),
    partita_iva: tr('VAT registration number'),
    indirizzo: tr('Address'),
    email: tr('Contact Email'),
    telefono: tr('Phone'),
    dominio: tr('Store domain'),
    metodi_pagamento: tr('Payment methods'),
}));
const publicationError = computed(() => error('published') || error('header_menu') || error('footer_menu'));
</script>

<template>
    <Head :title="title" />
    <PageHeader :title="title" :back-href="path" :back-label="tr('Store pages')">
        <template v-if="publicPath" #actions>
            <ButtonLink :href="publicPath" variant="secondary" icon="external">{{ tr('Open in store') }}</ButtonLink>
        </template>
    </PageHeader>
    <PageNotices :notice="notice" :stale="stale" :reload-href="action" :reload-label="tr('Reopen the form')" />

    <Alert v-if="linked">{{
        tr(
            'Linked pages appear automatically in the footer. Replace all placeholders and review the text before publication.',
        )
    }}</Alert>
    <Alert v-if="termsPage">{{ tr('Use text only for the terms of sale. Formatting and tables are allowed.') }}</Alert>
    <Card :title="title" icon="document">
        <form id="page-editor" :action="action" method="post" class="grid gap-5">
            <input type="hidden" name="_token" :value="csrfToken" />
            <input v-if="entry.id" type="hidden" name="revision" :value="form.revision" />
            <input type="hidden" name="active_language" :value="active" />
            <fieldset :disabled="!canWrite || !!stale" class="grid gap-5">
                <Alert v-if="changes?.length" tone="warning">
                    <div class="grid gap-2">
                        <strong>{{ tr('Store data changed. Review the affected pages.') }}</strong>
                        <ul class="ms-5 list-disc">
                            <li v-for="key in changes" :key="key">{{ dataLabels[key] ?? key }}</li>
                        </ul>
                        <label class="flex items-center gap-2">
                            <FormCheckbox name="review_token" :value="reviewToken" />
                            {{ tr('I have checked the updated data in all languages.') }}
                        </label>
                    </div>
                </Alert>
                <fieldset class="grid gap-3 rounded-lg border border-zinc-200 p-4">
                    <legend class="px-1 text-sm font-semibold">{{ tr('Publication') }}</legend>
                    <div class="grid gap-3 sm:grid-cols-[minmax(0,1fr)_12rem]">
                        <FormInput
                            id="page-slug"
                            name="slug"
                            :label="tr('Page address')"
                            maxlength="160"
                            :value="form.slug"
                            :hint="tr('If empty, it is generated from the Italian title.')"
                            :error="error('slug')"
                        />
                        <FormInput
                            id="page-order"
                            name="sort_order"
                            :label="tr('Menu position')"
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
                            {{ tr('Published') }}
                        </label>
                        <label class="flex items-center gap-2">
                            <FormCheckbox name="header_menu" value="true" :checked="form.header_menu" />
                            {{ tr('Main menu') }}
                        </label>
                        <label v-if="!linked" class="flex items-center gap-2">
                            <FormCheckbox name="footer_menu" value="true" :checked="form.footer_menu" />
                            {{ tr('Footer menu') }}
                        </label>
                        <input v-else-if="form.footer_menu" type="hidden" name="footer_menu" value="true" />
                    </div>
                    <Alert v-if="publicationError" tone="error">{{ publicationError }}</Alert>
                </fieldset>

                <Tabs v-model="active" :items="tabs" :label="tr('Content language')" :expanded="!enhanced">
                    <template v-for="language in ['it', 'en'] as const" :key="language" #[`panel-${language}`]>
                        <fieldset class="grid gap-3 rounded-lg border border-zinc-200 p-4">
                            <legend v-if="!enhanced" class="px-1 text-sm font-semibold">
                                {{ language === 'it' ? t('Italiano', 'Italian') : tr('English') }}
                            </legend>
                            <FormInput
                                :id="fields[language].name"
                                :name="fields[language].name"
                                :value="form[fields[language].name]"
                                :label="tr('Title')"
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
                                {{ tr('HTML content') }}
                            </label>
                            <PageBodyEditor
                                :id="fields[language].body"
                                :name="fields[language].body"
                                v-model="form[fields[language].body]"
                                :rich="form[fields[language].rich]"
                                :allow-images="!termsPage"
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
                                {{ tr('Choose an image from the library') }}
                            </Button>
                            <div class="grid gap-3 sm:grid-cols-2">
                                <FormInput
                                    :id="fields[language].title"
                                    :name="fields[language].title"
                                    :value="form[fields[language].title]"
                                    :label="tr('SEO title')"
                                    maxlength="120"
                                    :error="error(fields[language].title)"
                                />
                                <FormInput
                                    :id="fields[language].description"
                                    :name="fields[language].description"
                                    :value="form[fields[language].description]"
                                    :label="tr('SEO description')"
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
                        {{ picker.locale === 'it' ? tr('Image for Italian content') : tr('Image for English content') }}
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
                            :label="tr('Alternative text')"
                            :hint="tr('Leave empty for a decorative image.')"
                            maxlength="300"
                            :value="picker.alt"
                            :error="error('image_alt')"
                            autofocus
                        />
                        <Button type="submit" name="picker_action" value="insert" class="w-fit" formnovalidate>
                            {{ tr('Add to the end of the content') }}
                        </Button>
                    </template>
                    <template v-else>
                        <FormInput
                            id="page-media-search"
                            name="image_search"
                            :value="picker.search"
                            :label="tr('Filename')"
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
                            >{{ tr('Search') }}</Button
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
                                    :aria-label="tr('Choose') + ' ' + image.name"
                                    variant="secondary"
                                    size="sm"
                                    formnovalidate
                                >
                                    <span class="break-all">{{ image.name }}</span>
                                </Button>
                            </li>
                        </ul>
                        <p v-else-if="picker.images" class="text-sm text-zinc-600">
                            {{ tr('No images found.') }}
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
                                >{{ tr('Previous') }}</Button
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
                                >{{ tr('Next') }}</Button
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
                        >{{ tr('Close the library') }}</Button
                    >
                </fieldset>
            </fieldset>
        </form>
    </Card>
    <FormActionBar
        v-if="canWrite && !picker"
        :message="stale ? tr('Reopen the form to save.') : tr('Save to publish your changes.')"
        :cancel-href="path"
    >
        <Button form="page-editor" type="submit" icon="check" :disabled="!!stale">{{ tr('Save page') }}</Button>
    </FormActionBar>

    <Card v-if="canWrite && entry.id && !linked && !picker && !stale" :title="tr('Removal')" icon="trash" tone="danger">
        <Alert v-if="error('confirm')" tone="error">{{ error('confirm') }}</Alert>
        <details :open="!!error('confirm')" class="text-sm text-zinc-700">
            <summary class="w-fit cursor-pointer font-semibold text-mare-800">
                {{ tr('Delete page') }}
            </summary>
            <form :action="action + '/delete'" method="post" class="grid gap-3 pt-3">
                <input type="hidden" name="_token" :value="csrfToken" />
                <input type="hidden" name="revision" :value="entry.revision" />
                <label class="flex items-center gap-2">
                    <FormCheckbox name="confirm" value="true" required />
                    {{ tr('I confirm removal of this page and its previous addresses.') }}
                </label>
                <Button type="submit" variant="danger" class="w-fit">{{ tr('Delete page') }}</Button>
            </form>
        </details>
    </Card>
</template>
