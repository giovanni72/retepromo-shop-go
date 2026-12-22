<script setup lang="ts">
import { useInterfaceLanguage } from '../../../resources/js/composables/interfaceLanguage';
import messagesIT from '../../../resources/translations/ui/configurator.json';

import { computed, ref } from 'vue';
import { useForm } from '@inertiajs/vue3';
import { useVersion } from './version';
import type { DuplicateGroup, ListMatch } from './customizations';
import Button from '@/components/Button.vue';
import Alert from '@/components/Alert.vue';
import FormSelect from '@/components/FormSelect.vue';
import ModelInput from '@/components/catalog/ModelInput.vue';

const tr = useInterfaceLanguage(messagesIT, 'configurator');
const props = defineProps<{ group: DuplicateGroup; ranges: Map<number, string>; currency: string; mode: string }>();
const version = useVersion();
const selected = ref<number[]>([]);
const listID = ref(0);
const list = computed(() => props.group.lists.find((l) => l.id === listID.value));
const form = useForm({
    rows: [] as ListMatch[],
    list: null as ListMatch | null,
    code: '',
    name: '',
    currency: '',
    price_mode: '',
});
async function merge() {
    if (
        !(await version.check()) ||
        !window.confirm(
            'Collegare ' +
                selected.value.length +
                ' lavorazioni a ' +
                (list.value?.label || form.code) +
                '? Le future modifiche saranno condivise.',
        )
    )
        return;
    form.rows = props.group.rows.filter((r) => selected.value.includes(r.id));
    form.list = list.value ?? null;
    form.currency = props.currency;
    form.price_mode = props.mode;
    form.post('/admin/catalog/customizations/merges', {
        headers: version.headers,
        onSuccess: () => {
            form.reset();
            selected.value = [];
            listID.value = 0;
        },
    });
}
</script>
<template>
    <details class="mt-3 rounded-lg border border-zinc-200 bg-white p-3 text-sm">
        <summary class="cursor-pointer">
            {{ group.rows.length }} {{ tr('independent work ·') }} {{ group.lists.length }}
            {{ tr('compatible lists ·') }}
            {{ group.rows[0].label }}
        </summary>
        <form class="mt-3 space-y-3" @submit.prevent="merge">
            <p>
                {{ tr('Price / setup fee in') }} {{ currency }} {{ tr('· Guaranteed minimum') }}
                {{ (group.guaranteed_cents / 100).toFixed(2) }} {{ tr('below') }} {{ group.guaranteed_quantity }}
                {{ tr('pieces') }}
            </p>
            <div class="flex flex-wrap gap-2 text-xs">
                <span v-for="r in group.prices" :key="r.tier_id" class="rounded bg-zinc-50 p-2"
                    >{{ ranges.get(r.tier_id) }} · {{ (r.unit_cents / 100).toFixed(2) }} /
                    {{ (r.setup_cents / 100).toFixed(2) }}</span
                >
            </div>
            <Button
                variant="secondary"
                size="sm"
                @click="selected = selected.length === group.rows.length ? [] : group.rows.map((r) => r.id)"
                >{{ selected.length === group.rows.length ? tr('Unchecked') : tr('Select all') }}</Button
            >
            <label v-for="row in group.rows" :key="row.id" class="flex items-center gap-2"
                ><input v-model="selected" type="checkbox" :value="row.id" />{{ row.label }}</label
            >
            <FormSelect
                v-if="group.lists.length"
                :id="'merge-' + group.rows[0].id"
                :label="tr('Destination')"
                :model-value="String(listID)"
                :options="[
                    { value: '0', label: 'Nuovo listino' },
                    ...group.lists.map((l) => ({ value: String(l.id), label: l.label })),
                ]"
                @update:model-value="listID = Number($event)"
            />
            <div v-if="!list" class="grid gap-3 sm:grid-cols-2">
                <ModelInput
                    :id="'merge-code-' + group.rows[0].id"
                    v-model="form.code"
                    :label="tr('New list code')"
                    required
                    maxlength="64"
                />
                <ModelInput
                    :id="'merge-name-' + group.rows[0].id"
                    v-model="form.name"
                    :label="tr('Description')"
                    required
                    maxlength="120"
                />
            </div>
            <Alert v-if="Object.keys(form.errors).length" tone="error">{{
                Object.values(form.errors).join(' ')
            }}</Alert>
            <Button size="sm" type="submit" :disabled="form.processing || selected.length < (list ? 1 : 2)"
                >{{ tr('Selecting range (') }}{{ selected.length }})</Button
            >
        </form>
    </details>
</template>
