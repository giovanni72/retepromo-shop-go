<script setup lang="ts">
import { computed, ref } from 'vue';
import Button from '@/components/Button.vue';
import { adjustRates, copySetup, pasteRates, type Rate } from './printRates';
const rows = defineModel<Rate[]>({ required: true });
defineProps<{ ranges: Map<number, string> }>();
const mode = ref('');
const input = ref('');
function toggle(tool: string) {
    mode.value = mode.value === tool ? '' : tool;
    input.value = tool === 'setup' ? (rows.value.find((r) => r.setup)?.setup ?? '') : '';
}
const preview = computed(() => {
    if (!input.value.trim()) return { rates: [], error: '' };
    try {
        const fn = mode.value === 'paste' ? pasteRates : mode.value === 'setup' ? copySetup : adjustRates;
        return { rates: fn(rows.value, input.value), error: '' };
    } catch (error) {
        return { rates: [], error: (error as Error).message };
    }
});
function apply() {
    rows.value = preview.value.rates;
    toggle('');
}
</script>
<template>
    <div class="mb-3 space-y-3 rounded-lg bg-zinc-50 p-3 text-sm">
        <div class="flex flex-wrap gap-2">
            <Button
                v-for="tool in [
                    { id: 'paste', label: 'Incolla da Excel' },
                    { id: 'setup', label: 'Copia impianto' },
                    { id: 'percent', label: 'Variazione %' },
                ]"
                :key="tool.id"
                :variant="mode === tool.id ? 'primary' : 'secondary'"
                size="sm"
                @click="toggle(tool.id)"
                >{{ tool.label }}</Button
            >
        </div>
        <template v-if="mode">
            <label v-if="mode === 'paste'" class="block"
                >Incolla prezzo per pezzo e, facoltativamente, impianto. Parti dal primo scaglione e includi gli
                inattivi nell’ordine mostrato. Una sola colonna conserva gli impianti.
                <textarea v-model="input" class="form-field mt-2" rows="4" placeholder="0,85&#9;25,00"></textarea>
            </label>
            <label v-else class="block"
                >{{
                    mode === 'setup'
                        ? 'Impianto per tutti gli scaglioni con prezzo'
                        : 'Variazione dei soli prezzi per pezzo (es. −5 o +10)'
                }}
                <input
                    v-model="input"
                    class="form-field mt-2 max-w-36"
                    inputmode="text"
                    :placeholder="mode === 'setup' ? '25,00' : '-5'"
            /></label>
            <p v-if="preview.error" role="alert" class="text-red-700">{{ preview.error }}</p>
            <template v-if="preview.rates.length">
                <div class="max-h-52 overflow-auto">
                    <table class="w-full text-left text-xs tabular-nums">
                        <thead>
                            <tr>
                                <th>Quantità</th>
                                <th>Prezzo per pezzo</th>
                                <th>Impianto</th>
                            </tr>
                        </thead>
                        <tbody>
                            <tr v-for="(row, i) in preview.rates" :key="row.tier_id">
                                <td>{{ ranges.get(row.tier_id) }}</td>
                                <td>{{ rows[i].unit || '—' }} → {{ row.unit || '—' }}</td>
                                <td>{{ rows[i].setup || '—' }} → {{ row.setup || '—' }}</td>
                            </tr>
                        </tbody>
                    </table>
                </div>
                <Button size="sm" @click="apply">Applica al modulo</Button>
            </template>
            <Button size="sm" variant="secondary" @click="toggle('')">Annulla</Button>
        </template>
    </div>
</template>
