<script setup lang="ts">
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import messagesIT from '../../../../translations/ui/adminCatalog.json';

import Alert from '../../../components/Alert.vue';
import { Head, Link, router, useForm } from '@inertiajs/vue3';
import PageHeader from '../../../components/PageHeader.vue';
import { computed, nextTick, ref, watch } from 'vue';

import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import CatalogPager from '../../../components/catalog/CatalogPager.vue';
import ModelInput from '../../../components/catalog/ModelInput.vue';
import FormSelect from '../../../components/FormSelect.vue';
import { useAdminPermissions } from '../../../composables/adminPermissions';
import type { OptionValue, Page } from '../../../types/catalog';

const tr = useInterfaceLanguage(messagesIT);
type Value = OptionValue & { name_en: string; in_use: boolean };
type Option = { id: number; name: string; name_en: string; kind: 'list' | 'color'; sort_order: number };
const props = defineProps<{ option: Option; values: Page<Value>; search: string; nextOrder: number; inUse: boolean }>();
const can = useAdminPermissions();
const base = '/admin/catalog/options';
const path = computed(() => `${base}/${props.option.id}`);
const form = useForm({
    name: props.option.name,
    name_en: props.option.name_en,
    kind: props.option.kind,
    sort_order: props.option.sort_order as number | null,
});
const kinds = [
    { value: 'list', label: tr('List') },
    { value: 'color', label: tr('Color with balls') },
];
const valueForm = useForm({ value_name: '', value_name_en: '', value_sort_order: props.nextOrder as number | null });
const removal = useForm({ confirm: true });
const removing = ref('');
const search = ref(props.search);
const editing = ref<Value>();

watch(
    () => props.search,
    (value) => {
        search.value = value;
    },
);
watch(
    () => props.nextOrder,
    (order) => {
        if (!editing.value && !valueForm.value_name && !valueForm.value_name_en) valueForm.value_sort_order = order;
    },
);

function contextQuery() {
    const query = new URLSearchParams();
    if (props.search) query.set('q', props.search);
    if (props.values.current_page > 1) query.set('page', String(props.values.current_page));
    return query.size ? '?' + query.toString() : '';
}

function findValues() {
    const query = search.value.trim();
    router.get(path.value, query ? { q: query } : {}, { preserveScroll: true });
}

function saveOption() {
    form.put(path.value + contextQuery(), {
        preserveScroll: true,
        onSuccess: () =>
            form
                .defaults({
                    name: props.option.name,
                    name_en: props.option.name_en,
                    kind: props.option.kind,
                    sort_order: props.option.sort_order,
                })
                .reset(),
    });
}

function editValue(value?: Value) {
    editing.value = value;
    valueForm.clearErrors();
    valueForm.value_name = value?.name ?? '';
    valueForm.value_name_en = value?.name_en ?? '';
    valueForm.value_sort_order = value?.sort_order ?? props.nextOrder;
    if (value) void nextTick(() => document.getElementById('value-name')?.focus());
}

function saveValue() {
    const valuesPath = path.value + '/values';
    const options = { preserveScroll: true, onSuccess: () => editValue() };
    if (editing.value) valueForm.put(`${valuesPath}/${editing.value.id}` + contextQuery(), options);
    else valueForm.post(valuesPath + contextQuery(), options);
}

function remove(value?: Value) {
    const name = value?.name ?? props.option.name;
    const message = value
        ? tr('Delete the value «:name»?', { name })
        : tr('Delete the option «:name» and all its values?', { name });
    if (!window.confirm(message)) return;
    removing.value = name;
    removal.clearErrors();
    const target = value ? `${path.value}/values/${value.id}` + contextQuery() : path.value;
    removal.delete(target, {
        preserveScroll: true,
        onSuccess: () => {
            if (value?.id === editing.value?.id) editValue();
        },
    });
}
</script>

