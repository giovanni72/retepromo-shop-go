<script setup lang="ts">
import FilterForm from '../../../components/admin/FilterForm.vue';
import FilterActions from '../../../components/admin/FilterActions.vue';
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import messagesIT from '../../../../translations/ui/adminCatalog.json';

import Alert from '../../../components/Alert.vue';
import FormCheckbox from '../../../components/FormCheckbox.vue';
import { Head, router, useForm } from '@inertiajs/vue3';
import PageHeader from '../../../components/PageHeader.vue';
import { computed, inject, nextTick, onBeforeUnmount, ref, watch } from 'vue';

import RemoColorReview from '../../../components/admin/RemoColorReview.vue';
import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import FormSelect from '../../../components/FormSelect.vue';
import CatalogPager from '../../../components/catalog/CatalogPager.vue';
import ColorSwatch from '../../../components/catalog/ColorSwatch.vue';
import ModelInput from '../../../components/catalog/ModelInput.vue';
import ImageField from '../../../components/media/ImageField.vue';
import { previewUrl } from '../../../types/media';
import { useAdminPermissions } from '../../../composables/adminPermissions';
import type { Page, Swatch } from '../../../types/catalog';

const tr = useInterfaceLanguage(messagesIT);
type Color = Swatch & { id: number; media: string; active: boolean; imported: boolean; edited: boolean };
type Value = { id: number; name: string; name_en: string; in_use: boolean; color: Color | null; general: Color | null };
type Filter = { brand: number; q: string; missing: boolean };

const props = defineProps<{ values: Page<Value>; brands: { id: number; name: string }[]; filter: Filter }>();
const can = useAdminPermissions();
const remoAvailable = inject('remoAvailable', ref(false));
const reviewOpen = inject('remoColorsOpen', ref(false));
const canMatch = computed(() => remoAvailable.value && can('products.bulk') && can('products.write'));
onBeforeUnmount(() => (reviewOpen.value = false));
const base = '/admin/catalog/colors';
const search = ref(props.filter.q);
const editing = ref<Value>();
const form = useForm({ code: '', hex_codes: ['#000000'], image: '', active: true });
const removal = useForm({});

const palettes = computed(() => [
    { value: '0', label: tr('General colors') },
    ...props.brands.map((brand) => ({ value: String(brand.id), label: brand.name })),
]);
const paletteName = computed(
    () => palettes.value.find(({ value }) => value === String(props.filter.brand))?.label ?? '',
);

watch(
    () => props.filter.q,
    (value) => (search.value = value),
);

function query(changes: Partial<Filter & { page: number }> = {}) {
    const next = { ...props.filter, page: props.values.current_page, ...changes };
    const params = new URLSearchParams();
    if (next.brand) params.set('brand', String(next.brand));
    if (next.q) params.set('q', next.q);
    if (next.missing) params.set('missing', '1');
    if (next.page > 1) params.set('page', String(next.page));
    return params.size ? '?' + params.toString() : '';
}

function edit(value: Value) {
    editing.value = value;
    form.clearErrors();
    const color = value.color;
    form.code = color?.code ?? '';
    form.hex_codes = [...(color?.hex_codes ?? value.general?.hex_codes ?? ['#000000'])];
    form.image = color?.media ?? '';
    form.active = color?.active ?? true;
    void nextTick(() => document.getElementById('color-hex-0')?.focus());
}

function save() {
    if (!editing.value) return;
    form.put(`${base}/${editing.value.id}` + query(), {
        preserveScroll: true,
        onSuccess: () => (editing.value = undefined),
    });
}

function remove(value: Value) {
    const question = value.color?.imported
        ? tr(
              'Disattivare il colore di «:a» in :b? L’importazione non lo riattiverà.',
              'Disable the colour of “:a” in :b? The import will not enable it again.',
              { a: value.name, b: paletteName.value },
          )
        : tr('Rimuovere il colore di «:a» da :b?', 'Remove the colour of “:a” from :b?', {
              a: value.name,
              b: paletteName.value,
          });
    if (!window.confirm(question)) return;
    removal.delete(`${base}/${value.id}` + query(), {
        preserveScroll: true,
        onSuccess: () => {
            if (editing.value?.id === value.id) editing.value = undefined;
        },
    });
}

