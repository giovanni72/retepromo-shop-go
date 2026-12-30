<script setup lang="ts">
import { computed, ref, useId, watch } from 'vue';
import { useAdminLanguage } from '../../composables/adminLanguage';
import { homePath, type Choice } from '../../types/homepage';
import { jsonRequest } from '../../types/requests';
import ModelInput from '../catalog/ModelInput.vue';
import FormCheckbox from '../FormCheckbox.vue';

const props = defineProps<{
    label: string;
    choices?: Choice[];
    products?: boolean;
}>();
const selectedNames = defineModel<Record<string, string>>('selectedNames');
const values = defineModel<string[]>({ required: true });
const { t } = useAdminLanguage();
const id = useId();
const query = ref('');
const matches = ref<Choice[]>([]);
const error = ref('');
const busy = ref(false);
const local = computed(() => props.choices ?? []);
const productNames = ref<Record<string, string>>({});
const names = computed(() => ({
    ...selectedNames.value,
    ...productNames.value,
    ...Object.fromEntries(local.value.map((row) => ['@' + row.id, row.name])),
}));
const rows = computed(() =>
    props.products
        ? matches.value
        : local.value.filter((row) => row.name.toLowerCase().includes(query.value.toLowerCase())),
);
const open = ref(false);
watch(values, (keys) => {
    if (props.products)
        selectedNames.value = Object.fromEntries(
            keys.filter((key) => names.value[key]).map((key) => [key, names.value[key]]),
        );
});
watch([query, open], ([q, opened], _, cleanup) => {
    if (!props.products || !opened) return;
    const controller = new AbortController();
    busy.value = true;
    error.value = '';
    const timer = setTimeout(async () => {
        try {
            const result = await jsonRequest<Choice[]>(
                homePath + '/products?q=' + encodeURIComponent(q),
                'get',
                undefined,
                controller.signal,
            );
            if (!controller.signal.aborted) {
                matches.value = result;
                for (const row of result) productNames.value['@' + row.id] = row.name;
            }
        } catch (e) {
            if (!controller.signal.aborted) error.value = (e as Error).message;
        } finally {
            if (!controller.signal.aborted) busy.value = false;
        }
    }, 240);
    cleanup(() => {
        clearTimeout(timer);
        controller.abort();
    });
});
function move(i: number, to: number) {
    const arr = values.value.slice();
    arr.splice(to, 0, arr.splice(i, 1)[0]);
    values.value = arr;
}
</script>
<template>
    <details
        class="min-w-0 rounded-lg border border-zinc-200 p-3"
        @toggle="open = ($event.target as HTMLDetailsElement).open"
    >
        <summary class="cursor-pointer text-sm font-semibold">{{ label }} · {{ values.length }}</summary>
        <p v-if="values.some((key) => !names[key])" class="mt-2 text-sm text-amber-900">
            {{
                t(
                    'Selezione non disponibile. Rimuovi o sostituisci gli elementi mancanti.',
                    'Selection unavailable. Remove or replace missing items.',
                )
            }}
        </p>
        <div v-if="open" class="mt-3 grid min-w-0 gap-2">
            <div
                v-for="(slug, i) in values"
                :key="slug"
                class="flex items-center gap-1 rounded bg-mare-50 px-2 text-xs"
            >
                <span class="min-w-0 flex-1 wrap-anywhere" :class="{ 'text-amber-900 font-bold': !names[slug] }">{{
                    names[slug] ?? slug
                }}</span>
                <button
                    type="button"
                    class="size-8 disabled:opacity-30"
                    :disabled="i === 0"
                    :aria-label="t('Sposta su', 'Move up') + ' ' + slug"
                    @click="move(i, i - 1)"
                >
                    ↑
                </button>
                <button
                    type="button"
                    class="size-8 disabled:opacity-30"
                    :disabled="i === values.length - 1"
                    :aria-label="t('Sposta giù', 'Move down') + ' ' + slug"
                    @click="move(i, i + 1)"
                >
                    ↓
                </button>
                <button
                    type="button"
                    class="size-8"
                    :aria-label="t('Rimuovi', 'Remove') + ' ' + slug"
                    @click="values = values.filter((v) => v !== slug)"
                >
                    ×
                </button>
            </div>
            <ModelInput
                :id="id"
                v-model="query"
                type="search"
                :maxlength="120"
                :label="products ? t('Cerca per nome o codice', 'Search by name or code') : t('Cerca', 'Search')"
                :error="error"
            />
            <p v-if="busy" class="text-xs">{{ t('Ricerca in corso…', 'Searching…') }}</p>
            <p v-else-if="!rows.length" class="text-xs">{{ t('Nessun risultato', 'No results') }}</p>
            <div v-else class="grid max-h-52 gap-1 overflow-y-auto">
                <label
                    v-for="row in rows"
                    :key="row.slug"
                    class="flex cursor-pointer items-center gap-2 p-1 text-[13px] hover:bg-zinc-50"
                >
                    <FormCheckbox
                        v-model="values"
                        :value="'@' + row.id"
                        :disabled="values.length >= 24 && !values.includes('@' + row.id)"
                        class="shrink-0"
                    />
                    <span class="wrap-anywhere"
                        >{{ '– '.repeat(row.depth ?? 0) }}{{ row.model ? row.model + ' · ' : '' }}{{ row.name }}</span
                    >
                </label>
            </div>
        </div>
    </details>
</template>
