<script setup lang="ts">
import { useForm, usePage } from '@inertiajs/vue3';
import { ref } from 'vue';
type Definition = { name: string; state: string; fallback: string; rtl: boolean; admin?: boolean; shop: boolean };
const props = defineProps<{ definitions: Record<string, Definition>; version: number }>();
const managed = usePage().props.managedShop;
const code = ref('');
const blank = (): Definition => ({ name: '', state: 'draft', fallback: 'it', rtl: false, shop: true });
const data = ref(blank());
const form = useForm({ version: props.version, definitions: {} as Record<string, Definition>, import: false });
const error = ref('');
function save(importing = false) {
    form.import = importing;
    if (!importing) form.definitions = { [code.value.trim().toLowerCase()]: data.value };
    form.put('/admin/settings/translations/registry', { preserveState: 'errors' });
}
function download() {
    const definitions = Object.fromEntries(Object.entries(props.definitions).filter(([, d]) => d.state !== 'draft'));
    const a = document.createElement('a');
    a.href = URL.createObjectURL(
        new Blob([JSON.stringify({ version: props.version, definitions })], { type: 'application/json' }),
    );
    a.download = 'lingue-' + props.version + '.json';
    a.click();
    setTimeout(() => URL.revokeObjectURL(a.href), 1000);
}
async function load(e: Event) {
    const input = e.target as HTMLInputElement;
    const file = input.files?.[0];
    input.value = '';
    if (!file) return;
    try {
        if (file.size > 65536) throw Error();
        const packet = JSON.parse(await file.text());
        if (!packet.definitions || !Number.isInteger(packet.version)) throw Error();
        if (
            !confirm(
                'Applicare il registro ' +
                    packet.version +
                    ' da una fonte fidata? ' +
                    Object.keys(packet.definitions).join(', '),
            )
        )
            return;
        form.definitions = packet.definitions;
        save(true);
    } catch {
        error.value = 'File non valido.';
    }
}
</script>
<template>
    <details class="rounded-xl border bg-white p-4 text-sm" :open="!!form.errors.definitions || !!error">
        <summary class="cursor-pointer font-semibold">Registro lingue · {{ version }}</summary>
        <div class="my-3 flex flex-wrap gap-3">
            <button
                v-for="(d, k) in definitions"
                :key="k"
                type="button"
                class="rounded border p-2"
                @click="
                    code = String(k);
                    data = { ...d };
                "
            >
                {{ d.name }} · {{ k }} · {{ d.state }}
            </button>
        </div>
        <form v-if="!managed" class="my-4 flex flex-wrap items-center gap-3" @submit.prevent="save()">
            <label>Codice <input class="w-24 rounded border p-2" v-model="code" placeholder="pt-br" required /></label>
            <label>Nome nativo <input class="rounded border p-2" v-model="data.name" required /></label>
            <label
                >Stato
                <select class="rounded border p-2" v-model="data.state">
                    <option value="draft">Bozza</option>
                    <option value="available">Disponibile</option>
                    <option value="active">Attiva</option>
                    <option value="suspended">Sospesa</option>
                </select></label
            >
            <label
                >Riserva
                <select class="rounded border p-2" v-model="data.fallback">
                    <option>it</option>
                    <option>en</option>
                </select></label
            >
            <label><input type="checkbox" v-model="data.rtl" /> RTL</label
            ><label><input type="checkbox" v-model="data.shop" /> Vetrina</label
            ><label><input type="checkbox" v-model="data.admin" /> Pannello</label>
            <button class="rounded bg-mare-700 p-2 text-white" :disabled="form.processing">Salva lingua</button>
        </form>
        <button type="button" @click="download" class="mr-4 underline">Esporta registro</button>
        <label>Importa registro <input type="file" accept=".json" @change="load" /></label>
        <p role="alert" class="text-red-700">{{ error || form.errors.definitions }}</p>
    </details>
</template>