<template>
    <Head :title="option.name" />
    <PageHeader :title="option.name" :back-href="base" :back-label="tr('Opzioni prodotto', 'Product options')" />
    <Card :title="tr('Reusable option')" icon="box">
        <form
            class="grid items-start gap-3 md:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_12rem_8rem]"
            @submit.prevent="saveOption"
        >
            <ModelInput
                v-model="form.name"
                id="option-name"
                :label="tr('Name')"
                maxlength="80"
                :readonly="!can('products.write')"
                :error="form.errors.name"
                required
            />
            <ModelInput
                v-model="form.name_en"
                id="option-name-en"
                :label="tr('Name in English')"
                lang="en"
                maxlength="80"
                :readonly="!can('products.write')"
                :error="form.errors.name_en"
            />
            <FormSelect
                v-model="form.kind"
                id="option-kind"
                :label="tr('Type')"
                :options="kinds"
                :disabled="!can('products.write')"
                :error="form.errors.kind"
            />
            <ModelInput
                v-model="form.sort_order"
                id="option-order"
                :label="tr('Position')"
                type="number"
                min="0"
                max="9999"
                :readonly="!can('products.write')"
                :error="form.errors.sort_order"
                required
            />
            <div v-if="can('products.write')" class="flex flex-wrap items-center gap-3 md:col-span-4">
                <Button type="submit" :disabled="form.processing">{{ tr('Save option') }}</Button>
                <Button v-if="!inUse" type="button" variant="danger" :disabled="removal.processing" @click="remove()">
                    {{ tr('Delete option') }}
                </Button>
                <span v-else class="text-sm text-zinc-600">{{ tr('Option assigned to products') }}</span>
            </div>
        </form>
        <p class="text-sm text-zinc-600">
            {{ tr('In the store are shown first the options with the lowest number.') }}
        </p>
        <p v-if="option.kind === 'color'" class="text-sm text-zinc-600">
            {{ tr('The values of this option appear as balls.') }}
            <Link href="/admin/catalog/colors" class="font-semibold text-mare-800 hover:underline">{{
                tr('Manage general colors and brands')
            }}</Link>
        </p>
        <Alert v-if="removal.errors.confirm" tone="error"> {{ removing }} · {{ removal.errors.confirm }} </Alert>
    </Card>
    <div class="grid items-start gap-4 lg:grid-cols-[minmax(0,2fr)_minmax(17rem,1fr)]">
        <Card :title="tr('Values of the option')" icon="layers">
            <form role="search" class="flex flex-wrap items-end gap-3" @submit.prevent="findValues">
                <ModelInput
                    v-model="search"
                    id="value-search"
                    :label="tr('Search in English or Italian')"
                    type="search"
                    maxlength="80"
                />
                <Button type="submit" variant="secondary">{{ tr('Search') }}</Button>
                <Link
                    v-if="props.search"
                    :href="path"
                    preserve-scroll
                    class="py-2 text-sm font-semibold text-mare-800 hover:underline"
                >
                    {{ tr('Azzera research') }}
                </Link>
            </form>
            <p v-if="!values.data.length" class="text-sm text-zinc-600">
                {{ props.search ? tr('No value corresponds to the search.') : tr('No value yet entered.') }}
            </p>
            <ul v-else class="divide-y divide-zinc-100">
                <li
                    v-for="value in values.data"
                    :key="value.id"
                    class="flex flex-wrap items-center justify-between gap-3 py-3"
                    :class="{ 'bg-zinc-50': editing?.id === value.id }"
                >
                    <div class="flex min-w-0 flex-1 items-baseline gap-3">
                        <span
                            class="min-w-7 text-right text-sm tabular-nums text-zinc-600"
                            :aria-label="tr('Posizione', 'Sort position') + ' ' + value.sort_order"
                        >
                            {{ value.sort_order }}
                        </span>
                        <div class="min-w-0">
                            <p class="break-words font-semibold">{{ value.name }}</p>
                            <p v-if="value.name_en" class="break-words text-sm text-zinc-600" lang="en">
                                {{ value.name_en }}
                            </p>
                        </div>
                    </div>
                    <div v-if="can('products.write')" class="flex items-center gap-2">
                        <Button
                            type="button"
                            size="sm"
                            variant="secondary"
                            :aria-label="tr('Modifica', 'Edit') + ' ' + value.name"
                            @click="editValue(value)"
                        >
                            {{ tr('Edit') }}
                        </Button>
                        <Button
                            v-if="!value.in_use"
                            type="button"
                            variant="danger-text"
                            :disabled="removal.processing"
                            :aria-label="tr('Elimina', 'Delete') + ' ' + value.name"
                            @click="remove(value)"
                        >
                            {{ tr('Delete') }}
                        </Button>
                        <span v-else class="text-sm text-zinc-600">{{ tr('In use') }}</span>
                    </div>
                </li>
            </ul>
            <CatalogPager :page="values" :label="tr('Pages of values')" />
        </Card>
        <Card v-if="can('products.write')" :title="editing ? tr('Change value') : tr('New value')" icon="layers">
            <form class="grid gap-3" @submit.prevent="saveValue">
                <ModelInput
                    v-model="valueForm.value_name"
                    id="value-name"
                    :label="tr('Value')"
                    maxlength="80"
                    :error="valueForm.errors.value_name"
                    required
                />
                <ModelInput
                    v-model="valueForm.value_name_en"
                    id="value-name-en"
                    :label="tr('Value in English')"
                    lang="en"
                    maxlength="80"
                    :error="valueForm.errors.value_name_en"
                />
                <ModelInput
                    v-model="valueForm.value_sort_order"
                    id="value-order"
                    :label="tr('Position')"
                    type="number"
                    min="0"
                    max="9999"
                    :error="valueForm.errors.value_sort_order"
                    required
                />
                <div class="flex flex-wrap gap-2">
                    <Button type="submit" :disabled="valueForm.processing">{{
                        editing ? tr('Save value') : tr('Add value')
                    }}</Button>
                    <Button v-if="editing" type="button" variant="secondary" @click="editValue()">{{
                        tr('Cancel')
                    }}</Button>
                </div>
            </form>
        </Card>
    </div>
</template>
