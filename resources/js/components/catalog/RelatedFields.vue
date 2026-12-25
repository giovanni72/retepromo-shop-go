<script setup lang="ts">
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';

import { computed, onBeforeUnmount, ref } from 'vue';

import Button from '../Button.vue';
import Card from '../Card.vue';
import FormSelect from '../FormSelect.vue';
import ModelInput from './ModelInput.vue';
import type { ProductChoice } from '../../types/catalog';

const tr = useInterfaceLanguage(messagesIT);
const props = defineProps<{
    productId: number;
    native?: boolean;
    initialSearch?: string;
    initialCandidates?: ProductChoice[];
    modeError?: string;
    linksError?: string;
}>();
const selected = defineModel<ProductChoice[]>({ required: true });
const mode = defineModel<string>('mode', { required: true });
const search = ref(props.initialSearch ?? '');
const candidates = ref<ProductChoice[]>(props.initialCandidates ?? []);
const available = computed(() =>
    candidates.value.filter((candidate) => !selected.value.some((entry) => entry.id === candidate.id)),
);
const status = ref('');
const loading = ref(false);
const searched = ref(!!props.initialCandidates);
let request: AbortController | undefined;
const options = [
    { value: 'none', label: tr('Inactive [2]') },
    { value: 'category', label: tr('Almeno una categoria in comune', 'At least one shared category') },
    { value: 'brand', label: tr('Same brand') },
    {
        value: 'either',
        label: tr('Una categoria in comune o lo stesso marchio', 'A shared category or the same brand'),
    },
];
onBeforeUnmount(() => request?.abort());

async function find() {
    request?.abort();
    searched.value = false;
    candidates.value = [];
    status.value = '';
    if (!search.value.trim()) {
        loading.value = false;
        return;
    }
    const controller = new AbortController();
    request = controller;
    loading.value = true;
    const params = new URLSearchParams({ q: search.value, product_id: String(props.productId) });
    try {
        const response = await fetch('/admin/catalog/products/related-candidates?' + params, {
            signal: controller.signal,
            headers: { Accept: 'application/json' },
        });
        if (!response.ok) throw new Error();
        const results = (await response.json()) as ProductChoice[];
        if (!controller.signal.aborted) {
            candidates.value = results;
            searched.value = true;
        }
    } catch {
        if (!controller.signal.aborted)
            status.value = tr('La ricerca non è disponibile. Riprova.', 'Search is unavailable. Try again.');
    } finally {
        if (!controller.signal.aborted) loading.value = false;
    }
}
function move(index: number, direction: number) {
    const [item] = selected.value.splice(index, 1);
    if (item) selected.value.splice(index + direction, 0, item);
}
</script>

<template>
    <Card :title="tr('Related products')">
        <FormSelect
            id="related-mode"
            name="related_mode"
            v-model="mode"
            :label="tr('Automatic Tips')"
            :options="options"
            :hint="tr('They apply when the product has no manual links.')"
            :error="modeError"
        />
        <p v-if="linksError" role="alert" tabindex="-1" data-panel-error class="text-sm text-red-700">
            {{ linksError }}
        </p>
        <ol v-if="selected.length" class="divide-y divide-zinc-100">
            <li
                v-for="(item, index) in selected"
                :key="item.id"
                class="flex flex-wrap items-center justify-between gap-2 py-2 text-sm"
            >
                <input type="hidden" name="related_ids[]" :value="item.id" />
                <span>{{ item.name }} · {{ item.model }}</span>
                <div class="flex flex-wrap gap-2">
                    <Button
                        size="sm"
                        variant="sabbia"
                        :disabled="index === 0"
                        :aria-label="tr('Sposta prima', 'Move before') + ' ' + item.name"
                        :type="native ? 'submit' : 'button'"
                        name="editor_action"
                        :value="'related-before:' + index"
                        formnovalidate
                        @click="!native && move(index, -1)"
                        >{{ tr('First') }}</Button
                    >
                    <Button
                        size="sm"
                        variant="sabbia"
                        :disabled="index === selected.length - 1"
                        :aria-label="tr('Sposta dopo', 'Move after') + ' ' + item.name"
                        :type="native ? 'submit' : 'button'"
                        name="editor_action"
                        :value="'related-after:' + index"
                        formnovalidate
                        @click="!native && move(index, 1)"
                        >{{ tr('After') }}</Button
                    >
                    <Button
                        size="sm"
                        variant="sabbia"
                        :type="native ? 'submit' : 'button'"
                        name="editor_action"
                        :value="'related-remove:' + index"
                        formnovalidate
                        @click="!native && selected.splice(index, 1)"
                        >{{ tr('Remove') }}</Button
                    >
                </div>
            </li>
        </ol>
        <div class="flex flex-wrap items-end gap-2">
            <ModelInput
                id="related-search"
                name="related_search"
                v-model="search"
                :label="tr('Search by name or code')"
                type="search"
                maxlength="120"
                @keydown.enter.prevent="find"
            />
            <Button
                variant="sabbia"
                :type="native ? 'submit' : 'button'"
                name="editor_action"
                value="related-search"
                formnovalidate
                :disabled="loading || (!native && !search.trim()) || selected.length >= 12"
                @click="!native && find()"
                >{{ tr('Search') }}</Button
            >
        </div>
        <p v-if="status" role="alert" class="text-sm text-red-700">{{ status }}</p>
        <p v-if="searched && !available.length" role="status" class="text-sm text-zinc-600">
            {{ tr('No product to add.') }}
        </p>
        <ul v-if="available.length" class="divide-y divide-zinc-100" :aria-label="tr('Results')">
            <li
                v-for="item in available"
                :key="item.id"
                class="flex flex-wrap items-center justify-between gap-2 py-2 text-sm"
            >
                <span>{{ item.name }} · {{ item.model }}</span>
                <Button
                    size="sm"
                    variant="sabbia"
                    :type="native ? 'submit' : 'button'"
                    name="editor_action"
                    :value="'related-add:' + item.id"
                    formnovalidate
                    :disabled="selected.length >= 12"
                    @click="!native && selected.push(item)"
                    >{{ tr('Add') }}</Button
                >
            </li>
        </ul>
    </Card>
</template>
