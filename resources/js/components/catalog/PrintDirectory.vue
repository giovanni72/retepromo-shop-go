<script setup lang="ts">
import { useForm } from '@inertiajs/vue3';
import { ref } from 'vue';
import type { Directory, PrintEntry } from '../../types/customizations';
import Button from '../Button.vue';
import Card from '../Card.vue';
const props = defineProps<{ kind: Directory; rows: PrintEntry[]; canWrite: boolean }>();
const titles = { types: 'Tecniche', positions: 'Posizioni', codes: 'Codici stampa', tiers: 'Scaglioni di quantità' };
const editing = ref<number | null>(null);
const initial = {
    name: '',
    code: '',
    sort_order: 0,
    minimum: 1,
    active: true,
    revision: 0,
    allows_upload: true,
    supports_format: false,
    a3_percent: '',
};
const form = useForm({ ...initial });
function edit(item?: PrintEntry) {
    Object.assign(form, initial);
    form.clearErrors();
    editing.value = item?.id ?? 0;
    if (item) {
        form.name = item.name;
        form.code = item.code;
        form.sort_order = item.sort_order;
        form.minimum = item.minimum;
        form.active = item.active;
        form.revision = item.revision;
        form.allows_upload = item.allows_upload;
        form.supports_format = item.supports_format;
        form.a3_percent = item.a3_percent_bp === null ? '' : String(item.a3_percent_bp / 100);
    }
}
function save() {
    const path = '/admin/catalog/customizations/' + props.kind;
    form.transform(({ a3_percent, ...data }) => ({
        ...data,
        a3_percent_bp: a3_percent === '' ? null : Math.round(Number(a3_percent) * 100),
    }));
    const options = {
        preserveScroll: true,
        onSuccess: () => {
            editing.value = null;
        },
    };
    if (editing.value) form.put(path + '/' + editing.value, options);
    else form.post(path, options);
}
</script>
<template>
    <Card :title="titles[kind]">
        <template #actions><Button v-if="canWrite" size="sm" @click="edit()">Aggiungi</Button></template>
        <p v-if="kind === 'tiers'" class="text-sm text-zinc-600">
            Ogni soglia vale fino al pezzo precedente la successiva soglia attiva. Aggiungendo una soglia attiva, le
            lavorazioni tornano disponibili dopo averne completato il prezzo.
        </p>
        <ul class="divide-y divide-zinc-100">
            <li v-for="row in rows" :key="row.id" class="flex items-center justify-between gap-4 py-2 text-sm">
                <span
                    >{{
                        kind === 'tiers'
                            ? 'Da ' + row.minimum + ' pezzi'
                            : [row.code, row.name].filter(Boolean).join(' · ')
                    }}
                    <small v-if="!row.active">(inattivo)</small></span
                >
                <Button v-if="canWrite" size="sm" variant="secondary" @click="edit(row)">Modifica</Button>
            </li>
        </ul>
    </Card>
    <Card v-if="editing !== null && canWrite" :title="editing ? 'Modifica voce' : 'Nuova voce'">
        <form class="grid gap-4 sm:grid-cols-2" @submit.prevent="save">
            <label v-if="kind === 'codes' || kind === 'positions'"
                >Codice<input v-model="form.code" required maxlength="64" class="form-field"
            /></label>
            <label v-if="kind !== 'tiers'"
                >{{ kind === 'codes' ? 'Descrizione' : 'Nome'
                }}<input v-model="form.name" required maxlength="120" class="form-field"
            /></label>
            <label v-if="kind === 'positions' || kind === 'types'"
                >Ordine<input
                    v-model.number="form.sort_order"
                    type="number"
                    required
                    min="0"
                    max="999999"
                    class="form-field"
            /></label>
            <label v-if="kind === 'tiers'"
                >Quantità iniziale<input
                    v-model.number="form.minimum"
                    type="number"
                    min="1"
                    max="999999"
                    required
                    class="form-field"
            /></label>
            <label v-if="kind === 'positions'"
                >Maggiorazione A3 (%)<input
                    v-model="form.a3_percent"
                    type="number"
                    min="0"
                    max="100"
                    step="0.01"
                    placeholder="Nessun formato A3"
                    class="form-field"
            /></label>
            <label v-if="kind === 'positions'"
                ><input v-model="form.allows_upload" type="checkbox" /> Consenti file grafico</label
            >
            <label v-if="kind === 'types'"
                ><input v-model="form.supports_format" type="checkbox" /> Consenti scelta A4/A3</label
            >
            <label><input v-model="form.active" type="checkbox" /> Attiva</label>
            <div class="sm:col-span-2">
                <p v-for="(message, key) in form.errors" :key="key" role="alert" class="text-sm text-red-700">
                    {{ message }}
                </p>
            </div>
            <div class="flex gap-2">
                <Button type="submit" :disabled="form.processing">Salva</Button
                ><Button variant="secondary" @click="editing = null">Annulla</Button>
            </div>
        </form>
    </Card>
</template>
