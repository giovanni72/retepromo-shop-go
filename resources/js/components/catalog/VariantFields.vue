<script setup lang="ts">
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';

import { computed, ref, watch } from 'vue';
import Button from '../Button.vue';
import Card from '../Card.vue';
import Icon from '../Icon.vue';
import FormSwitch from '../FormSwitch.vue';
import MediaPicker from '../media/MediaPicker.vue';
import { previewUrl } from '../../types/media';
import type { CatalogOption } from '../../types/catalog';
import { variantRow, changedVariant, type VariantRow } from './variantRows';

const tr = useInterfaceLanguage(messagesIT);
const rows = defineModel<VariantRow[]>({ required: true });
const props = defineProps<{
    axes: CatalogOption[];
    currency: string;
    priceMode: string;
    specialPrices: boolean;
    manageStock: boolean;
    canWrite: boolean;
    canCreate: boolean;
    canDelete: boolean;
    canChooseMedia: boolean;
    errors: Record<string, string | undefined>;
    submitted: number[];
}>();
defineEmits<{ options: [] }>();
const columns = computed(() =>
    props.specialPrices
        ? 'xl:grid-cols-[3rem_minmax(8rem,1.3fr)_minmax(7rem,1fr)_6rem_6rem_6rem_4rem_3rem]'
        : 'xl:grid-cols-[3rem_minmax(9rem,1.3fr)_minmax(8rem,1fr)_7rem_6rem_4rem_3rem]',
);
const search = ref('');
const page = ref(1);
const size = 20;
const choosing = ref<VariantRow>();
const editing = ref<number>();
let nextKey = -1;
const ready = computed(
    () =>
        props.axes.length > 0 &&
        props.axes.every((axis) => axis.values?.length) &&
        new Set(props.axes.map((axis) => axis.id)).size === props.axes.length,
);
const names = computed(
    () => new Map(props.axes.flatMap((axis) => (axis.values ?? []).map((value) => [value.id, value.name] as const))),
);
const combination = (row: Pick<VariantRow, 'value_ids'>) =>
    row.value_ids.map((id) => names.value.get(id) ?? '—').join(' / ');
