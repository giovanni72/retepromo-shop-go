<script setup lang="ts">
import { useInterfaceLanguage } from '../../../resources/js/composables/interfaceLanguage';
import messagesIT from '../../../resources/translations/ui/configurator.json';

import { computed, ref } from 'vue';
import { useForm } from '@inertiajs/vue3';
import Button from '@/components/Button.vue';
import FormSelect from '@/components/FormSelect.vue';
import Alert from '@/components/Alert.vue';
import { useVersion } from './version';
import type { PrintEntry, PrintCombination, PrintList, ListTarget } from './customizations';
import { lostCombinations, lossWarning } from './customizations';

const tr = useInterfaceLanguage(messagesIT, 'configurator');
const props = defineProps<{
    tiers: PrintEntry[];
    tierVersion: string;
    availableIds: number[];
    code: number;
    types: PrintEntry[];
    lists: PrintList[];
    rows: PrintCombination[];
    currency: string;
    mode: string;
}>();
const emit = defineEmits<{ create: [targets: ListTarget[]] }>();
const selected = defineModel<number[]>({ required: true });
const version = useVersion();
const techniqueFilter = ref('');
const list = ref(0);
const source = computed(() => props.lists.find((l) => l.id === list.value));
const chosen = computed(() => props.rows.filter((c) => selected.value.includes(c.id)));
const targets = computed<ListTarget[]>(() => chosen.value.map(({ id, revision }) => ({ id, revision })));
const batch = useForm({
    tier_version: '',
    confirmed_loss: 0,
    targets: [] as ListTarget[],
    list_id: 0,
    list_revision: 0,
    code_id: 0,
    action: '',
    currency: '',
    price_mode: '',
});
function reset() {
    selected.value = [];
    techniqueFilter.value = '';
    batch.clearErrors();
}
function selectType(value: string) {
    reset();
    techniqueFilter.value = value;
    selected.value = props.rows.filter((c) => !Number(value) || c.type_id === Number(value)).map((c) => c.id);
}
async function submit(action: string) {
    if (!(await version.check())) return;
    const loss =
        source.value && action !== 'detach'
            ? lostCombinations(props.tiers, source.value.prices, props.availableIds, targets.value)
            : 0;
    if (
        !window.confirm(
            action === 'detach'
                ? 'Scollegare le lavorazioni selezionate conservando i prezzi?'
                : 'Sostituire prezzi, impianti e minimo garantito di ' +
                      targets.value.length +
                      ' lavorazioni con il listino ' +
                      source.value?.code +
                      '?' +
                      lossWarning(loss),
        )
    )
        return;
    Object.assign(batch, {
        action,
        code_id: props.code,
        tier_version: props.tierVersion,
        confirmed_loss: loss,
        list_id: list.value,
        list_revision: source.value?.revision ?? 0,
        targets: targets.value,
        currency: props.currency,
        price_mode: props.mode,
    });
    batch.post('/admin/catalog/customizations/assignments', {
        headers: version.headers,
        preserveScroll: true,
        onSuccess: reset,
    });
}
</script>
<template>
    <fieldset class="space-y-4 border-b border-zinc-100 p-5 text-sm" :disabled="batch.processing">
        <div class="flex flex-wrap items-end gap-3">
            <FormSelect
                v-if="rows.length"
                id="select-type"
                :label="tr('Select by technique')"
                :model-value="techniqueFilter"
                :options="[
                    { value: '', label: 'Scegli tecnica', disabled: true },
                    { value: '0', label: 'Tutte le lavorazioni' },
                    ...types
                        .filter((t) => rows.some((r) => r.type_id === t.id))
                        .map((t) => ({ value: String(t.id), label: t.name })),
                ]"
                @update:model-value="selectType(String($event))"
            />
            <Button v-if="selected.length" size="sm" variant="secondary" @click="reset">{{
                tr('Cancel selection')
            }}</Button>
        </div>
        <div v-if="targets.length" class="space-y-3 rounded-lg bg-zinc-50 p-4">
            <strong>{{ targets.length }} {{ tr('selected combinations') }}</strong>
            <p v-if="targets.length > 500">{{ tr('Select at most 500 combinations at a time.') }}</p>
            <div v-else class="flex flex-wrap items-end gap-2">
                <FormSelect
                    v-if="lists.length"
                    id="batch-list"
                    :label="tr('Price list')"
                    :model-value="String(list)"
                    :options="[
                        { value: '0', label: 'Scegli listino' },
                        ...lists.map((l) => ({ value: String(l.id), label: l.code + ' · ' + l.name })),
                    ]"
                    @update:model-value="list = Number($event)"
                />
                <Button v-if="source" size="sm" @click="submit('link')">{{ tr('Assign list') }}</Button>
                <Button v-if="source" size="sm" variant="secondary" @click="submit('copy')">{{
                    tr('Copy prices')
                }}</Button>
                <Button v-if="chosen.every((c) => c.list_id)" size="sm" variant="secondary" @click="submit('detach')">{{
                    tr('Disconnect list')
                }}</Button>
                <Button size="sm" variant="secondary" @click="emit('create', targets)">{{
                    tr('Create and assign new list')
                }}</Button>
            </div>
        </div>
        <Alert v-if="Object.keys(batch.errors).length" tone="error">{{ Object.values(batch.errors).join(' ') }}</Alert>
    </fieldset>
</template>
