<script setup lang="ts">
import { ref } from 'vue';
import { jsonRequest } from '../../types/requests';
import Button from '../Button.vue';
type Event = { id: number; at: string; domain: string; actor: number; action: string; detail: string };
const rows = ref<Event[]>([]);
const domain = ref('');
const filter = ref('');
const busy = ref(false);
const more = ref(false);
const error = ref('');
const loaded = ref(false);
async function load(append = false) {
    if (busy.value) return;
    if (!append) {
        filter.value = domain.value.trim().toLowerCase();
        rows.value = [];
        more.value = false;
        loaded.value = false;
    }
    busy.value = true;
    error.value = '';
    try {
        const before = append ? rows.value.at(-1)?.id : 0;
        const page = await jsonRequest<Event[]>(
            '/admin/shops/activity?domain=' + encodeURIComponent(filter.value) + '&before=' + before,
        );
        rows.value.push(...page);
        more.value = page.length === 50;
        loaded.value = true;
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Storico non disponibile.';
    } finally {
        busy.value = false;
    }
}
</script>
<template>
    <details
        class="rounded-xl border border-zinc-200 bg-white p-4 text-sm"
        @toggle="!loaded && ($event.target as HTMLDetailsElement).open && load()"
    >
        <summary class="cursor-pointer font-semibold">Storico operazioni SaaS</summary>
        <form class="my-4 flex flex-wrap gap-2" @submit.prevent="load()">
            <input
                v-model="domain"
                class="form-field sm:max-w-sm"
                aria-label="Dominio esatto"
                placeholder="Tutti i domini"
            />
            <Button type="submit" :disabled="busy">Aggiorna storico</Button>
        </form>
        <p v-if="error" role="alert">{{ error }}</p>
        <p v-else-if="loaded && !rows.length">Nessuna operazione registrata.</p>
        <div
            v-for="row in rows"
            :key="row.id"
            class="grid gap-1 border-t border-zinc-100 py-3 break-words md:grid-cols-4"
        >
            <time>{{ new Date(row.at).toLocaleString('it-IT') }}</time>
            <strong>{{ row.domain }}</strong><span>{{ row.action }}</span
            ><span>{{ row.actor ? 'Proprietario #' + row.actor : 'Sistema' }}</span>
            <span v-if="row.detail" class="text-zinc-600 md:col-span-4">{{ row.detail }}</span>
        </div>
        <p v-if="busy" role="status">Caricamento…</p>
        <Button v-else-if="more" @click="load(true)">Operazioni precedenti</Button>
    </details>
</template>
