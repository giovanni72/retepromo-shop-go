<script setup lang="ts">
import { Head, Link } from '@inertiajs/vue3';
import { computed } from 'vue';

import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import FormInput from '../../../components/FormInput.vue';
import FormSelect from '../../../components/FormSelect.vue';
import { useAdminLanguage } from '../../../composables/adminLanguage';
import type { Page } from '../../../types/catalog';
import { mediaRef, previewUrl, type MediaFolder } from '../../../types/media';

type Image = { id: number; name: string };
const props = defineProps<{
    banner: { id: number; label: string };
    form: {
        label: string;
        alt: string;
        alt_en: string;
        href: string;
        href_en: string;
        active: boolean;
        promotion: boolean | null;
        sort_order: number;
        media_id: number;
        revision: number | null;
    };
    action: string;
    csrfToken: string;
    canWrite: boolean;
    canReadMedia: boolean;
    notice?: string | null;
    issues?: Record<string, string[]>;
    pickerOpen?: boolean;
    selectedImage?: Image & { width: number; height: number };
    imageCandidates?: Page<Image>;
    folders?: MediaFolder[];
    imageFolder?: number;
    imageSearch?: string;
}>();
defineOptions({
    layout: (props: { adminLocale?: string }) => ({
        title: props.adminLocale === 'en' ? 'Homepage banners' : 'Banner della home',
    }),
});

const { t } = useAdminLanguage();
const title = computed(() => props.banner.label || t('Nuovo banner', 'New banner'));
const error = (key: string) => props.issues?.[key]?.[0];
const stale = computed(() => error('revision'));
const folderOptions = computed(() => {
    const byID = new Map((props.folders ?? []).map((folder) => [folder.id, folder]));
    const paths = (props.folders ?? []).map((folder) => {
        const parts = [folder.name];
        const seen = new Set([folder.id]);
        let parent = folder.parent_id;
        while (parent !== null && !seen.has(parent)) {
            const ancestor = byID.get(parent);
            if (!ancestor) break;
            seen.add(parent);
            parts.unshift(ancestor.name);
            parent = ancestor.parent_id;
        }
        return { value: String(folder.id), label: parts.join(' / ') };
    });
    return [{ value: '0', label: t('Tutte le cartelle', 'All folders') }, ...paths];
});
</script>

