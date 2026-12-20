<script setup lang="ts">
import { ref } from 'vue';
import { jsonRequest } from '../../types/requests';
import Button from '../Button.vue';
import Alert from '../Alert.vue';
const props = defineProps<{ node: string; fleet: boolean }>();
type Copy = { resource: string; domain: string; generation: number; expires: string; eligible: boolean; bytes: number };
const copies = ref<Copy[]>(),
    selected = ref<Copy>(),
    busy = ref(false),
    error = ref(''),
    confirmation = ref(''),
    password = ref('');
function select(item?: Copy) {
    selected.value = item;
    confirmation.value = '';
    password.value = '';
    error.value = '';
}
async function load() {
    busy.value = true;
    select();
    copies.value = undefined;
    try {
        copies.value = await jsonRequest<Copy[]>('/admin/shops/archives?node=' + encodeURIComponent(props.node));
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Inventario non disponibile';
    } finally {
        busy.value = false;
    }
}
async function purge() {
    const item = selected.value;
    if (!item || busy.value || confirmation.value !== item.domain) return;
    busy.value = true;
    error.value = '';
    try {
        await jsonRequest('/admin/shops/archives/purge', 'post', {
            node: props.node,
            domain: item.domain,
            resource: item.resource,
            confirmation: confirmation.value,
            password: password.value,
        });
        await load();
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Verifica lo stato della copia';
    } finally {
        password.value = '';
        busy.value = false;
    }
}
</script>
<template>
    <details class="mt-2" @toggle="($event.target as HTMLDetailsElement).open ? load() : select()">
        <summary class="cursor-pointer">Copie archiviate</summary>
        <p v-if="busy" role="status">Operazione in corso…</p>
        <Alert v-if="error" tone="error">{{ error }}</Alert>
        <template v-if="copies">
            <p class="my-2">
                {{ copies.length }} copie · {{ (copies.reduce((sum, c) => sum + c.bytes, 0) / 1048576).toFixed(2) }} MiB
                · Conservazione 30 giorni
            </p>
            <div v-for="copy in copies" :key="copy.resource" class="flex flex-wrap gap-3 border-t py-2">
                <strong>{{ copy.domain }}</strong> Generazione {{ copy.generation }} ·
                {{ (copy.bytes / 1048576).toFixed(2) }} MiB · {{ copy.eligible ? 'Scaduta il' : 'Scade il' }}
                {{ new Date(copy.expires).toLocaleString('it-IT') }}
                <Button
                    v-if="copy.eligible && fleet"
                    size="sm"
                    variant="secondary"
                    :disabled="busy"
                    @click="select(copy)"
                    >Elimina copia</Button
                >
            </div>
            <form v-if="selected" class="grid gap-2 rounded bg-red-50 p-3" @submit.prevent="purge">
                <strong
                    >Eliminazione definitiva di {{ selected.domain }} · Generazione {{ selected.generation }} su
                    {{ node }}</strong
                >
                <p>Verifica il backup indipendente. Database, ruolo e file di questa copia verranno eliminati.</p>
                <label>Ripeti il dominio<input v-model="confirmation" class="form-field" required /></label>
                <label
                    >Password del proprietario<input
                        type="password"
                        v-model="password"
                        class="form-field"
                        autocomplete="current-password"
                        required
                /></label>
                <div class="flex gap-3">
                    <button
                        class="rounded bg-red-700 px-3 py-2 text-white disabled:opacity-50"
                        :disabled="busy || confirmation !== selected.domain"
                        type="submit"
                    >
                        Elimina definitivamente
                    </button>
                    <button type="button" :disabled="busy" @click="select()">Annulla</button>
                </div>
            </form>
        </template>
    </details>
</template>
