<script setup lang="ts">
import { useVersion } from './version';
import FormCheckbox from '@/components/FormCheckbox.vue';
import { useForm } from '@inertiajs/vue3';
import { ref } from 'vue';
import type { Directory, PrintEntry } from './customizations';
import { positionFigures, positionImage } from './positionImages';
import Button from '@/components/Button.vue';
import FormSelect from '@/components/FormSelect.vue';
import FormInput from '@/components/FormInput.vue';
import ModelInput from '@/components/catalog/ModelInput.vue';
import Card from '@/components/Card.vue';

const version = useVersion();
const props = defineProps<{ kind: Directory; rows: PrintEntry[]; canWrite: boolean }>();
const titles = { types: 'Tecniche', positions: 'Posizioni', codes: 'Codici stampa', tiers: 'Scaglioni di quantità' };
const imageChoices = [
    { value: '', label: 'Nessuna immagine' },
    ...Object.entries(positionFigures).map(([value, label]) => ({ value, label })),
    { value: 'url', label: 'Immagine da URL' },
];
const editing = ref<number | null>(null);
const initial = {
    image: '',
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
        form.image = item.image ?? '';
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
async function save() {
    if (!(await version.check())) return;
    const path = '/admin/catalog/customizations/' + props.kind;
    form.transform(({ a3_percent, ...data }) => ({
        ...data,
        a3_percent_bp: a3_percent === '' ? null : Math.round(Number(a3_percent) * 100),
    }));
    const options = {
        headers: version.headers,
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
                <img
                    v-if="kind === 'positions' && positionImage(row.image)"
                    loading="lazy"
                    decoding="async"
                    :src="positionImage(row.image)"
                    alt=""
                    class="size-12 object-contain"
                />
                <span class="mr-auto"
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
            <ModelInput
                v-if="kind === 'codes' || kind === 'positions'"
                id="print-code"
                label="Codice"
                v-model="form.code"
                required
                maxlength="64"
            />
            <ModelInput
                v-if="kind !== 'tiers'"
                id="print-name"
                :label="kind === 'codes' ? 'Descrizione' : 'Nome'"
                v-model="form.name"
                required
                maxlength="120"
            />
            <ModelInput
                v-if="kind === 'positions' || kind === 'types'"
                id="print-order"
                label="Ordine"
                v-model="form.sort_order"
                type="number"
                required
                min="0"
                max="999999"
            />
            <div v-if="kind === 'positions'" class="grid gap-2">
                <FormSelect
                    id="print-image"
                    label="Immagine della posizione"
                    :model-value="form.image in positionFigures ? form.image : form.image ? 'url' : ''"
                    :options="imageChoices"
                    @update:model-value="form.image = $event === 'url' ? 'https://' : ($event ?? '')"
                />
                <ModelInput
                    v-if="form.image && !(form.image in positionFigures)"
                    id="print-image-url"
                    label="URL immagine"
                    type="url"
                    required
                    v-model="form.image"
                />
            </div>
            <ModelInput
                v-if="kind === 'tiers'"
                id="print-minimum"
                label="Quantità iniziale"
                v-model="form.minimum"
                type="number"
                min="1"
                max="999999"
                required
            />
            <FormInput
                v-if="kind === 'positions'"
                id="print-a3"
                label="Maggiorazione A3 (%)"
                type="number"
                min="0"
                max="100"
                step="0.01"
                placeholder="Nessun formato A3"
                :value="form.a3_percent"
                @input="form.a3_percent = ($event.target as HTMLInputElement).value"
            />
            <label v-if="kind === 'positions'"
                ><FormCheckbox v-model="form.allows_upload" /> Consenti file grafico</label
            >
            <label v-if="kind === 'types'"><FormCheckbox v-model="form.supports_format" /> Consenti scelta A4/A3</label>
            <label><FormCheckbox v-model="form.active" /> Attiva</label>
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
