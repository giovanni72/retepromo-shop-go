<script setup lang="ts">
import { computed, ref } from 'vue';
import { useForm } from '@inertiajs/vue3';
import Button from '@/components/Button.vue';
import FormSelect from '@/components/FormSelect.vue';
import Alert from '@/components/Alert.vue';
import { useVersion } from './version';
import type { PrintEntry, PrintCombination, PrintList, ListTarget } from './customizations';
const props = defineProps<{
    code: number;
    positions: PrintEntry[];
    types: PrintEntry[];
    lists: PrintList[];
    rows: PrintCombination[];
    currency: string;
    mode: string;
}>();
const emit = defineEmits<{ create: [targets: ListTarget[]] }>();
const selected = defineModel<number[]>({ required: true });
const version = useVersion();
const creating = defineModel<boolean>('creating', { required: true });
const techniqueFilter = ref('');
const techniques = ref<number[]>([]);
const positionIDs = ref<number[]>([]);
const excluded = ref<string[]>([]);
const list = ref(0);
const source = computed(() => props.lists.find((l) => l.id === list.value));
const existing = computed(() => new Set(props.rows.map((c) => c.type_id + '-' + c.position_id)));
const pairs = computed(() =>
    props.types
        .filter((t) => techniques.value.includes(t.id))
        .flatMap((t) =>
            props.positions
                .filter((p) => positionIDs.value.includes(p.id))
                .map((p) => ({
                    key: t.id + '-' + p.id,
                    label: t.name + ' · ' + p.name,
                    type_id: t.id,
                    position_id: p.id,
                })),
        ),
);
const available = computed(() => pairs.value.filter((p) => !existing.value.has(p.key)));
const chosen = computed(() => props.rows.filter((c) => selected.value.includes(c.id)));
const targets = computed<ListTarget[]>(() =>
    creating.value
        ? available.value
              .filter((p) => !excluded.value.includes(p.key))
              .map(({ type_id, position_id }) => ({ type_id, position_id }))
        : chosen.value.map(({ id, revision }) => ({ id, revision })),
);
const batch = useForm({
    targets: [] as ListTarget[],
    list_id: 0,
    list_revision: 0,
    code_id: 0,
    action: '',
    currency: '',
    price_mode: '',
});
function reset() {
    creating.value = false;
    selected.value = [];
    techniqueFilter.value = '';
    techniques.value = [];
    positionIDs.value = [];
    excluded.value = [];
    batch.clearErrors();
}
function selectType(value: string) {
    reset();
    techniqueFilter.value = value;
    selected.value = props.rows.filter((c) => !Number(value) || c.type_id === Number(value)).map((c) => c.id);
}
async function submit(action: string) {
    if (!(await version.check())) return;
    if (
        !creating.value &&
        !window.confirm(
            action === 'detach'
                ? 'Scollegare le lavorazioni selezionate conservando i prezzi?'
                : 'Sostituire prezzi, impianti e minimo garantito di ' +
                      targets.value.length +
                      ' lavorazioni con il listino ' +
                      source.value?.code +
                      '?',
        )
    )
        return;
    Object.assign(batch, {
        action,
        code_id: props.code,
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
            <Button
                size="sm"
                @click="
                    reset();
                    creating = true;
                "
                icon="plus"
                >Aggiungi combinazioni</Button
            >
            <FormSelect
                v-if="rows.length"
                id="select-type"
                label="Seleziona per tecnica"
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
            <Button v-if="creating || selected.length" size="sm" variant="secondary" @click="reset"
                >Annulla selezione</Button
            >
        </div>
        <template v-if="creating">
            <div class="grid gap-4 sm:grid-cols-2">
                <div
                    v-for="group in [
                        { label: 'Tecniche', rows: types, values: techniques },
                        { label: 'Posizioni', rows: positions, values: positionIDs },
                    ]"
                    :key="group.label"
                    class="rounded-lg border border-zinc-200 p-3"
                >
                    <strong>{{ group.label }}</strong>
                    <div class="mt-2 max-h-52 space-y-2 overflow-auto">
                        <label v-for="row in group.rows" :key="row.id" class="flex items-center gap-2"
                            ><input
                                type="checkbox"
                                :value="row.id"
                                :checked="group.values.includes(row.id)"
                                @change="
                                    group.values.includes(row.id)
                                        ? group.values.splice(group.values.indexOf(row.id), 1)
                                        : group.values.push(row.id)
                                "
                            />{{ row.name }} {{ row.active ? '' : '(inattivo)' }}</label
                        >
                    </div>
                </div>
            </div>
            <p>{{ pairs.length - available.length }} già presenti, lasciate invariate.</p>
            <details v-if="available.length">
                <summary class="cursor-pointer">Escludi singoli incroci</summary>
                <label v-for="pair in available" :key="pair.key" class="mt-2 flex items-center gap-2"
                    ><input v-model="excluded" type="checkbox" :value="pair.key" />Escludi {{ pair.label }}</label
                >
            </details>
        </template>
        <div v-if="targets.length" class="space-y-3 rounded-lg bg-zinc-50 p-4">
            <strong>{{ targets.length }} combinazioni {{ creating ? 'da creare' : 'selezionate' }}</strong>
            <p v-if="targets.length > 500">Seleziona al massimo 500 combinazioni alla volta.</p>
            <div v-else class="flex flex-wrap items-end gap-2">
                <FormSelect
                    v-if="lists.length"
                    id="batch-list"
                    label="Listino"
                    :model-value="String(list)"
                    :options="[
                        { value: '0', label: 'Scegli listino' },
                        ...lists.map((l) => ({ value: String(l.id), label: l.code + ' · ' + l.name })),
                    ]"
                    @update:model-value="list = Number($event)"
                />
                <Button v-if="source" size="sm" @click="submit('link')">{{
                    creating ? 'Crea e collega' : 'Assegna listino'
                }}</Button>
                <Button v-if="source" size="sm" variant="secondary" @click="submit('copy')">{{
                    creating ? 'Crea con copia indipendente' : 'Copia prezzi'
                }}</Button>
                <Button
                    v-if="!creating && chosen.every((c) => c.list_id)"
                    size="sm"
                    variant="secondary"
                    @click="submit('detach')"
                    >Scollega listino</Button
                >
                <Button size="sm" variant="secondary" @click="emit('create', targets)"
                    >Crea e assegna nuovo listino</Button
                >
            </div>
        </div>
        <Alert v-if="Object.keys(batch.errors).length" tone="error">{{ Object.values(batch.errors).join(' ') }}</Alert>
    </fieldset>
</template>
