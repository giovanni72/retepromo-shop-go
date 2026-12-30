<script setup lang="ts">
import { computed, nextTick, ref, useTemplateRef, watch } from 'vue';
import { useAdminLanguage } from '../../composables/adminLanguage';
import { useAdminPermissions } from '../../composables/adminPermissions';
import { localDate, seconds, newTile, type CopyIssue, type Section, type Options } from '../../types/homepage';
import { mediaRef } from '../../types/media';
import FormCheckbox from '../FormCheckbox.vue';
import FormSelect from '../FormSelect.vue';
import Button from '../Button.vue';
import ImageField from '../media/ImageField.vue';
import HomeCopyFields from './HomeCopyFields.vue';
import HomeSelection from './HomeSelection.vue';

const block = defineModel<Section>({ required: true });
const props = defineProps<{
    locale: string;
    options: Options;
    copyIssue?: CopyIssue;
}>();
const { t } = useAdminLanguage();
const can = useAdminPermissions();
const current = ref(0);
const tile = computed(() => block.value.tiles[current.value]);
const tileFields = useTemplateRef('tileFields');
watch(
    () => block.value,
    () => {
        current.value = 0;
    },
);
watch(
    () => props.copyIssue,
    async (issue) => {
        if (!issue || issue.tile === null) return;
        current.value = issue.tile;
        if (issue.field === 'image' || issue.field === 'mobile') {
            await nextTick();
            tileFields.value?.querySelector<HTMLButtonElement>('button[aria-invalid=true]')?.focus();
        }
    },
    { immediate: true },
);
function addTile() {
    block.value.layout = '';
    block.value.tiles.push(newTile());
    current.value = block.value.tiles.length - 1;
}
function removeTile() {
    block.value.tiles.splice(current.value, 1);
    current.value = Math.max(0, current.value - 1);
    block.value.layout = '';
}
const price = computed({
    get: () => (block.value.max_price ? block.value.max_price / 100 : ''),
    set: (value: string | number) => {
        block.value.max_price = Math.round(Number(value) * 100);
    },
});
function chooseSource(value: string) {
    block.value.source = value;
    if (value !== 'manual') block.value.products = [];
}
const columns = computed(() => (block.value.kind === 'banners' ? [1, 2, 3, 4] : [2, 3, 4]));
const sources = [
    { value: 'catalog', label: t('Ordine del catalogo', 'Catalogue order') },
    { value: 'manual', label: t('Selezione manuale', 'Manual selection') },
    { value: 'new', label: t('Nuovi arrivi', 'New arrivals') },
    { value: 'best', label: t('Contrassegnati come best seller', 'Marked as best sellers') },
    { value: 'promotions', label: t('Promozioni attive', 'Active promotions') },
];
</script>
<template>
    <div class="grid min-w-0 gap-3">
        <template v-if="block.kind === 'products'">
            <FormSelect
                id="home-source"
                :label="t('Origine dei prodotti', 'Product source')"
                :model-value="block.source"
                :options="sources"
                @update:model-value="chooseSource($event ?? 'catalog')"
            />
            <HomeSelection
                v-if="block.source === 'manual'"
                v-model="block.products"
                v-model:selected-names="block.names"
                :label="t('Seleziona prodotti', 'Select products')"
                products
            />
            <FormSelect
                id="home-product-style"
                v-model="block.layout"
                :label="t('Visualizzazione', 'Display')"
                :options="[
                    { value: '', label: t('Griglia', 'Grid') },
                    { value: 'carousel', label: t('Carosello', 'Carousel') },
                ]"
            />
        </template>
        <template v-if="block.kind === 'banners'">
            <FormSelect
                id="home-banner-style"
                v-model="block.layout"
                :label="t('Visualizzazione', 'Display')"
                :options="[
                    { value: 'slider', label: t('Scorrimento', 'Slider') },
                    { value: 'grid', label: t('Affiancati', 'Side by side') },
                ]"
            />
            <p class="text-xs text-zinc-600">
                {{
                    t(
                        'Senza selezione vengono inclusi tutti i banner attivi.',
                        'Leave empty to include all active banners.',
                    )
                }}
            </p>
            <label v-for="banner in options.banners" :key="banner.id" class="flex items-center gap-2 text-sm"
                ><FormCheckbox
                    v-model="block.banners"
                    :value="banner.id"
                    :disabled="block.banners.length >= 24 && !block.banners.includes(banner.id)"
                />{{ banner.label }}</label
            >
            <button
                v-for="id in block.banners.filter((id) => !options.banners.some((b) => b.id === id))"
                :key="id"
                type="button"
                class="text-start text-sm text-red-700"
                @click="block.banners = block.banners.filter((n) => n !== id)"
            >
                {{ t('Rimuovi banner inattivo', 'Remove inactive banner') }} #{{ id }}
            </button>
            <a href="/admin/content/banners" target="_blank" rel="noopener" class="text-sm text-mare-800 underline"
                >{{ t('Gestisci banner', 'Manage banners') }} ↗</a
            >
        </template>
        <div
            v-if="['products', 'categories', 'brands'].includes(block.kind) || block.layout === 'grid'"
            class="grid grid-cols-2 gap-3"
        >
            <label class="grid gap-1 text-sm"
                >{{ t('Colonne', 'Columns')
                }}<select v-model="block.columns" class="form-field">
                    <option v-for="n in columns" :key="n" :value="n">{{ n }}</option>
                </select></label
            >
            <label v-if="block.kind !== 'banners'" class="grid gap-1 text-sm"
                >{{ t('Elementi', 'Items')
                }}<select v-model="block.limit" class="form-field">
                    <option v-for="n in 24" :key="n" :value="n">{{ n }}</option>
                </select></label
            >
        </div>
        <HomeSelection
            v-if="['products', 'categories'].includes(block.kind)"
            v-model="block.categories"
            :choices="options.categories"
            :label="t('Categorie', 'Categories')"
        />
        <HomeSelection
            v-if="['products', 'brands'].includes(block.kind)"
            v-model="block.brands"
            :choices="options.brands"
            :label="t('Marchi', 'Brands')"
        />
        <p v-if="['categories', 'brands'].includes(block.kind)" class="text-xs text-zinc-600">
            {{ t('Lascia vuoto per la selezione automatica.', 'Leave empty for automatic selection.') }}
        </p>
        <template v-if="block.kind === 'products'">
            <label class="grid gap-1 text-sm"
                >{{ t('Prezzo base massimo di catalogo', 'Maximum base catalogue price')
                }}<input
                    v-model.number="price"
                    class="form-field"
                    type="number"
                    step="0.01"
                    min="0"
                    :placeholder="t('Senza limite', 'No limit')"
            /></label>
            <label class="flex items-center gap-2 text-sm"
                ><FormCheckbox v-model="block.available" />{{ t('Solo disponibili', 'In stock only') }}</label
            >
        </template>
        <template v-if="block.kind === 'columns' || block.kind === 'faq'">
            <div class="flex flex-wrap items-center gap-1">
                <span class="mr-1 text-sm font-medium">{{
                    block.kind === 'faq' ? t('Domanda', 'Question') : t('Colonna', 'Column')
                }}</span>
                <Button
                    v-for="(_, i) in block.tiles"
                    :key="i"
                    size="sm"
                    :variant="current === i ? 'primary' : 'secondary'"
                    @click="current = i"
                    >{{ i + 1 }}</Button
                >
                <Button
                    v-if="block.tiles.length < 4"
                    size="sm"
                    icon="plus"
                    variant="secondary"
                    :aria-label="t('Aggiungi contenuto', 'Add content')"
                    @click="addTile"
                />
            </div>
            <FormSelect
                v-if="block.kind === 'columns' && block.tiles.length === 2"
                id="home-split"
                v-model="block.layout"
                :label="t('Proporzioni', 'Proportions')"
                :options="[
                    { value: '', label: '50 / 50' },
                    { value: 'wide-left', label: '66 / 33' },
                    { value: 'wide-right', label: '33 / 66' },
                ]"
            />
            <div v-if="tile" ref="tileFields" :key="current" class="grid min-w-0 gap-3 rounded-xl bg-zinc-50 p-3">
                <template v-if="block.kind === 'columns' && can('media.read')">
                    <ImageField
                        :model-value="tile.image ? mediaRef(tile.image) : ''"
                        :error="
                            copyIssue?.tile === current && copyIssue.field === 'image' ? copyIssue.message : undefined
                        "
                        :label="t('Immagine principale', 'Main image')"
                        @update:model-value="tile.image = Number($event.slice(6))"
                    />
                    <ImageField
                        :model-value="tile.mobile ? mediaRef(tile.mobile) : ''"
                        :error="
                            copyIssue?.tile === current && copyIssue.field === 'mobile' ? copyIssue.message : undefined
                        "
                        :label="t('Immagine mobile facoltativa', 'Optional mobile image')"
                        @update:model-value="tile.mobile = Number($event.slice(6))"
                    />
                </template>
                <HomeCopyFields
                    v-model="tile.copy"
                    :locale="locale"
                    :primary="options.languages.primary"
                    :issue="copyIssue?.tile === current ? copyIssue : undefined"
                    :image="!!tile.image"
                    :faq="block.kind === 'faq'"
                />
                <Button v-if="block.tiles.length > 1" variant="danger-text" @click="removeTile">{{
                    t('Rimuovi contenuto', 'Remove content')
                }}</Button>
            </div>
        </template>
        <FormSelect
            v-if="block.kind === 'divider'"
            id="home-divider"
            v-model="block.layout"
            :label="t('Separatore', 'Divider')"
            :options="[
                { value: 'line', label: t('Linea', 'Line') },
                { value: 'space', label: t('Spazio', 'Space') },
            ]"
        />
        <details v-else :open="!['columns', 'faq'].includes(block.kind)">
            <summary class="cursor-pointer text-sm font-semibold">
                {{ t('Titolo, testo e pulsante della sezione', 'Section title, text and button') }}
            </summary>
            <div class="mt-3 grid gap-3">
                <HomeCopyFields
                    v-model="block.copy"
                    :locale="locale"
                    :primary="options.languages.primary"
                    :issue="copyIssue?.tile === null ? copyIssue : undefined"
                />
            </div>
        </details>
        <details class="border-t border-zinc-200 pt-3">
            <summary class="cursor-pointer text-sm font-semibold">
                {{ t('Aspetto, dispositivi e date', 'Appearance, devices and dates') }}
            </summary>
            <div class="mt-3 grid min-w-0 gap-3">
                <FormSelect
                    id="home-tone"
                    v-model="block.tone"
                    :label="t('Sfondo', 'Background')"
                    :options="[
                        { value: '', label: t('Pagina', 'Page') },
                        { value: 'soft', label: t('Grigio chiaro', 'Light grey') },
                        { value: 'brand', label: t('Colore del tema', 'Theme colour') },
                    ]"
                />
                <FormSelect
                    id="home-device"
                    v-model="block.device"
                    :label="t('Visibilità', 'Visibility')"
                    :options="[
                        { value: '', label: t('Tutti i dispositivi', 'All devices') },
                        { value: 'desktop', label: 'Desktop / tablet' },
                        { value: 'mobile', label: 'Mobile' },
                    ]"
                />
                <label v-for="field in ['start', 'end'] as const" :key="field" class="grid gap-1 text-sm">
                    {{ field === 'start' ? t('Mostra da', 'Show from') : t('Nascondi da', 'Hide from') }}
                    <input
                        class="form-field min-w-0"
                        type="datetime-local"
                        :value="localDate(block[field])"
                        @change="block[field] = seconds(($event.target as HTMLInputElement).value)"
                    />
                </label>
                <p class="text-xs text-zinc-600">
                    {{
                        t(
                            'Orario locale del dispositivo. L’anteprima ignora le date.',
                            'Device local time. Preview ignores dates.',
                        )
                    }}
                </p>
            </div>
        </details>
    </div>
</template>
