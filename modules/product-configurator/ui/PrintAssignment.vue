<script setup lang="ts">
import { computed, watch } from 'vue';
import FormCheckbox from '@/components/FormCheckbox.vue';
import FormSelect from '@/components/FormSelect.vue';
import ModelInput from '@/components/catalog/ModelInput.vue';
import type { PrintAssignment, PrintCatalog } from '@/types/printAssignment';

const props = defineProps<{ catalog: PrintCatalog; selection: PrintAssignment | null; disabled: boolean }>();
const emit = defineEmits<{ change: [value: PrintAssignment] }>();
const current = computed(() => props.selection ?? props.catalog.assignment);
const options = computed(() => [
    { value: '0', label: 'Nessun codice stampa' },
    ...(props.catalog.codes ?? []).map((c) => ({
        value: String(c.id),
        label: c.code + ' · ' + c.name + (c.active ? '' : ' (inattivo)'),
    })),
]);
const choices = computed(() =>
    (props.catalog.choices ?? []).filter((choice) => choice.code_id === current.value.code_id),
);
const groups = computed(() => {
    const positions = new Map<number, { name: string; choices: PrintCatalog['choices'] }>();
    for (const choice of choices.value) {
        const group = positions.get(choice.position_id) ?? {
            name: choice.position,
            choices: [] as PrintCatalog['choices'],
        };
        group.choices.push(choice);
        positions.set(choice.position_id, group);
    }
    return positions;
});
const excluded = computed(() => new Set(current.value.excluded));
const visibleExcluded = computed(() => choices.value.filter((choice) => excluded.value.has(choice.id)));
function restoreVisible() {
    const next = new Set(excluded.value);
    for (const choice of visibleExcluded.value) next.delete(choice.id);
    emit('change', { ...current.value, excluded: [...next] });
}

const drafts = new Map<number, PrintAssignment>();
watch(
    () => props.catalog.assignment,
    () => drafts.clear(),
);
function select(code: number) {
    drafts.set(current.value.code_id, current.value);
    const saved = props.catalog.assignment;
    const initial = code === saved.code_id ? saved : { code_id: code, minimum: saved.minimum, excluded: [] };
    emit('change', drafts.get(code) ?? initial);
}
function toggle(id: number, enabled: boolean) {
    const next = new Set(excluded.value);
    if (enabled) next.delete(id);
    else next.add(id);
    emit('change', { ...current.value, excluded: [...next] });
}
</script>
<template>
    <fieldset class="grid min-w-0 gap-4 border-t border-zinc-200 pt-4" :disabled="disabled">
        <legend class="sr-only">Personalizzazioni di stampa</legend>
        <div class="grid gap-4 sm:grid-cols-2">
            <FormSelect
                id="product-print-code"
                label="Codice stampa"
                :model-value="String(current.code_id)"
                :options="options"
                @update:model-value="select(Number($event))"
            />
            <ModelInput
                v-if="current.code_id"
                id="product-print-minimum"
                label="Quantità minima per personalizzare"
                type="number"
                min="1"
                max="999999"
                required
                :model-value="current.minimum"
                @update:model-value="emit('change', { ...current, minimum: $event })"
            />
        </div>
        <p
            v-if="catalog.assignment.code_id !== current.code_id && catalog.assignment.excluded?.length"
            class="text-sm text-amber-800"
        >
            Al salvataggio verranno rimosse le esclusioni del codice precedente.
        </p>
        <template v-if="current.code_id">
            <div class="flex flex-wrap items-center justify-between gap-2">
                <h3 class="font-semibold">Posizioni e tecniche di stampa</h3>
                <button
                    v-if="visibleExcluded.length"
                    type="button"
                    class="text-sm font-semibold text-brand-800 underline"
                    @click="restoreVisible"
                >
                    Ripristina tutte ({{ visibleExcluded.length }})
                </button>
            </div>
            <template v-if="groups.size">
                <p class="text-sm text-zinc-600">
                    Togli la spunta per escludere una tecnica solo da questo prodotto. I prezzi di stampa seguono il
                    listino del codice selezionato.
                </p>
                <div class="grid gap-3 sm:grid-cols-2">
                    <section v-for="[id, group] in groups" :key="id" class="rounded-lg border border-zinc-200 p-3">
                        <h4 class="mb-2 flex justify-between gap-2 font-semibold">
                            {{ group.name }}
                            <span class="text-sm font-normal text-zinc-600"
                                >{{ group.choices.filter((c) => !excluded.has(c.id)).length }} /
                                {{ group.choices.length }}</span
                            >
                        </h4>
                        <label
                            v-for="choice in group.choices"
                            :key="choice.id"
                            class="flex items-center gap-2 py-1 text-sm"
                        >
                            <FormCheckbox
                                :model-value="!excluded.has(choice.id)"
                                @update:model-value="toggle(choice.id, $event === true)"
                            /><span
                                >{{ choice.technique
                                }}<span v-if="choice.missing_prices" class="block text-xs text-amber-800"
                                    >Listino incompleto · non disponibile in vetrina</span
                                ></span
                            >
                        </label>
                    </section>
                </div>
            </template>
            <p v-else class="text-sm text-zinc-600">Nessuna combinazione attiva per questo codice.</p>
            <a
                :href="'/admin/catalog/customizations/matrix?code=' + current.code_id"
                target="_blank"
                rel="noopener"
                class="w-fit text-sm font-semibold text-brand-800 underline"
                >Apri listino in una nuova scheda</a
            >
        </template>
    </fieldset>
</template>
