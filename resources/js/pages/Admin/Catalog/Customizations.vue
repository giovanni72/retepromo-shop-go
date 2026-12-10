<script setup lang="ts">
import { Head, Link, router, setLayoutProps, useForm } from '@inertiajs/vue3';
import { computed, ref } from 'vue';
import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import PrintDirectory from '../../../components/catalog/PrintDirectory.vue';
import { useAdminPermissions } from '../../../composables/adminPermissions';
import type { Directory, PrintCombination, PrintEntry, PrintPrice } from '../../../types/customizations';
const props = defineProps<{
    section: string;
    types: PrintEntry[];
    positions: PrintEntry[];
    codes: PrintEntry[];
    tiers: PrintEntry[];
    selectedCode: number;
    combinations: PrintCombination[];
    prices: PrintPrice[];
    currency: string;
    priceMode: string;
}>();
setLayoutProps({ title: 'Personalizzazioni' });
const base = '/admin/catalog/customizations';
const tabs = {
    matrix: 'Listini',
    types: 'Tecniche',
    positions: 'Posizioni',
    codes: 'Codici stampa',
    tiers: 'Scaglioni',
};
const dir = computed(() =>
    Object.hasOwn(tabs, props.section) && props.section !== 'matrix' ? (props.section as Directory) : null,
);
const can = useAdminPermissions();
const editing = ref<number | null>(null);
const amount = (cents: number) => (cents / 100).toFixed(2);
const ratesByCombination = computed(() => {
    const grouped = new Map<number, Map<number, PrintPrice>>();
    for (const price of props.prices) {
        const rates = grouped.get(price.combination_id) ?? new Map<number, PrintPrice>();
        rates.set(price.tier_id, price);
        grouped.set(price.combination_id, rates);
    }
    return grouped;
});
const activeTiers = computed(() => props.tiers.filter((t) => t.active));
function complete(c: PrintCombination) {
    return activeTiers.value.every((t) => ratesByCombination.value.get(c.id)?.has(t.id));
}
const form = useForm({
    code_id: 0,
    type_id: 0,
    position_id: 0,
    revision: 0,
    active: true,
    guaranteed_quantity: 0,
    guaranteed: '',
    rates: [] as { tier_id: number; unit: string; setup: string }[],
    currency: props.currency,
    price_mode: props.priceMode,
});
function edit(c?: PrintCombination) {
    form.reset();
    form.clearErrors();
    editing.value = c?.id ?? 0;
    form.code_id = props.selectedCode;
    form.type_id = c?.type_id ?? 0;
    form.position_id = c?.position_id ?? 0;
    form.revision = c?.revision ?? 0;
    form.active = c?.active ?? true;
    form.guaranteed = c?.guaranteed_cents ? amount(c.guaranteed_cents) : '';
    form.guaranteed_quantity = c?.guaranteed_quantity ?? 0;
    form.rates = props.tiers.map((t) => {
        const p = ratesByCombination.value.get(c?.id ?? 0)?.get(t.id);
        return {
            tier_id: t.id,
            unit: p ? amount(p.unit_cents) : '',
            setup: p?.setup_cents ? amount(p.setup_cents) : '',
        };
    });
}
function save() {
    const options = {
        preserveScroll: true,
        onSuccess: () => {
            editing.value = null;
        },
    };
    if (editing.value) form.put(base + '/combinations/' + editing.value, options);
    else form.post(base + '/combinations', options);
}
</script>
<template>
    <Head title="Personalizzazioni" />
    <div class="space-y-5">
        <nav class="flex flex-wrap gap-2" aria-label="Personalizzazioni">
            <Link
                v-for="(label, key) in tabs"
                :key="key"
                :href="base + '?section=' + key + '&code=' + selectedCode"
                class="rounded-md px-3 py-2 text-sm font-medium"
                :class="(dir ?? 'matrix') === key ? 'bg-mare-800 text-white' : 'bg-white text-mare-800'"
                >{{ label }}</Link
            >
        </nav>
        <PrintDirectory v-if="dir" :key="dir" :kind="dir" :rows="props[dir]" :can-write="can('products.write')" />
        <template v-else>
            <Card title="Listino per codice stampa">
                <label
                    >Codice stampa<select
                        class="form-field"
                        :value="selectedCode"
                        @change="router.get(base, { code: Number(($event.target as HTMLSelectElement).value) })"
                    >
                        <option v-for="code in codes" :key="code.id" :value="code.id">
                            {{ code.code }} · {{ code.name }}{{ code.active ? '' : ' (inattivo)' }}
                        </option>
                    </select></label
                >
                <div v-if="editing === null" class="space-y-2">
                    <Button v-if="can('products.write') && selectedCode" size="sm" @click="edit()"
                        >Aggiungi lavorazione</Button
                    >
                    <table class="w-full text-left text-sm">
                        <thead>
                            <tr>
                                <th>Posizione</th>
                                <th>Tecnica</th>
                                <th>Listino</th>
                                <th></th>
                            </tr>
                        </thead>
                        <tbody>
                            <tr v-for="c in combinations" :key="c.id" class="border-t border-zinc-100">
                                <td>{{ c.position }}</td>
                                <td>{{ c.technique }}</td>
                                <td>{{ !c.active ? 'Inattivo' : complete(c) ? 'Completo' : 'Da completare' }}</td>
                                <td class="py-2 text-right">
                                    <Button variant="secondary" size="sm" @click="edit(c)">Apri</Button>
                                </td>
                            </tr>
                        </tbody>
                    </table>
                    <p v-if="!combinations.length" class="text-sm text-zinc-600">
                        Nessuna lavorazione per questo codice.
                    </p>
                </div>
            </Card>
            <Card v-if="editing !== null" :title="editing ? 'Prezzi della lavorazione' : 'Nuova lavorazione'">
                <form class="space-y-4" @submit.prevent="save">
                    <fieldset class="space-y-4" :disabled="!can('products.write')">
                        <div class="grid gap-4 sm:grid-cols-2">
                            <label
                                >Tecnica<select v-model.number="form.type_id" class="form-field" :disabled="!!editing">
                                    <option :value="0" disabled>Scegli tecnica</option>
                                    <option v-for="t in types" :key="t.id" :value="t.id">{{ t.name }}</option>
                                </select></label
                            >
                            <label
                                >Posizione<select
                                    v-model.number="form.position_id"
                                    class="form-field"
                                    :disabled="!!editing"
                                >
                                    <option :value="0" disabled>Scegli posizione</option>
                                    <option v-for="p in positions" :key="p.id" :value="p.id">{{ p.name }}</option>
                                </select></label
                            >
                        </div>
                        <p class="text-sm text-zinc-600">
                            Importi in {{ currency }}, {{ priceMode === 'inclusive' ? 'IVA inclusa' : 'IVA esclusa' }}.
                            L’impianto si applica una volta per lavorazione.
                        </p>
                        <div class="grid grid-cols-3 gap-2 text-sm">
                            <b>Da pezzi</b><b>Prezzo per pezzo</b><b>Impianto</b>
                            <template v-for="(rate, i) in form.rates" :key="rate.tier_id"
                                ><span>{{ tiers[i]?.minimum }}{{ tiers[i]?.active ? '' : ' (inattivo)' }}</span>
                                <input
                                    v-model="rate.unit"
                                    class="form-field"
                                    inputmode="decimal"
                                    :aria-label="'Prezzo da ' + tiers[i]?.minimum + ' pezzi'"
                                />
                                <input
                                    v-model="rate.setup"
                                    class="form-field"
                                    inputmode="decimal"
                                    :aria-label="'Impianto da ' + tiers[i]?.minimum + ' pezzi'"
                                />
                            </template>
                        </div>
                        <div class="grid gap-4 sm:grid-cols-2">
                            <label
                                >Minimo garantito sotto (pezzi)<input
                                    v-model.number="form.guaranteed_quantity"
                                    class="form-field"
                                    type="number"
                                    min="0"
                                    max="999999"
                                    required /></label
                            ><label
                                >Importo minimo garantito<input
                                    v-model="form.guaranteed"
                                    inputmode="decimal"
                                    class="form-field"
                            /></label>
                        </div>
                        <label><input v-model="form.active" type="checkbox" /> Lavorazione attiva</label>
                    </fieldset>
                    <p v-for="(message, key) in form.errors" :key="key" role="alert" class="text-red-700">
                        {{ message }}
                    </p>
                    <div class="flex gap-2">
                        <Button v-if="can('products.write')" type="submit" :disabled="form.processing"
                            >Salva listino</Button
                        ><Button variant="secondary" @click="editing = null">Chiudi</Button>
                    </div>
                </form>
            </Card>
        </template>
    </div>
</template>
