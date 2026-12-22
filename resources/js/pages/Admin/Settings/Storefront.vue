<script setup lang="ts">
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import messagesIT from '../../../../translations/ui/adminSettings.json';

import Alert from '../../../components/Alert.vue';
import FormCheckbox from '../../../components/FormCheckbox.vue';
import { Head, useForm } from '@inertiajs/vue3';
import ButtonLink from '../../../components/ButtonLink.vue';
import PageHeader from '../../../components/PageHeader.vue';

import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import FormSelect from '../../../components/FormSelect.vue';
import ModelInput from '../../../components/catalog/ModelInput.vue';
import { useAdminPermissions } from '../../../composables/adminPermissions';
import type { StoreLanguages } from '../../../composables/storeLanguage';
import { computed } from 'vue';

const tr = useInterfaceLanguage(messagesIT);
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
const can = useAdminPermissions();
const form = useForm({ ...props.settings });
const locales = useForm({ ...props.languages });
const localeOptions = computed(() => [
    ...(locales.italian ? [{ value: 'it', label: 'Italiano' }] : []),
    ...(locales.english ? [{ value: 'en', label: 'Inglese' }] : []),
]);
const themes = [
    { value: 'default', label: 'Standard' },
    { value: 'essential', label: tr('Essential') },
];
const palettes = [
    { value: 'retepromo', label: 'RetePromo' },
    { value: 'forest', label: tr('Forest') },
    { value: 'ocean', label: tr('Ocean') },
    { value: 'clay', label: 'Terracotta' },
];
const fonts = [
    { value: 'modern', label: tr('Modern') },
    { value: 'editorial', label: tr('Editorial') },
];
const densities = [
    { value: 'comfortable', label: tr('Comfortable') },
    { value: 'compact', label: tr('Compact') },
];
const languages = [
    { value: '', label: 'Italiano' },
    { value: '_en', label: 'English' },
] as const;
const inputs = [
    { name: 'heading', label: tr('Title of the home'), max: 120 },
    { name: 'introduction', label: tr('Introduction'), max: 500 },
    { name: 'seo_title', label: tr('SEO title'), max: 120 },
    { name: 'seo_description', label: tr('SEO description'), max: 320 },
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
    <Head :title="tr('Storefront')" />
    <PageHeader :title="tr('Storefront')" :description="tr('Languages and presentation of the public showcase.')">
        <template #actions>
            <ButtonLink v-if="can('pages.read')" href="/admin/content/banners" variant="secondary">{{
                tr('Banners')
            }}</ButtonLink>
            <ButtonLink href="/" variant="secondary" icon="external">{{ tr('Open the window') }}</ButtonLink>
        </template>
    </PageHeader>
    <form class="grid grid-cols-1 gap-6" @submit.prevent="saveLanguages">
        <Card :title="tr('Showcase Languages')" icon="home">
            <fieldset :disabled="!can('settings.write') || locales.processing" class="grid max-w-xl gap-3">
                <div class="flex flex-wrap gap-5 text-sm font-medium">
                    <label class="flex items-center gap-2"> <FormCheckbox v-model="locales.italian" /> Italiano </label>
                    <label class="flex items-center gap-2">
                        <FormCheckbox v-model="locales.english" /> {{ tr('English') }}
                    </label>
                </div>
                <FormSelect
                    id="store-primary-locale"
                    :label="tr('Primary language')"
                    :model-value="locales.primary"
                    :options="localeOptions"
                    :error="locales.errors.primary"
                    @update:model-value="locales.primary = $event === 'en' ? 'en' : 'it'"
                />
                <Alert v-if="locales.errors.revision" tone="error">
                    {{ locales.errors.revision }}
                </Alert>
                <Button
                    v-if="can('settings.write')"
                    type="submit"
                    class="justify-self-start"
                    :disabled="locales.processing"
                    >{{ tr('Save Languages') }}</Button
                >
            </fieldset>
        </Card>
    </form>
    <form class="grid grid-cols-1 gap-6" @submit.prevent="save">
        <Card :title="tr('Appearance of the window')" icon="home">
            <fieldset :disabled="!can('settings.write') || form.processing" class="grid gap-4 md:grid-cols-2">
                <FormSelect
                    id="store-theme"
                    v-model="form.theme_id"
                    :label="tr('Theme')"
                    :options="themes"
                    :error="form.errors.theme_id"
                />
                <FormSelect
                    id="store-palette"
                    v-model="form.palette"
                    :label="tr('Palette')"
                    :options="palettes"
                    :error="form.errors.palette"
                />
                <FormSelect
                    id="store-typography"
                    v-model="form.typography"
                    :label="tr('Type of titles')"
                    :options="fonts"
                    :error="form.errors.typography"
                />
                <FormSelect
                    id="store-density"
                    v-model="form.density"
                    :label="tr('Spacing')"
                    :options="densities"
                    :error="form.errors.density"
                />
            </fieldset>
        </Card>
        <Card :title="tr('Content of the home')" icon="home">
            <fieldset :disabled="!can('settings.write') || form.processing" class="grid gap-3">
                <label class="flex items-center gap-2 text-sm font-medium">
                    <FormCheckbox v-model="form.show_hero" /> {{ tr('Show banners in home') }}
                </label>
                <label class="flex items-center gap-2 text-sm font-medium">
                    <FormCheckbox v-model="form.show_featured" />
                    {{ tr('Show the first eight products of the catalogue') }}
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
        <Alert v-if="form.errors.presentation_revision" tone="error">
            {{ form.errors.presentation_revision }}
        </Alert>
        <Button v-if="can('settings.write')" type="submit" class="justify-self-start" :disabled="form.processing">{{
            tr('Save the window')
        }}</Button>
    </form>
</template>