const listProps = ['values', 'filter'];

function applied(ids: number[], more: boolean) {
    reviewOpen.value = more;
    if (editing.value && ids.includes(editing.value.id)) editing.value = undefined;
    router.reload({ only: listProps });
}
</script>

<template>
    <Head :title="tr('Colours')" />
    <PageHeader
        :title="tr('Colours')"
        back-href="/admin/catalog/options"
        :back-label="tr('Opzioni prodotto', 'Product options')"
        :description="tr('Pallini color shown in showcase, general or specific for brand.')"
    >
        <template v-if="canMatch" #actions>
            <Button
                icon="sparkles"
                aria-haspopup="dialog"
                :disabled="form.processing || removal.processing"
                @click="reviewOpen = true"
            >
                {{ tr('Remo · Completa colori', 'Remo · Fill colours') }}
            </Button>
        </template>
    </PageHeader>
    <RemoColorReview
        v-if="canMatch && reviewOpen"
        :palette="paletteName"
        :brand="filter.brand"
        :search="filter.q"
        @close="reviewOpen = false"
        @applied="applied"
    />
    <Card :title="tr('Palette')" icon="image">
        <FilterForm class="flex flex-wrap items-end gap-3" :action="base" :only="listProps" v-slot="actions">
            <FormSelect
                id="color-palette"
                name="brand"
                :label="tr('Colors of')"
                :options="palettes"
                :model-value="String(filter.brand)"
            />
            <ModelInput
                v-model="search"
                id="color-search"
                name="q"
                :label="tr('Search for colour')"
                type="search"
                maxlength="80"
            />
            <label class="flex items-center gap-2 py-2 text-sm">
                <FormCheckbox :checked="filter.missing" name="missing" value="1" />
                {{ tr('Only used colors without ball') }}
            </label>
            <FilterActions v-bind="actions" />
        </FilterForm>
        <p class="text-sm text-zinc-600">
            {{ tr('A product shows the color of its brand and, if it fails, the general color.') }}
            <template v-if="filter.brand">{{
                tr('Here you will find the colors used by the brand products or already defined for him.')
            }}</template>
        </p>
    </Card>
    <div class="grid items-start gap-4 lg:grid-cols-[minmax(0,2fr)_minmax(17rem,1fr)]">
        <Card :title="paletteName" icon="layers">
            <p v-if="!values.data.length" class="text-sm text-zinc-600">{{ tr('No color matches the filters.') }}</p>
            <ul v-else class="divide-y divide-zinc-100">
                <li
                    v-for="value in values.data"
                    :key="value.id"
                    class="flex flex-wrap items-center justify-between gap-3 py-3"
                    :class="{ 'bg-zinc-50': editing?.id === value.id }"
                >
                    <div class="flex min-w-0 flex-1 items-center gap-3">
                        <ColorSwatch v-if="value.color ?? value.general" :swatch="value.color ?? value.general" />
                        <span
                            v-else
                            class="grid size-8 shrink-0 place-items-center rounded-full border border-dashed border-zinc-300 text-xs text-zinc-500"
                            aria-hidden="true"
                            >?</span
                        >
                        <div class="min-w-0">
                            <p class="break-words font-semibold">{{ value.name }}</p>
                            <p class="text-sm text-zinc-600">
                                <template v-if="value.color">
                                    {{ value.color.hex_codes?.join(' · ')
                                    }}{{
                                        value.color.media
                                            ? (value.color.hex_codes?.length ? ' · ' : '') + 'immagine'
                                            : ''
                                    }}
                                    <template v-if="value.color.code">
                                        {{ tr('· code') }} {{ value.color.code }}</template
                                    >
                                    <template v-if="!value.color.active"> {{ tr('· disabled') }}</template>
                                    <template v-if="value.color.imported && value.color.edited">
                                        {{ tr('· amended here, import does not change it') }}</template
                                    >
                                </template>
                                <template v-else-if="value.general">{{ tr('Use general color') }}</template>
                                <template v-else>{{ tr('No colour') }}</template>
                                <template v-if="!value.in_use"> {{ tr('· not used') }}</template>
                            </p>
                        </div>
                    </div>
                    <div v-if="can('products.write')" class="flex items-center gap-2">
                        <Button
                            type="button"
                            size="sm"
                            variant="secondary"
                            :aria-label="tr('Modifica il colore di', 'Edit the colour of') + ' ' + value.name"
                            @click="edit(value)"
                        >
                            {{ value.color ? tr('Edit') : tr('Set') }}
                        </Button>
                        <Button
                            v-if="value.color && (value.color.active || !value.color.imported)"
                            type="button"
                            size="sm"
                            variant="secondary"
                            :disabled="removal.processing"
                            :aria-label="tr('Rimuovi il colore di', 'Remove the colour of') + ' ' + value.name"
                            @click="remove(value)"
                        >
                            {{ tr('Remove') }}
                        </Button>
                    </div>
                </li>
            </ul>
            <CatalogPager :only="listProps" :page="values" :label="tr('Color pages')" />
        </Card>
        <Card v-if="can('products.write') && editing" :title="editing.name" icon="pencil">
            <form class="grid gap-3" @submit.prevent="save">
                <p class="text-sm text-zinc-600">{{ paletteName }}</p>
                <div class="flex items-center gap-3">
                    <ColorSwatch
                        :swatch="{
                            code: form.code,
                            hex_codes: form.hex_codes,
                            image: form.image ? previewUrl(form.image) : '',
                        }"
                    />
                    <span class="text-sm text-zinc-600">{{ tr('Preview') }}</span>
                </div>
                <div v-for="(_, index) in form.hex_codes" :key="index" class="flex items-end gap-2">
                    <input
                        v-model="form.hex_codes[index]"
                        type="color"
                        class="h-10 w-12 cursor-pointer rounded-lg border border-zinc-300 bg-white p-1"
                        :aria-label="tr('Scegli il colore :a', 'Choose colour :a', { a: index + 1 })"
                    />
                    <ModelInput
                        v-model="form.hex_codes[index]"
                        :id="`color-hex-${index}`"
                        :label="index ? tr('Colore :a', 'Colour :a', { a: index + 1 }) : tr('Colour')"
                        maxlength="7"
                        pattern="#[0-9a-fA-F]{6}"
                        required
                    />
                    <Button
                        v-if="form.hex_codes.length > 1 || form.image"
                        type="button"
                        size="sm"
                        variant="secondary"
                        :aria-label="tr('Togli il colore :a', 'Remove colour :a', { a: index + 1 })"
                        @click="form.hex_codes.splice(index, 1)"
                    >
                        {{ tr('Remove [2]') }}
                    </Button>
                </div>
                <ImageField
                    v-if="can('media.read')"
                    v-model="form.image"
                    :label="tr('Image (print, camouflage, texture)')"
                    :error="form.errors.image"
                />
                <Alert v-if="form.errors.hex_codes" tone="error">
                    {{ form.errors.hex_codes }}
                </Alert>
                <Button
                    v-if="form.hex_codes.length < 3"
                    type="button"
                    size="sm"
                    variant="secondary"
                    class="justify-self-start"
                    @click="form.hex_codes.push(form.hex_codes.at(-1) ?? '#000000')"
                >
                    {{ tr('Add a color (bicolor or mélange)') }}
                </Button>
                <ModelInput
                    v-model="form.code"
                    id="color-code"
                    :label="tr('Supplier Code')"
                    maxlength="40"
                    :error="form.errors.code"
                />
                <label class="flex items-center gap-2 text-sm">
                    <FormCheckbox v-model="form.active" />
                    {{ tr('Active in the store') }}
                </label>
                <div class="flex flex-wrap gap-2">
                    <Button type="submit" :disabled="form.processing">{{ tr('Save Color') }}</Button>
                    <Button type="button" variant="secondary" @click="editing = undefined">{{ tr('Cancel') }}</Button>
                </div>
            </form>
        </Card>
    </div>
</template>
