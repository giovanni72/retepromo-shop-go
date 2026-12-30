<script setup lang="ts">
import returnTexts from '../../../../translations/ui/returns.json';

import { useRegistry } from '../../../composables/storeLanguage';
const { languageNames, codes } = useRegistry();
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import messagesIT from '../../../../translations/ui/adminSettings.json';

import { priceDisplayOptions } from '../../../types/priceDisplay';
import FormSwitch from '../../../components/FormSwitch.vue';
import FormCheckbox from '../../../components/FormCheckbox.vue';
import ModuleView from '../../../components/ModuleView.vue';
import { usePage } from '@inertiajs/vue3';
import PageNotices from '../../../components/PageNotices.vue';
import PageHeader from '../../../components/PageHeader.vue';

const modulePage = usePage();
import { Head, Link } from '@inertiajs/vue3';
import { computed, nextTick, onMounted, reactive, ref, useTemplateRef } from 'vue';

import ButtonLink from '../../../components/ButtonLink.vue';
import Button from '../../../components/Button.vue';
import AssistantPicker from '../../../components/admin/AssistantPicker.vue';
import Card from '../../../components/Card.vue';
import FormInput from '../../../components/FormInput.vue';
import FormSelect from '../../../components/FormSelect.vue';
import Tabs from '../../../components/Tabs.vue';
import ImageField from '../../../components/media/ImageField.vue';
import { countryOptions } from '../../../types/checkout-methods';
import { storeLogoLabel } from '../../../components/catalog/photos';
import { mediaRef } from '../../../types/media';
const rt = useInterfaceLanguage(returnTexts);