<template>
    <Head :title="title" />
    <Link href="/admin/content/banners" class="w-fit text-sm font-semibold text-brand-800 hover:underline">
        {{ t('Torna ai banner', 'Back to banners') }}
    </Link>
    <p v-if="notice" role="status" class="rounded-lg border border-emerald-200 bg-emerald-50 p-3 text-emerald-900">
        {{ notice }}
    </p>
    <div
        v-if="stale"
        role="alert"
        class="grid gap-2 rounded-lg border border-red-200 bg-red-50 p-3 text-sm text-red-900"
    >
        <p>{{ stale }}</p>
        <a :href="action" class="w-fit font-semibold underline">{{ t('Riapri la scheda', 'Reopen the form') }}</a>
    </div>

    <Card :title="title" class="max-w-4xl">
        <template #actions>
            <Button v-if="canWrite && !pickerOpen" form="banner-editor" type="submit" :disabled="!!stale">
                {{ t('Salva banner', 'Save banner') }}
            </Button>
        </template>
        <form id="banner-editor" :action="action" method="post" class="grid gap-5">
            <input type="hidden" name="_token" :value="csrfToken" />
            <input v-if="banner.id" type="hidden" name="revision" :value="form.revision" />
            <input type="hidden" name="media_id" :value="form.media_id" />
            <fieldset :disabled="!canWrite || !!stale" class="grid gap-5">
                <div class="grid gap-3 sm:grid-cols-[minmax(0,1fr)_8rem]">
                    <FormInput
                        id="banner-label"
                        name="label"
                        :label="t('Nome interno', 'Internal name')"
                        maxlength="120"
                        :value="form.label"
                        :error="error('label')"
                        required
                    />
                    <FormInput
                        id="banner-position"
                        name="sort_order"
                        :label="t('Posizione', 'Position')"
                        type="number"
                        min="0"
                        max="9999"
                        :value="form.sort_order"
                        :error="error('sort_order')"
                        required
                    />
                </div>
                <div class="grid gap-4 sm:grid-cols-2">
                    <fieldset class="grid gap-3 rounded-lg border border-zinc-200 p-3">
                        <legend class="px-1 text-sm font-semibold">{{ t('Italiano', 'Italian') }}</legend>
                        <FormInput
                            id="banner-alt"
                            name="alt"
                            :label="t('Testo alternativo', 'Alternative text')"
                            maxlength="250"
                            :value="form.alt"
                            :error="error('alt')"
                            required
                        />
                        <FormInput
                            id="banner-href"
                            name="href"
                            :label="t('Collegamento', 'Destination')"
                            maxlength="2048"
                            placeholder="/products"
                            :value="form.href"
                            :error="error('href')"
                        />
                    </fieldset>
                    <fieldset class="grid gap-3 rounded-lg border border-zinc-200 p-3">
                        <legend class="px-1 text-sm font-semibold">{{ t('Inglese', 'English') }}</legend>
                        <FormInput
                            id="banner-alt-en"
                            name="alt_en"
                            :label="t('Testo alternativo in inglese', 'Alternative text in English')"
                            maxlength="250"
                            :value="form.alt_en"
                            :error="error('alt_en')"
                        />
                        <FormInput
                            id="banner-href-en"
                            name="href_en"
                            :label="t('Collegamento in inglese', 'Destination in English')"
                            :hint="
                                t(
                                    'Se vuoto, usa il collegamento italiano.',
                                    'If empty, the Italian destination is used.',
                                )
                            "
                            maxlength="2048"
                            :value="form.href_en"
                            :error="error('href_en')"
                        />
                    </fieldset>
                </div>
                <div class="flex flex-wrap gap-x-6 gap-y-3 text-sm">
                    <label class="flex items-center gap-2">
                        <input
                            type="checkbox"
                            name="active"
                            value="true"
                            :checked="form.active"
                            class="accent-brand-800"
                        />
                        {{ t('Banner attivo', 'Active banner') }}
                    </label>
                    <label class="flex items-center gap-2">
                        <input
                            type="checkbox"
                            name="promotion"
                            value="true"
                            :checked="!!form.promotion"
                            class="accent-brand-800"
                        />
                        {{ t('Mostra in Promozioni', 'Show in Promotions') }}
                    </label>
                </div>
                <p v-if="error('active')" role="alert" class="text-sm text-red-700">{{ error('active') }}</p>
                <section class="grid gap-3 border-t border-zinc-200 pt-4">
                    <h2 class="text-sm font-semibold">{{ t('Immagine del banner', 'Banner image') }}</h2>
                    <figure v-if="selectedImage" class="grid max-w-lg gap-1">
                        <img
                            :src="previewUrl(mediaRef(selectedImage.id))"
                            alt=""
                            class="aspect-[3/1] w-full rounded-md bg-sabbia-100 object-contain"
                        />
                        <figcaption class="text-sm break-words text-zinc-700">
                            {{ selectedImage.name }} · {{ selectedImage.width }} × {{ selectedImage.height }} px
                        </figcaption>
                    </figure>
                    <p v-else-if="form.media_id && !canReadMedia" class="text-sm text-zinc-700">
                        {{ t('Immagine assegnata.', 'Image assigned.') }}
                    </p>
                    <p v-if="error('media_id')" role="alert" class="text-sm text-red-700">{{ error('media_id') }}</p>
                    <Button
                        v-if="canWrite && canReadMedia && !pickerOpen"
                        type="submit"
                        name="editor_action"
                        value="image-search"
                        variant="sabbia"
                        class="w-fit"
                        formnovalidate
                    >
                        {{ t('Scegli dalla libreria', 'Choose from the library') }}
                    </Button>
                    <template v-if="pickerOpen">
                        <div class="grid gap-3 sm:grid-cols-2">
                            <FormInput
                                id="banner-image-search"
                                name="image_search"
                                type="search"
                                :label="t('Nome del file', 'Filename')"
                                maxlength="120"
                                :value="imageSearch"
                                :error="error('image_search')"
                            />
                            <FormSelect
                                id="banner-image-folder"
                                name="image_folder"
                                :label="t('Cartella', 'Folder')"
                                :options="folderOptions"
                                :model-value="String(imageFolder ?? 0)"
                                :error="error('image_folder')"
                            />
                        </div>
                        <div class="flex flex-wrap gap-3">
                            <Button
                                type="submit"
                                name="editor_action"
                                value="image-search"
                                variant="cielo"
                                formnovalidate
                                >{{ t('Cerca', 'Search') }}</Button
                            >
                            <Button
                                type="submit"
                                name="editor_action"
                                value="image-close"
                                variant="sabbia"
                                formnovalidate
                                >{{ t('Chiudi la libreria', 'Close the library') }}</Button
                            >
                        </div>
                        <ul v-if="imageCandidates?.data.length" class="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
                            <li
                                v-for="image in imageCandidates.data"
                                :key="image.id"
                                class="grid content-start gap-2 rounded-lg border border-zinc-200 p-2"
                            >
                                <img
                                    :src="previewUrl(mediaRef(image.id))"
                                    alt=""
                                    class="h-20 w-full rounded bg-sabbia-100 object-contain"
                                    loading="lazy"
                                />
                                <Button
                                    type="submit"
                                    name="editor_action"
                                    :value="'image-choose:' + image.id"
                                    :aria-label="t('Scegli', 'Choose') + ' ' + image.name"
                                    variant="sabbia"
                                    size="sm"
                                    formnovalidate
                                >
                                    <span class="break-all">{{ image.name }}</span>
                                </Button>
                            </li>
                        </ul>
                        <p v-else-if="imageCandidates" class="text-sm text-zinc-600">
                            {{ t('Nessuna immagine trovata.', 'No images found.') }}
                        </p>
                        <div
                            v-if="imageCandidates && imageCandidates.last_page > 1"
                            class="flex flex-wrap items-center gap-3 text-sm text-zinc-700"
                        >
                            <Button
                                v-if="imageCandidates.current_page > 1"
                                type="submit"
                                name="editor_action"
                                :value="'image-page:' + (imageCandidates.current_page - 1)"
                                variant="sabbia"
                                size="sm"
                                formnovalidate
                                >{{ t('Precedente', 'Previous') }}</Button
                            >
                            <span>{{ imageCandidates.current_page }} / {{ imageCandidates.last_page }}</span>
                            <Button
                                v-if="imageCandidates.current_page < imageCandidates.last_page"
                                type="submit"
                                name="editor_action"
                                :value="'image-page:' + (imageCandidates.current_page + 1)"
                                variant="sabbia"
                                size="sm"
                                formnovalidate
                                >{{ t('Successiva', 'Next') }}</Button
                            >
                        </div>
                    </template>
                </section>
            </fieldset>
        </form>
    </Card>
    <Card
        v-if="banner.id && canWrite && !pickerOpen && !stale"
        :title="t('Elimina banner', 'Delete banner')"
        class="max-w-4xl"
    >
        <p v-if="error('confirm')" role="alert" class="text-sm text-red-700">{{ error('confirm') }}</p>
        <form :action="action + '/delete'" method="post" class="grid gap-3">
            <input type="hidden" name="_token" :value="csrfToken" />
            <input type="hidden" name="revision" :value="form.revision" />
            <label class="flex items-center gap-2 text-sm">
                <input type="checkbox" name="confirm" value="true" class="accent-brand-800" required />
                {{ t('Confermo l’eliminazione del banner', 'I confirm removal of this banner') }}
            </label>
            <Button type="submit" variant="sabbia" class="w-fit">{{ t('Elimina banner', 'Delete banner') }}</Button>
        </form>
    </Card>
</template>
