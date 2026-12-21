<script setup lang="ts">
import { computed, ref } from 'vue';
import type { Move } from './NetworkNodes.vue';
import { useArchiveRefresh } from '../../composables/networkNodes';
import { jsonRequest } from '../../types/requests';
import Button from '../Button.vue';
import Alert from '../Alert.vue';
const props = defineProps<{ node: string; fleet: boolean; moves: Move[] }>();
type Copy = { resource: string; domain: string; generation: number; expires: string; eligible: boolean; bytes: number };
const copies = ref<Copy[]>(),
    selected = ref<Copy>(),
    loading = ref(false),
    loadError = ref(''),
    error = ref(''),
    confirmation = ref(''),
    password = ref('');
const { opened, purging } = useArchiveRefresh(props, load);
const busy = computed(() => loading.value || purging.value);
function toggle(event: Event) {
    opened.value = (event.target as HTMLDetailsElement).open;
    if (!opened.value) select();
}
function select(item?: Copy) {
    selected.value = item;
    confirmation.value = '';
    password.value = '';
    error.value = '';
}
async function load(signal: AbortSignal) {
    loading.value = true;
    loadError.value = '';
    try {
        const rows = await jsonRequest<Copy[]>(
            '/admin/shops/archives?node=' + encodeURIComponent(props.node),
            'get',
            undefined,
            signal,
        );
        if (signal.aborted) return;
        copies.value = rows;
        if (selected.value && !rows.some((row) => row.resource === selected.value?.resource && row.eligible)) select();
    } catch (e) {
        if (signal.aborted) return;
        select();
        copies.value = undefined;
        loadError.value = e instanceof Error ? e.message : 'Inventario non disponibile';
    } finally {
        if (!signal.aborted) loading.value = false;
    }
}
async function purge() {
    const item = selected.value;
    if (!item || busy.value || confirmation.value !== item.domain) return;
    purging.value = true;
    error.value = '';
    try {
        await jsonRequest('/admin/shops/archives/purge', 'post', {
            node: props.node,
            domain: item.domain,
            resource: item.resource,
            confirmation: confirmation.value,
            password: password.value,
        });
        select();
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Verifica lo stato della copia';
    } finally {
        password.value = '';
        purging.value = false;
    }
}
</script>
<template>
    <details class="mt-2 border-t border-zinc-200 pt-4 wrap-anywhere" @toggle="toggle">
        <summary class="cursor-pointer font-semibold text-mare-800">Copie archiviate</summary>
        <p v-if="busy" role="status">Operazione in corso…</p>
        <Alert v-if="loadError || error" tone="error">{{ loadError || error }}</Alert>
        <template v-if="copies">
            <p class="my-3 text-xs text-zinc-600">
                {{ copies.length }} {{ copies.length === 1 ? 'copia' : 'copie' }} ·
                {{ (copies.reduce((sum, c) => sum + c.bytes, 0) / 1048576).toFixed(2) }} MiB · Conservazione 30 giorni
            </p>
            <div
                v-for="copy in copies"
                :key="copy.resource"
                class="flex flex-wrap items-center gap-x-4 gap-y-2 border-t border-zinc-100 py-3 tabular-nums"
            >
                <strong>{{ copy.domain }}</strong
                ><span class="text-xs text-zinc-600"
                    >Generazione {{ copy.generation }} · {{ (copy.bytes / 1048576).toFixed(2) }} MiB ·
                    {{ copy.eligible ? 'Scaduta il' : 'Scade il' }}
                    {{ new Date(copy.expires).toLocaleString('it-IT') }}</span
                >
                <Button
                    v-if="copy.eligible && fleet"
                    size="sm"
                    variant="secondary"
                    :disabled="busy"
                    @click="select(copy)"
                    >Elimina copia</Button
                >
            </div>
            <form
                v-if="selected"
                class="grid min-w-0 gap-4 rounded-lg border border-red-100 bg-red-50 p-4"
                @submit.prevent="purge"
            >
                <strong
                    >Eliminazione definitiva di {{ selected.domain }} · Generazione {{ selected.generation }} su
                    {{ node }}</strong
                >
                <p>Verifica il backup indipendente. Database, ruolo e file di questa copia verranno eliminati.</p>
                <label class="grid min-w-0 gap-1.5"
                    >Ripeti il dominio<input v-model="confirmation" class="form-field" required
                /></label>
                <label class="grid min-w-0 gap-1.5"
                    >Password del proprietario<input
                        type="password"
                        v-model="password"
                        :disabled="busy"
                        class="form-field"
                        autocomplete="current-password"
                        required
                /></label>
                <div class="flex flex-wrap gap-3">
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