const tr = useInterfaceLanguage(messagesIT);
type Identity = {
    name: string;
    legal_name: string;
    vat_number: string;
    contact_email: string;
    phone: string;
    address: string;
    postal_code: string;
    city: string;
    region: string;
    country: string;
    revision: number;
    logo_media_id: number | null;
    favicon_media_id: number | null;
    indexing_enabled: boolean;
    maintenance_enabled: boolean;
};
type Presentation = {
    assistant_avatar: string;
    assistant_name: string;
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
type Settings = {
    returns?: import('@/types/returns').ReturnPolicy;
    artwork_required?: boolean;
    mockup_enabled?: boolean;
    quantity_layout?: 'swatches' | 'table';
    identity?: Identity;
    presentation?: Presentation;
    languages?: { order?: string; primary: string; italian: boolean; english: boolean; revision: number };
    regional?: { time_zone: string; date_format: string; revision: number };
    taxes?: {
        country: string;
        currency: string;
        price_mode: string;
        price_display: string;
        default_class_id: number | null;
        fiscal_revision: number;
        expected_currency: string;
    };
    order_rules?: {
        revision: number;
        mockup_production: boolean;
        mockup_shipping: boolean;
        manual_approval: boolean;
        bank_production: boolean;
        online_production: boolean;
        cod_production: boolean;
        bank_shipping: boolean;
        cod_shipping: boolean;
        tracking_required: boolean;
        allow_override: boolean;
    };
    checkout?: { revision: number; guest_enabled: boolean };
    destinations?: { fiscal_revision: number; countries: string[] | null };
    module_install?: { mode: string; revision: number };
    section?: string;
    image_query?: string;
};
const props = defineProps<{
    canChooseAssistant: boolean;
    current: Settings;
    pending: Settings;
    issues?: Record<string, string[]>;
    notice?: string | null;
    countries: string[];
    images?: { id: number; name: string }[];
    timeZones?: string[];
    currencies?: string[];
    taxClasses?: { id: number; name: string }[];
    currencyLocked?: boolean;
    priceModeLocked?: boolean;
    allowGeneral: boolean;
    allowTaxes: boolean;
    canUseMedia: boolean;
    publicOrigin: string;
    csrfToken: string;
}>();
const base = '/admin/settings';
const draft = { ...props.current, ...props.pending };
const assistantAvatar = ref(
    draft.presentation?.assistant_avatar || props.current.presentation?.assistant_avatar || 'remo',
);
const assistantName = ref(draft.presentation?.assistant_name ?? props.current.presentation?.assistant_name ?? '');
const sectors = [
    { id: 'general', label: tr('General'), visible: !!props.current.identity, fields: ['identity', 'regional'] },
    { id: 'appearance', label: tr('Appearance'), visible: !!props.current.presentation, fields: [] },
    {
        id: 'storefront',
        label: tr('Storefront'),
        visible: !!props.current.presentation,
        fields: ['presentation', 'languages', 'configurator', 'artwork_required', 'mockup_enabled', 'quantity_layout'],
    },
    { id: 'taxes', label: tr('Taxes'), visible: !!props.current.taxes, fields: ['taxes'] },
    {
        id: 'checkout',
        label: 'Checkout',
        visible: !!props.current.destinations,
        fields: ['order_rules', 'checkout', 'destinations'],
    },
    { id: 'returns', label: rt('After-sales'), visible: !!props.current.returns, fields: ['returns'] },
    { id: 'modules', label: tr('Modules'), visible: !!props.current.module_install, fields: ['module_install'] },
];
const fieldErrors = Object.keys(props.issues ?? {});
const appearanceErrors = new Set(['theme_id', 'palette', 'typography', 'density']);
const invalidTab = sectors.find(({ fields, id }) =>
    fieldErrors.some((field) => {
        const [scope, name] = field.split('.', 2);
        if (scope === 'presentation' && name && appearanceErrors.has(name)) return id === 'appearance';
        if (field === 'identity.indexing_enabled') return id === 'storefront';
        return scope && fields.includes(scope);
    }),
);
const tabs = sectors
    .filter(({ visible }) => visible)
    .map(({ id, label }) => ({ id, label, indicator: invalidTab?.id === id ? ('error' as const) : undefined }));
const selectedTab = ref(invalidTab?.id ?? props.pending.section ?? tabs[0]?.id ?? 'general');
if (selectedTab.value === 'destinations') selectedTab.value = 'checkout';
if (!tabs.some(({ id }) => id === selectedTab.value)) selectedTab.value = tabs[0]?.id ?? 'general';
const stale = fieldErrors.some((field) => /(?:^|\.)(?:revision|fiscal_revision|presentation_revision)$/.test(field));
const enhanced = ref(false);
onMounted(() => (enhanced.value = true));
const error = (key: string) => props.issues?.[key]?.[0];
const configurator = useTemplateRef('configurator');
const mockupEnabled = ref(draft.mockup_enabled);
const mockupChanged = computed(() => mockupEnabled.value !== props.current.mockup_enabled);
const artworkRequired = ref(draft.artwork_required);
const quantityLayout = ref(draft.quantity_layout);
const artworkChanged = computed(() => artworkRequired.value !== props.current.artwork_required);
const layoutChanged = computed(() => quantityLayout.value !== props.current.quantity_layout);
const saveConfigurator = computed(
    () => props.allowGeneral && !stale && (artworkChanged.value || layoutChanged.value || mockupChanged.value),
);
const checkingConfigurator = ref(false);

async function submitSettings(event: SubmitEvent) {
    if (!saveConfigurator.value || event.submitter?.getAttribute('name') === 'search_image') return;
    event.preventDefault();
    if (checkingConfigurator.value) return;
    const form = event.currentTarget as HTMLFormElement;
    checkingConfigurator.value = true;
    const ready = await configurator.value?.check();
    checkingConfigurator.value = false;
    if (!form.isConnected) return;
    if (!ready) {
        selectedTab.value = 'storefront';
        await nextTick();
        form.querySelector('#configurator-settings [role="alert"]')?.scrollIntoView({ block: 'center' });
        return;
    }
    if (form.reportValidity()) form.submit();
}

const orderRules = ref(draft.order_rules ? { ...draft.order_rules } : undefined);
const returnPolicy = ref(draft.returns ? { ...draft.returns } : null);
const guestEnabled = ref(draft.checkout?.guest_enabled ?? false);
const destinations = ref([...(draft.destinations?.countries ?? [])]);
const countries = countryOptions(props.countries);
const noCountry = [{ value: '', label: tr('No country') }, ...countries];
const yesNo = [
    { value: 'true', label: tr('Yes') },
    { value: 'false', label: 'No' },
];
const locales = computed(() =>
    codes
        .filter((code) => code === 'it' || code === 'en' || draft.languages?.order?.split(',').includes(code))
        .map((code) => ({ value: code, label: languageNames[code] })),
);
const dateFormats = [
    { value: 'dmy', label: tr('Day/month/year') },
    { value: 'ymd', label: tr('Year-month-day') },
    { value: 'mdy', label: tr('Month/day/year') },
];
const moduleModes = [
    { value: 'panel', label: tr('From the panel') },
    { value: 'cli', label: tr('Only from terminal') },
];
const moduleMode = ref(draft.module_install?.mode ?? '');
const priceModes = [
    { value: 'inclusive', label: tr('VAT rates included') },
    { value: 'exclusive', label: tr('Price (excluding VAT)') },
];
const identityFields = [
    { key: 'name', label: tr('Store name'), max: 80, type: 'text' },
    { key: 'legal_name', label: tr('Social reasons'), max: 160, type: 'text' },
    { key: 'vat_number', label: tr('VAT registration number'), max: 32, type: 'text' },
    { key: 'contact_email', label: tr('Contact Email'), max: 254, type: 'email' },
    { key: 'phone', label: tr('Phone'), max: 40, type: 'tel' },
    { key: 'address', label: tr('Address'), max: 160, type: 'text' },
    { key: 'postal_code', label: 'CAP', max: 20, type: 'text' },
    { key: 'city', label: tr('City'), max: 80, type: 'text' },
    { key: 'region', label: tr('Province or region'), max: 80, type: 'text' },
] as const;
const appearance = [
    {
        key: 'theme_id',
        label: tr('Theme'),
        options: [
            { value: 'default', label: 'Standard' },
            { value: 'essential', label: tr('Essential') },
        ],
    },
    {
        key: 'palette',
        label: tr('Palette'),
        options: [
            { value: 'retepromo', label: 'RetePromo' },
            { value: 'forest', label: tr('Forest') },
            { value: 'ocean', label: tr('Ocean') },
            { value: 'clay', label: 'Terracotta' },
        ],
    },
    {
        key: 'typography',
        label: tr('Type of titles'),
        options: [
            { value: 'modern', label: tr('Modern') },
            { value: 'editorial', label: tr('Editorial') },
        ],
    },
    {
        key: 'density',
        label: tr('Spacing'),
        options: [
            { value: 'comfortable', label: tr('Comfortable') },
            { value: 'compact', label: tr('Compact') },
        ],
    },
] as const;
const textFields = [
    { key: 'heading', label: tr('Title of the home'), max: 120 },
    { key: 'introduction', label: tr('Introduction'), max: 500 },
    { key: 'seo_title', label: tr('SEO title'), max: 120 },
    { key: 'seo_description', label: tr('SEO description'), max: 320 },
] as const;
const textLanguages = [
    { label: tr('Italiano', 'Italian'), suffix: '' },
    { label: tr('English'), suffix: '_en' },
] as const;
const style = reactive({
    theme_id: draft.presentation?.theme_id ?? '',
    palette: draft.presentation?.palette ?? '',
    typography: draft.presentation?.typography ?? '',
    density: draft.presentation?.density ?? '',
});
const selections = reactive({
    identityCountry: draft.identity?.country ?? '',

    indexing: String(draft.identity?.indexing_enabled ?? false),
    maintenance: String(draft.identity?.maintenance_enabled ?? false),
    zone: draft.regional?.time_zone ?? '',
    dateFormat: draft.regional?.date_format ?? '',
    hero: String(draft.presentation?.show_hero ?? false),
    featured: String(draft.presentation?.show_featured ?? false),
    italian: String(draft.languages?.italian ?? false),
    english: String(draft.languages?.english ?? false),
    locale: draft.languages?.primary ?? '',
    taxCountry: draft.taxes?.country ?? '',
    currency: (props.currencyLocked ? props.current.taxes?.currency : draft.taxes?.currency) ?? '',
    priceDisplay: draft.taxes?.price_display || props.current.taxes?.price_display || 'inclusive',
    priceMode: (props.priceModeLocked ? props.current.taxes?.price_mode : draft.taxes?.price_mode) ?? '',
    taxClass: String(draft.taxes?.default_class_id ?? ''),
});
const selectedImages = reactive({
    logo_media_id: String(draft.identity?.logo_media_id ?? ''),
    favicon_media_id: String(draft.identity?.favicon_media_id ?? ''),
});
const imageOpts = computed(() => {
    const choices = new Map(
        (props.images ?? []).map(({ id, name }) => [String(id), { value: String(id), label: name }]),
    );
    for (const id of Object.values(selectedImages)) {
        if (id && !choices.has(id)) choices.set(id, { value: id, label: tr('Immagine', 'Image') + ' #' + id });
    }
    return [{ value: '', label: tr('No images') }, ...choices.values()];
});
const imageFields = [
    { key: 'logo_media_id', label: storeLogoLabel() },
    { key: 'favicon_media_id', label: tr('Icon of the card') },
] as const;
const imageRef = (id: string) => (id ? mediaRef(Number(id)) : '');
function selectImage(key: keyof typeof selectedImages, value: string) {
    selectedImages[key] = value.startsWith('media:') ? value.slice(6) : '';
}
const currencyNames = new Intl.DisplayNames('it', { type: 'currency' });
const currencies = (props.currencies ?? []).map((value) => ({
    value,
    label: value + ' · ' + (currencyNames.of(value) ?? value),
}));
const taxClasses = [
    { value: '', label: tr('No default class') },
    ...(props.taxClasses ?? []).map(({ id, name }) => ({ value: String(id), label: name })),
];
const timeZones = (props.timeZones ?? []).map((value) => ({ value, label: value.replaceAll('_', ' ') }));
</script>

<template>
    <Head :title="tr('Store settings')" />
    <PageHeader
        :title="tr('Store settings')"
        :description="tr('Identity, appearance, catalog, orders and communication of the store, divided by section.')"
    >
        <template v-if="modulePage.props.firstSteps" #actions
            ><ButtonLink href="/admin?first_steps=1" icon="checklist" variant="secondary">{{
                tr('First steps')
            }}</ButtonLink></template
        ></PageHeader
    >
    <PageNotices
        :notice="notice"
        :stale="stale ? Object.values(issues ?? {})[0]?.[0] : null"
        :reload-href="base + '?section=' + selectedTab"
        :reload-label="tr('Riapri le impostazioni', 'Reopen the settings')"
        :error="stale ? null : Object.values(issues ?? {}).map((messages) => messages[0])"
    />

    <form method="post" :action="base" @submit="submitSettings" class="grid grid-cols-1 gap-6">
        <input type="hidden" name="_method" value="PUT" />
        <input type="hidden" name="_token" :value="csrfToken" />
        <input type="hidden" name="section" :value="selectedTab" />
        <template v-if="saveConfigurator">
            <input type="hidden" name="configurator_version" :value="modulePage.props.configuratorViews?.digest" />
            <input v-if="mockupChanged" type="hidden" name="mockup_enabled" :value="String(mockupEnabled)" />
            <input v-if="artworkChanged" type="hidden" name="artwork_required" :value="String(artworkRequired)" />
            <input v-if="layoutChanged" type="hidden" name="quantity_layout" :value="quantityLayout" />
        </template>
        <Tabs v-model="selectedTab" :label="tr('Store settings')" :items="tabs" :expanded="!enhanced">
            <template #panel-general>
                <div v-if="draft.identity && draft.regional" class="grid grid-cols-1 gap-6 2xl:grid-cols-2">
                    <Card :title="tr('Identity and contacts')" class="2xl:row-span-2" icon="settings">
                        <fieldset :disabled="!allowGeneral || stale" class="grid gap-4 sm:grid-cols-2">
                            <input type="hidden" name="identity[revision]" :value="draft.identity.revision" />
                            <FormInput
                                v-for="field in identityFields"
                                :key="field.key"
                                :id="'settings-' + field.key"
                                :name="'identity[' + field.key + ']'"
                                :label="field.label"
                                :maxlength="field.max"
                                :type="field.type"
                                :value="draft.identity[field.key]"
                                :error="error('identity.' + field.key)"
                            />
                            <FormSelect
                                id="settings-country"
                                v-model="selections.identityCountry"
                                name="identity[country]"
                                :label="tr('Country in contact details')"
                                :options="noCountry"
                                :error="error('identity.country')"
                            />
                        </fieldset>
                    </Card>
                    <Card id="marchio" class="scroll-mt-24" :title="tr('Brand')" icon="box">
                        <fieldset :disabled="!allowGeneral || stale" class="grid gap-4 sm:grid-cols-2">
                            <div
                                v-if="!enhanced && canUseMedia && allowGeneral"
                                class="flex flex-wrap items-end gap-3 sm:col-span-2"
                            >
                                <FormInput
                                    id="settings-image-query"
                                    name="image_query"
                                    :label="tr('Search images by name')"
                                    :value="draft.image_query"
                                    :error="error('identity.image_query')"
                                    maxlength="180"
                                />
                                <Button
                                    type="submit"
                                    name="search_image"
                                    value="true"
                                    variant="secondary"
                                    formnovalidate
                                    >{{ tr('Search images') }}</Button
                                >
                            </div>
                            <template v-for="field in imageFields" :key="field.key">
                                <FormSelect
                                    v-if="!enhanced && canUseMedia && allowGeneral"
                                    :id="'settings-' + field.key"
                                    v-model="selectedImages[field.key]"
                                    :name="'identity[' + field.key + ']'"
                                    :label="field.label"
                                    :options="imageOpts"
                                    :error="error('identity.' + field.key)"
                                />
                                <div v-else>
                                    <input
                                        type="hidden"
                                        :name="'identity[' + field.key + ']'"
                                        :value="selectedImages[field.key]"
                                    />
                                    <ImageField
                                        :model-value="imageRef(selectedImages[field.key])"
                                        :label="field.label"
                                        :preview-only="!enhanced || !canUseMedia || !allowGeneral || stale"
                                        :error="error('identity.' + field.key)"
                                        @update:model-value="selectImage(field.key, $event)"
                                    />
                                </div>
                            </template>
                        </fieldset>
                    </Card>
                    <Card :title="tr('Date and time')" icon="settings">
                        <fieldset :disabled="!allowGeneral || stale" class="grid gap-4 sm:grid-cols-2">
                            <input type="hidden" name="regional[revision]" :value="draft.regional.revision" />
                            <FormSelect
                                id="settings-time-zone"
                                v-model="selections.zone"
                                name="regional[time_zone]"
                                :label="tr('Time zone')"
                                :options="timeZones"
                                :error="error('regional.time_zone')"
                            />
                            <FormSelect
                                id="settings-date-format"
                                v-model="selections.dateFormat"
                                name="regional[date_format]"
                                :label="tr('Date format')"
                                :options="dateFormats"
                                :error="error('regional.date_format')"
                            />
                        </fieldset>
                    </Card>
                </div>
            </template>
            <template #panel-appearance>
                <Card v-if="draft.presentation" :title="tr('Appearance of the window')" icon="home">
                    <fieldset :disabled="!allowGeneral || stale" class="grid gap-4 sm:grid-cols-2">
                        <FormSelect
                            v-for="field in appearance"
                            :key="field.key"
                            :id="'settings-' + field.key"
                            v-model="style[field.key]"
                            :name="'presentation[' + field.key + ']'"
                            :label="field.label"
                            :options="[...field.options]"
                            :error="error('presentation.' + field.key)"
                        />
                    </fieldset>
                </Card>
            </template>
            <template #panel-storefront>
                <div v-if="draft.presentation && draft.languages && draft.identity" class="grid grid-cols-1 gap-6">
                    <ModuleView
                        v-if="modulePage.props.configuratorViews && current.artwork_required !== undefined"
                        id="configurator-settings"
                        ref="configurator"
                        admin
                        :extension="modulePage.props.configuratorViews"
                        view="artwork"
                        :data="{
                            required: artworkRequired,
                            mockupEnabled,
                            onMockupChange: (value: boolean) => (mockupEnabled = value),
                            quantityLayout,
                            onArtworkChange: (value: boolean) => (artworkRequired = value),
                            onLayoutChange: (value: Settings['quantity_layout']) => (quantityLayout = value),
                            layoutError: error('quantity_layout'),
                            artworkError: error('artwork_required'),
                            allowGeneral,
                            stale,
                        }"
                    />
                    <AssistantPicker
                        v-if="canChooseAssistant"
                        v-model:avatar="assistantAvatar"
                        v-model:name="assistantName"
                        :disabled="!allowGeneral || stale"
                        :avatar-error="error('presentation.assistant_avatar')"
                        :name-error="error('presentation.assistant_name')"
                    />
                    <Card :title="tr('Visibilità e home standard', 'Visibility and default home')" icon="home">
                        <template #actions>
                            <ButtonLink
                                v-if="modulePage.props.adminPermissions?.includes('pages.read')"
                                href="/admin/content/home"
                                variant="secondary"
                                size="sm"
                                >{{ tr('Personalizza home', 'Customise home') }}</ButtonLink
                            >
                        </template>
                        <p class="text-sm text-zinc-600">
                            {{
                                tr(
                                    'Le opzioni di banner e prodotti valgono per la home standard.',
                                    'Banner and product switches apply to the default home page.',
                                )
                            }}
                        </p>
                        <fieldset :disabled="!allowGeneral || stale" class="grid gap-4 sm:grid-cols-2">
                            <input
                                type="hidden"
                                name="presentation[presentation_revision]"
                                :value="draft.presentation.presentation_revision"
                            />
                            <FormInput
                                v-if="publicOrigin"
                                id="settings-origin"
                                :label="tr('Public Address')"
                                :value="publicOrigin"
                                readonly
                                class="sm:col-span-2"
                            />
                            <FormSelect
                                id="settings-indexing"
                                v-model="selections.indexing"
                                name="identity[indexing_enabled]"
                                :label="tr('Allow indexing')"
                                :options="yesNo"
                                :error="error('identity.indexing_enabled')"
                            />
                            <FormSelect
                                id="settings-maintenance"
                                v-model="selections.maintenance"
                                name="identity[maintenance_enabled]"
                                :label="tr('Featured Maintenance')"
                                :options="yesNo"
                            />
                            <FormSelect
                                id="settings-hero"
                                v-model="selections.hero"
                                name="presentation[show_hero]"
                                :label="tr('Show the introduction')"
                                :options="yesNo"
                            />
                            <FormSelect
                                id="settings-featured"
                                v-model="selections.featured"
                                name="presentation[show_featured]"
                                :label="tr('Show the products listed')"
                                :options="yesNo"
                            />
                        </fieldset>
                    </Card>
                    <Card :title="tr('Showcase Languages')" icon="home">
                        <fieldset :disabled="!allowGeneral || stale" class="grid gap-4 sm:grid-cols-3">
                            <input type="hidden" name="languages[order]" :value="draft.languages.order" />
                            <Link href="/admin/settings/storefront" class="col-span-full underline">{{
                                tr('Gestisci le lingue e il loro ordine', 'Manage languages and their order')
                            }}</Link>
                            <input type="hidden" name="languages[revision]" :value="draft.languages.revision" />
                            <FormSelect
                                id="settings-italian"
                                v-model="selections.italian"
                                name="languages[italian]"
                                :label="tr('Italiano', 'Italian')"
                                :options="yesNo"
                            />
                            <FormSelect
                                id="settings-english"
                                v-model="selections.english"
                                name="languages[english]"
                                :label="tr('English')"
                                :options="yesNo"
                            />
                            <FormSelect
                                id="settings-locale"
                                v-model="selections.locale"
                                name="languages[primary]"
                                :label="tr('Primary language')"
                                :options="locales"
                                :error="error('languages.primary')"
                            />
                        </fieldset>
                    </Card>
                    <Card
                        v-for="language in textLanguages"
                        :key="language.suffix"
                        :title="tr('Contenuti home', 'Home content') + ' · ' + language.label"
                        icon="home"
                    >
                        <fieldset :disabled="!allowGeneral || stale" class="grid gap-4 sm:grid-cols-2">
                            <FormInput
                                v-for="field in textFields"
                                :id="'settings-' + field.key + language.suffix"
                                :key="field.key"
                                :name="'presentation[' + field.key + language.suffix + ']'"
                                :label="field.label"
                                :maxlength="field.max"
                                :value="draft.presentation[(field.key + language.suffix) as keyof Presentation]"
                                :error="error('presentation.' + field.key + language.suffix)"
                            />
                        </fieldset>
                    </Card>
                </div>
            </template>
            <template #panel-taxes>
                <Card v-if="draft.taxes" :title="tr('VAT Preferences')" icon="tag">
                    <fieldset :disabled="!allowTaxes || stale" class="grid gap-4 sm:grid-cols-2">
                        <input type="hidden" name="taxes[fiscal_revision]" :value="draft.taxes.fiscal_revision" />
                        <input type="hidden" name="taxes[expected_currency]" :value="draft.taxes.expected_currency" />
                        <input
                            v-if="currencyLocked"
                            type="hidden"
                            name="taxes[currency]"
                            :value="current.taxes?.currency"
                        />
                        <input
                            v-if="priceModeLocked"
                            type="hidden"
                            name="taxes[price_mode]"
                            :value="current.taxes?.price_mode"
                        />
                        <FormSelect
                            id="settings-tax-country"
                            v-model="selections.taxCountry"
                            name="taxes[country]"
                            :label="tr('Fiscal country of the store')"
                            :options="[
                                {
                                    value: '',
                                    label: tr('Nessun paese · usa l’aliquota base', 'No country · use the base rate'),
                                },
                                ...countries,
                            ]"
                            :error="error('taxes.country')"
                        />
                        <FormSelect
                            id="settings-currency"
                            v-model="selections.currency"
                            name="taxes[currency]"
                            :label="tr('Currency')"
                            :options="currencies"
                            :error="error('taxes.currency')"
                            :disabled="currencyLocked"
                            :hint="currencyLocked ? tr('It has been won by the amounts already saved.') : undefined"
                        />
                        <FormSelect
                            id="settings-price-mode"
                            v-model="selections.priceMode"
                            name="taxes[price_mode]"
                            :label="tr('Price insert')"
                            :options="priceModes"
                            :error="error('taxes.price_mode')"
                            :disabled="priceModeLocked"
                            :hint="
                                priceModeLocked
                                    ? tr(
                                          'Changing mode requires the conversion of catalogue or print prices already saved.',
                                      )
                                    : undefined
                            "
                        />
                        <FormSelect
                            id="price-display"
                            name="taxes[price_display]"
                            v-model="selections.priceDisplay"
                            :label="tr('Prices visible in the store')"
                            :options="priceDisplayOptions"
                            :error="error('taxes.price_display')"
                            :hint="tr('The saved prices and the total to be paid remain unchanged.')"
                        />
                        <FormSelect
                            id="settings-default-class"
                            v-model="selections.taxClass"
                            name="taxes[default_class_id]"
                            :label="tr('VAT class of new products')"
                            :options="taxClasses"
                            :error="error('taxes.default_class_id')"
                        />
                    </fieldset>
                    <Link
                        href="/admin/settings/taxes"
                        class="w-fit text-sm font-semibold text-mare-800 hover:underline"
                        >{{ tr('Open Tax Management') }}</Link
                    >
                </Card>
            </template>
            <template #panel-checkout>
                <div class="grid gap-6">
                    <Card v-if="draft.checkout" :title="tr('Access to checkout')" icon="cart">
                        <fieldset :disabled="!allowGeneral || stale">
                            <input type="hidden" name="checkout[revision]" :value="draft.checkout.revision" />
                            <FormSwitch
                                v-model="guestEnabled"
                                name="checkout[guest_enabled]"
                                value="true"
                                :label="tr('Allow orders without accounts')"
                            />
                        </fieldset>
                    </Card>
                    <Card
                        v-if="orderRules"
                        :title="tr('Order management')"
                        icon="cart"
                        :description="
                            tr(
                                'Production starts from the states marked as production. Preparation of the draft remains free. To send an online order always serves the confirmed payment.',
                            )
                        "
                    >
                        <fieldset :disabled="!allowGeneral || stale" class="grid gap-1">
                            <input type="hidden" name="order_rules[revision]" :value="orderRules.revision" />
                            <FormSwitch
                                v-model="orderRules.mockup_production"
                                name="order_rules[mockup_production]"
                                value="true"
                                :label="tr('Request confirmation mockup before production')"
                            />
                            <FormSwitch
                                v-model="orderRules.mockup_shipping"
                                name="order_rules[mockup_shipping]"
                                value="true"
                                :label="tr('Request confirmation mockup before shipment')"
                            />
                            <FormSwitch
                                v-model="orderRules.manual_approval"
                                name="order_rules[manual_approval]"
                                value="true"
                                :label="tr('Allows you to register an external confirmation of the mockup')"
                            />
                            <FormSwitch
                                v-model="orderRules.bank_production"
                                name="order_rules[bank_production]"
                                value="true"
                                :label="tr('Recessed pipeline before production')"
                            />
                            <FormSwitch
                                v-model="orderRules.online_production"
                                name="order_rules[online_production]"
                                value="true"
                                :label="tr('Online payment confirmed before production')"
                            />
                            <FormSwitch
                                v-model="orderRules.cod_production"
                                name="order_rules[cod_production]"
                                value="true"
                                :label="tr('Recessed mark before production')"
                            />
                            <FormSwitch
                                v-model="orderRules.bank_shipping"
                                name="order_rules[bank_shipping]"
                                value="true"
                                :label="tr('Transfer cashed before shipment')"
                            />
                            <FormSwitch
                                v-model="orderRules.cod_shipping"
                                name="order_rules[cod_shipping]"
                                value="true"
                                :label="tr('Cashed mark before shipment')"
                            />
                            <FormSwitch
                                v-model="orderRules.tracking_required"
                                name="order_rules[tracking_required]"
                                value="true"
                                :label="tr('Request tracking code to ship')"
                            />
                            <FormSwitch
                                v-model="orderRules.allow_override"
                                name="order_rules[allow_override]"
                                value="true"
                                :label="tr('Allows the motivated deductible holder for production and shipping')"
                            />
                            <p v-if="error('order_rules.revision')" class="text-red-700">
                                {{ error('order_rules.revision') }}
                            </p>
                        </fieldset></Card
                    >
                    <Card v-if="draft.destinations" :title="tr('Order-enabled countries')" icon="layers">
                        <fieldset :disabled="!allowGeneral || stale" class="grid gap-4">
                            <input
                                type="hidden"
                                name="destinations[fiscal_revision]"
                                :value="draft.destinations.fiscal_revision"
                            />
                            <p class="text-sm text-zinc-600">
                                {{
                                    destinations.length === 1
                                        ? tr('1 selected country')
                                        : destinations.length + ' paesi selezionati'
                                }}
                            </p>
                            <div
                                class="grid max-h-96 gap-3 overflow-y-auto rounded-lg border border-zinc-200 p-3 sm:grid-cols-2 lg:grid-cols-3"
                            >
                                <label
                                    v-for="country in countries"
                                    :key="country.value"
                                    class="flex items-center gap-2 text-sm"
                                >
                                    <FormCheckbox
                                        v-model="destinations"
                                        name="destinations[countries][]"
                                        :value="country.value"
                                    />
                                    {{ country.label }}
                                </label>
                            </div>
                        </fieldset>
                    </Card>
                </div>
            </template>
            <template #panel-returns>
                <div v-if="returnPolicy" class="grid items-start gap-5 lg:grid-cols-2">
                    <Card :title="rt('Returns and support')" icon="package">
                        <fieldset :disabled="!allowGeneral" class="grid gap-3 text-sm">
                            <input type="hidden" name="returns[revision]" :value="returnPolicy.revision" />
                            <FormSwitch
                                v-model="returnPolicy.enabled"
                                name="returns[enabled]"
                                value="true"
                                :label="rt('Accept online return requests')"
                            />
                            <FormSwitch
                                v-model="returnPolicy.partial"
                                name="returns[partial]"
                                value="true"
                                :label="rt('Accept partial returns')"
                            />
                            <FormSwitch
                                v-model="returnPolicy.cancel"
                                name="returns[cancel]"
                                value="true"
                                :label="rt('Cancellation requests before shipment')"
                            />
                            <FormSwitch
                                v-model="returnPolicy.photos"
                                name="returns[photos]"
                                value="true"
                                :label="rt('Allow photo attachments')"
                            />
                            <label
                                >{{ rt('Days after delivery (0 for unlimited)')
                                }}<input
                                    v-model.number="returnPolicy.days"
                                    class="form-field"
                                    name="returns[days]"
                                    type="number"
                                    min="0"
                                    max="3650"
                                    required
                            /></label>
                            <label
                                >{{ rt('Reasons, one per line')
                                }}<textarea
                                    v-model="returnPolicy.reasons"
                                    class="form-field"
                                    name="returns[reasons]"
                                    rows="6"
                                    required
                                    maxlength="2000"
                                />
                            </label>
                            <p class="text-zinc-600">
                                {{ rt('Support remains available. Staff confirm each return, restock and refund.') }}
                            </p>
                        </fieldset></Card
                    >
                    <Card :title="rt('Instructions and messages')" icon="truck">
                        <fieldset :disabled="!allowGeneral" class="grid gap-4 text-sm">
                            <label
                                >{{ rt('Return address')
                                }}<textarea
                                    v-model="returnPolicy.address"
                                    class="form-field"
                                    name="returns[address]"
                                    rows="3"
                                    maxlength="1000"
                                />
                            </label>
                            <label
                                >{{ rt('Instructions sent on approval')
                                }}<textarea
                                    v-model="returnPolicy.instructions"
                                    class="form-field"
                                    name="returns[instructions]"
                                    rows="4"
                                    maxlength="4000"
                                />
                            </label>
                            <label
                                >{{ rt('Return shipping costs')
                                }}<input
                                    v-model="returnPolicy.costs"
                                    class="form-field"
                                    name="returns[costs]"
                                    maxlength="500"
                            /></label>
                            <FormSwitch
                                v-model="returnPolicy.notify"
                                name="returns[notify]"
                                value="true"
                                :label="rt('Send email notifications')"
                            />
                            <label
                                >{{ rt('Staff recipients, one per line')
                                }}<textarea
                                    v-model="returnPolicy.recipients"
                                    class="form-field"
                                    name="returns[recipients]"
                                    :placeholder="rt('Use order notification recipients')"
                                    rows="3"
                                />
                            </label></fieldset
                    ></Card>
                </div>
            </template>
            <template #panel-modules>
                <Card v-if="draft.module_install" :title="tr('Installation of modules')" icon="box">
                    <fieldset :disabled="stale" class="grid max-w-xl gap-4">
                        <input type="hidden" name="module_install[revision]" :value="draft.module_install.revision" />
                        <FormSelect
                            id="settings-module-mode"
                            v-model="moduleMode"
                            name="module_install[mode]"
                            :label="tr('Installation mode')"
                            :options="moduleModes"
                            :error="error('module_install.mode')"
                        />
                        <p class="text-sm text-zinc-600">
                            {{
                                tr(
                                    'The panel accepts signed packages when the supervisor is configured. The terminal mode reserves the installation and updates to the server.',
                                )
                            }}
                        </p>
                        <FormInput
                            id="settings-module-password"
                            name="module_install[password]"
                            type="password"
                            :label="tr('Current password of the owner')"
                            autocomplete="current-password"
                            maxlength="1024"
                            :error="error('module_install.password')"
                            :hint="tr('It\'s for a change of mode.')"
                        />
                    </fieldset>
                    <Link href="/admin/modules" class="w-fit text-sm font-semibold text-mare-800 hover:underline">{{
                        tr('Open Module Management')
                    }}</Link>
                </Card>
            </template>
        </Tabs>
        <Button
            v-if="allowGeneral || allowTaxes"
            type="submit"
            class="w-fit"
            :disabled="stale || checkingConfigurator"
            >{{ tr('Save Settings') }}</Button
        >
    </form>
</template>
