<script setup lang="ts">
import { Head, Link, setLayoutProps, useForm } from '@inertiajs/vue3';

import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import FormSelect from '../../../components/FormSelect.vue';
import ModelInput from '../../../components/catalog/ModelInput.vue';
import { useAdminPermissions } from '../../../composables/adminPermissions';
import type { StoreLanguages } from '../../../composables/storeLanguage';
import { computed } from 'vue';

type Presentation = {
    theme_id: string;
    palette: string;
    typography: string;
    density: string;
    show_hero: boolean;
    show_featured: boolean;
    heading: string;
    introduction: string;
    seo_title: string;
    seo_description: string;
    heading_en: string;
    introduction_en: string;
    seo_title_en: string;
    seo_description_en: string;
    presentation_revision: number;
};

const props = defineProps<{ settings: Presentation; languages: StoreLanguages }>();
setLayoutProps({ title: 'Vetrina' });
const can = useAdminPermissions();
const form = useForm({ ...props.settings });
const locales = useForm({ ...props.languages });
const localeOptions = computed(() => [
    ...(locales.italian ? [{ value: 'it', label: 'Italiano' }] : []),
    ...(locales.english ? [{ value: 'en', label: 'Inglese' }] : []),
]);
const themes = [
    { value: 'default', label: 'Standard' },
    { value: 'essential', label: 'Essenziale' },
];
const palettes = [
    { value: 'retepromo', label: 'RetePromo' },
    { value: 'forest', label: 'Foresta' },
    { value: 'ocean', label: 'Oceano' },
    { value: 'clay', label: 'Terracotta' },
];
const fonts = [
    { value: 'modern', label: 'Moderno' },
    { value: 'editorial', label: 'Editoriale' },
];
const densities = [
    { value: 'comfortable', label: 'Comoda' },
    { value: 'compact', label: 'Compatta' },
];
const languages = [
    { value: '', label: 'Italiano' },
    { value: '_en', label: 'English' },
] as const;
const inputs = [
    { name: 'heading', label: 'Titolo della home', max: 120 },
    { name: 'introduction', label: 'Introduzione', max: 500 },
    { name: 'seo_title', label: 'Titolo SEO', max: 120 },
    { name: 'seo_description', label: 'Descrizione SEO', max: 320 },
] as const;

function save() {
    form.put('/admin/settings/storefront', {
        preserveScroll: true,
        onSuccess: (page) => {
            form.defaults(page.props.settings as Presentation);
            form.reset();
        },
    });
}
function saveLanguages() {
    locales.put('/admin/settings/storefront/languages', {
        preserveScroll: true,
        onSuccess: (page) => {
            locales.defaults(page.props.languages as StoreLanguages);
            locales.reset();
        },
    });
}
</script>

<template>
    <Head title="Vetrina" />
    <div class="flex flex-wrap gap-4 text-sm font-medium text-brand-800">
        <Link href="/" class="hover:underline">Apri la vetrina</Link>
        <Link v-if="can('pages.read')" href="/admin/content/banners" class="hover:underline">Gestisci i banner</Link>
    </div>
    <form class="grid max-w-5xl gap-5" @submit.prevent="saveLanguages">
        <Card title="Lingue della vetrina">
            <fieldset :disabled="!can('settings.write') || locales.processing" class="grid gap-3">
                <div class="flex flex-wrap gap-5 text-sm font-medium">
                    <label class="flex items-center gap-2">
                        <input v-model="locales.italian" type="checkbox" class="size-4 accent-brand-800" /> Italiano
                    </label>
                    <label class="flex items-center gap-2">
                        <input v-model="locales.english" type="checkbox" class="size-4 accent-brand-800" /> Inglese
                    </label>
                </div>
                <FormSelect
                    id="store-primary-locale"
                    label="Lingua principale"
                    :model-value="locales.primary"
                    :options="localeOptions"
                    :error="locales.errors.primary"
                    @update:model-value="locales.primary = $event === 'en' ? 'en' : 'it'"
                />
                <p v-if="locales.errors.revision" role="alert" class="text-sm text-red-700">
                    {{ locales.errors.revision }}
                </p>
                <Button
                    v-if="can('settings.write')"
                    type="submit"
                    class="justify-self-start"
                    :disabled="locales.processing"
                    >Salva lingue</Button
                >
            </fieldset>
        </Card>
    </form>
    <form class="grid max-w-5xl gap-5" @submit.prevent="save">
        <Card title="Aspetto della vetrina">
            <fieldset :disabled="!can('settings.write') || form.processing" class="grid gap-4 md:grid-cols-2">
                <FormSelect
                    id="store-theme"
                    v-model="form.theme_id"
                    label="Tema"
                    :options="themes"
                    :error="form.errors.theme_id"
                />
                <FormSelect
                    id="store-palette"
                    v-model="form.palette"
                    label="Tavolozza"
                    :options="palettes"
                    :error="form.errors.palette"
                />
                <FormSelect
                    id="store-typography"
                    v-model="form.typography"
                    label="Tipografia dei titoli"
                    :options="fonts"
                    :error="form.errors.typography"
                />
                <FormSelect
                    id="store-density"
                    v-model="form.density"
                    label="Spaziatura"
                    :options="densities"
                    :error="form.errors.density"
                />
            </fieldset>
        </Card>
        <Card title="Contenuti della home">
            <fieldset :disabled="!can('settings.write') || form.processing" class="grid gap-3">
                <label class="flex items-center gap-2 text-sm font-medium">
                    <input v-model="form.show_hero" type="checkbox" class="size-4 accent-brand-800" /> Mostra i banner
                    in home
                </label>
                <label class="flex items-center gap-2 text-sm font-medium">
                    <input v-model="form.show_featured" type="checkbox" class="size-4 accent-brand-800" /> Mostra i
                    primi otto prodotti del catalogo
                </label>
            </fieldset>
            <div class="grid gap-5 md:grid-cols-2">
                <fieldset
                    v-for="language in languages"
                    :key="language.value"
                    :disabled="!can('settings.write') || form.processing"
                    class="grid gap-3 border-t border-zinc-200 pt-2"
                >
                    <legend class="pr-2 text-sm font-semibold">{{ language.label }}</legend>
                    <ModelInput
                        v-for="input in inputs"
                        :id="'store-' + input.name + language.value"
                        :key="input.name"
                        v-model="form[`${input.name}${language.value}`]"
                        :label="input.label"
                        :maxlength="input.max"
                        :error="form.errors[`${input.name}${language.value}`]"
                    />
                </fieldset>
            </div>
        </Card>
        <p v-if="form.errors.presentation_revision" role="alert" class="text-sm text-red-700">
            {{ form.errors.presentation_revision }}
        </p>
        <Button v-if="can('settings.write')" type="submit" class="justify-self-start" :disabled="form.processing"
            >Salva vetrina</Button
        >
    </form>
</template>