const filtered = computed(() => {
    const q = search.value.trim().toLowerCase();
    if (!q) return rows.value;
    return rows.value.filter((row) => {
        const matches = (entry: Pick<VariantRow, 'sku' | 'value_ids'>) =>
            (entry.sku + ' ' + combination(entry)).toLowerCase().includes(q);
        return matches(row) || (row.original && matches(row.original));
    });
});
const pages = computed(() => Math.max(1, Math.ceil(filtered.value.length / size)));
const visible = computed(() => filtered.value.slice((page.value - 1) * size, page.value * size));
const changed = computed(() => rows.value.filter((row) => changedVariant(row, props.manageStock)).length);
const removed = computed(() => rows.value.filter((row) => row.remove).length);
const issues = computed(() => {
    const map = new Map<number, string>();
    for (const [field, message] of Object.entries(props.errors)) {
        const match = /^variants\.(\d+)\./.exec(field);
        if (match && message) {
            const key = props.submitted[Number(match[1])];
            if (key !== undefined) map.set(key, [map.get(key), message].filter(Boolean).join(' '));
        }
    }
    return map;
});
watch(issues, (errors) => {
    const index = rows.value.findIndex((row) => errors.has(row.key));
    if (index < 0) return;
    search.value = '';
    page.value = Math.floor(index / size) + 1;
    editing.value = rows.value[index].key;
});
watch(pages, (count) => {
    page.value = Math.min(page.value, count);
});
function add() {
    search.value = '';
    page.value = 1;
    const row = variantRow(undefined, nextKey--);
    row.value_ids = props.axes.map(() => 0);
    rows.value.unshift(row);
}
function remove(row: VariantRow) {
    if (!row.id) rows.value.splice(rows.value.indexOf(row), 1);
    else row.remove = !row.remove;
}
function assign(files: string[]) {
    if (choosing.value) choosing.value.image_key = files[0] ?? '';
    choosing.value = undefined;
}
</script>
<template>
    <Card :title="tr('Variants')">
        <template #actions>
            <Button v-if="canWrite && canCreate && ready" icon="plus" size="sm" @click="add">{{
                tr('Add variant')
            }}</Button>
        </template>
        <p v-if="errors.variants" tabindex="-1" data-panel-error role="alert" class="text-sm text-red-700">
            {{ errors.variants }}
        </p>
        <div v-if="!ready" class="text-sm text-zinc-600">
            {{ tr('Select different options with at least one value to create variants.') }}
            <button type="button" class="font-semibold text-brand-800 underline" @click="$emit('options')">
                {{ tr('Go to Options') }}
            </button>
        </div>
        <template v-else>
            <div class="flex flex-wrap items-center justify-between gap-3">
                <div class="text-sm text-zinc-600">
                    <p>
                        {{ rows.length }} {{ tr('variants ·') }}
                        {{ rows.filter((row) => row.active && !row.remove).length }} {{ tr('active') }}
                        <span v-if="changed" class="font-semibold text-brand-800">
                            · {{ changed }} {{ tr('to save') }}</span
                        >
                    </p>
                    <p v-if="canWrite" class="mt-1 text-xs">
                        {{ tr('The changes are saved together with the product.') }}
                    </p>
                </div>
                <input
                    v-if="rows.length"
                    v-model="search"
                    type="search"
                    :placeholder="tr('Find SKU or combination')"
                    :aria-label="tr('Find SKU or combination')"
                    class="form-field sm:max-w-72"
                    @input="page = 1"
                    @keydown.enter.prevent
                />
            </div>
            <p v-if="removed" class="rounded-lg bg-red-50 px-3 py-2 text-sm text-red-800">
                {{ tr('Variants to be removed from the rescue:') }} {{ removed }}{{ tr('Use Restore to cancel.') }}
            </p>
            <p v-if="!visible.length" class="py-5 text-center text-sm text-zinc-500">
                {{ rows.length ? tr('No results.') : tr('No variant. Add the first combination.') }}
            </p>
            <div v-else class="divide-y divide-zinc-200">
                <div
                    class="hidden items-center gap-3 rounded-t-lg bg-zinc-50 px-3 py-2 text-xs font-medium text-zinc-600 xl:grid"
                    :class="columns"
                >
                    <span>{{ tr('Photos') }}</span><span>{{ axes.map((a) => a.name).join(' / ') }}</span><span>SKU</span
                    ><span
                        >{{ tr('Price') }} {{ currency }} <br />{{ tr('IVA', 'VAT amount') }}
                        {{ priceMode === 'inclusive' ? 'inclusa' : 'esclusa' }}</span
                    ><span v-if="specialPrices">{{ tr('Special') }} {{ currency }}</span><span>{{ tr('Stock') }}</span
                    ><span>{{ tr('Enable') }}</span><span class="sr-only">{{ tr('Actions') }}</span>
                </div>
                <div
                    v-for="row in visible"
                    :key="row.key"
                    class="px-3 py-3"
                    :class="
                        row.remove || issues.has(row.key)
                            ? 'bg-red-50'
                            : changedVariant(row, manageStock)
                              ? 'bg-mare-500/5'
                              : ''
                    "
                >
                    <div class="grid grid-cols-2 items-center gap-3 sm:grid-cols-4" :class="columns">
                        <div class="flex items-center gap-1">
                            <button
                                type="button"
                                class="grid size-12 shrink-0 place-items-center overflow-hidden rounded-lg border border-zinc-200 bg-white enabled:hover:border-mare-500"
                                :disabled="!canChooseMedia || row.remove"
                                :aria-label="tr('Immagine', 'Image') + ' ' + row.sku"
                                @click="choosing = row"
                            >
                                <img
                                    v-if="row.image_key"
                                    loading="lazy"
                                    :src="previewUrl(row.image_key)"
                                    alt=""
                                    class="size-11 object-contain"
                                /><Icon v-else name="image" class="text-zinc-400" />
                            </button>
                        </div>
                        <button
                            type="button"
                            class="flex items-center gap-2 text-left text-sm font-medium break-words text-brand-800 enabled:hover:underline sm:col-span-3 xl:col-span-1"
                            :disabled="!canWrite || row.remove"
                            :aria-expanded="editing === row.key || !row.id"
                            @click="editing = editing === row.key ? undefined : row.key"
                        >
                            {{ row.id ? combination(row) : tr('New variant')
                            }}<Icon v-if="canWrite && row.id" name="pencil" size="sm" class="shrink-0" />
                        </button>
                        <label class="col-span-2 text-xs sm:col-span-1"
                            ><span class="xl:sr-only">SKU</span
                            ><input
                                v-model="row.sku"
                                class="form-field h-9"
                                maxlength="64"
                                :disabled="!canWrite || row.remove"
                        /></label>
                        <label class="text-xs"
                            ><span class="xl:sr-only"
                                >{{ tr('Price') }} {{ currency }} {{ tr('IVA', 'VAT amount') }}
                                {{ priceMode === 'inclusive' ? 'inclusa' : 'esclusa' }}</span
                            ><input
                                v-model="row.price"
                                inputmode="decimal"
                                class="form-field h-9 text-right tabular-nums"
                                :disabled="!canWrite || row.remove"
                        /></label>
                        <label v-if="specialPrices" class="text-xs font-medium text-brand-800"
                            ><span class="xl:sr-only">{{ tr('Special') }} {{ currency }}</span
                            ><input
                                v-model="row.special_price"
                                inputmode="decimal"
                                class="form-field h-9 text-right tabular-nums"
                                :disabled="!canWrite || row.remove"
                                placeholder="—"
                        /></label>
                        <label class="text-xs"
                            ><span class="xl:sr-only">{{ tr('Stock') }}</span
                            ><input
                                v-if="manageStock"
                                type="number"
                                step="any"
                                :value="row.stock"
                                class="form-field h-9 tabular-nums"
                                :disabled="!canWrite || row.remove"
                                @input="
                                    row.stock =
                                        ($event.target as HTMLInputElement).value === ''
                                            ? null
                                            : ($event.target as HTMLInputElement).valueAsNumber
                                "
                            /><span v-else class="block">{{ tr('Not managed') }}</span></label
                        >
                        <FormSwitch v-model="row.active" :disabled="!canWrite || row.remove" :label="tr('Enable')"
                            ><span class="xl:sr-only">{{ tr('Enable') }}</span
                            ><span class="sr-only"> {{ tr('variant') }} {{ row.sku }}</span></FormSwitch
                        >
                        <button
                            v-if="canWrite && (!row.id || canDelete)"
                            type="button"
                            class="grid size-9 place-items-center justify-self-end rounded-lg text-red-700 hover:bg-red-100"
                            :title="row.remove ? tr('Restore [2]') : tr('Delete variant')"
                            :aria-label="(row.remove ? tr('Restore ') : tr('Delete variant ')) + row.sku"
                            @click="remove(row)"
                        >
                            <Icon :name="row.remove ? 'undo' : 'trash'" size="md" />
                        </button>
                    </div>
                    <div
                        v-if="(!row.id || editing === row.key) && !row.remove"
                        class="mt-3 flex flex-wrap items-end gap-3"
                    >
                        <label v-for="(axis, i) in axes" :key="axis.id" class="min-w-36 flex-1 text-xs font-medium"
                            >{{ axis.name }}
                            <select v-model="row.value_ids[i]" class="form-field mt-1" :disabled="!canWrite">
                                <option :value="0">{{ tr('Choose') }}</option>
                                <option v-for="value in axis.values" :key="value.id" :value="value.id">
                                    {{ value.name }}
                                </option>
                            </select>
                        </label>
                        <Button
                            v-if="canChooseMedia && row.image_key"
                            size="sm"
                            variant="danger-text"
                            @click="row.image_key = ''"
                            >{{ tr('Remove photo') }}</Button
                        >
                    </div>
                    <p v-if="row.remove" class="mt-1 text-xs text-red-700">{{ tr('To delete to the rescue') }}</p>
                    <p
                        v-if="issues.has(row.key)"
                        role="alert"
                        tabindex="-1"
                        data-panel-error
                        class="mt-2 text-sm text-red-700"
                    >
                        {{ issues.get(row.key) }}
                    </p>
                </div>
            </div>
            <div v-if="pages > 1" class="flex items-center justify-between gap-2 text-sm">
                <Button size="sm" variant="secondary" :disabled="page === 1" @click="page--">{{
                    tr('Previous')
                }}</Button>
                <span>{{ page }} / {{ pages }} · {{ filtered.length }} {{ tr('variants') }}</span>
                <Button size="sm" variant="secondary" :disabled="page === pages" @click="page++">{{
                    tr('Next')
                }}</Button>
            </div>
            <MediaPicker v-if="choosing" :limit="1" :excluded="[]" @close="choosing = undefined" @select="assign" />
        </template>
    </Card>
</template>
