<script setup lang="ts">
import { Head, Link, router, setLayoutProps } from '@inertiajs/vue3';
import { computed, ref } from 'vue';
import Card from '../../../components/Card.vue';
import Button from '../../../components/Button.vue';
import { jsonRequest } from '../../../types/requests';

type Row = { id: number; name: string; model: string; local_id: number };
const props = defineProps<{ items: Row[]; more: boolean; search: string; after: number }>();
setLayoutProps({ title: 'Catalogo centrale' });
const path = '/admin/catalog/central';
const query = ref(props.search);
const action = ref<'import' | 'sync'>('import');
const markup = ref(0);
const images = ref(true);
const stock = ref(false);
const prices = ref(false);
const restore = ref(false);
const selected = ref<number[]>([]);
const busy = ref(false);
const progress = ref('');
const failures = ref<string[]>([]);
const eligible = computed(() =>
    props.items.filter((row) => (action.value === 'import' ? !row.local_id : !!row.local_id)),
);
const disabled = computed(
    () =>
        busy.value ||
        !selected.value.length ||
        (action.value === 'sync' && !images.value && !stock.value && !prices.value),
);
function visit(after = 0) {
    router.get(path, { q: query.value.trim(), after });
}
async function submit() {
    if (disabled.value) return;
    const sync = action.value === 'sync';
    const replace = sync && images.value && restore.value;
    if (
        sync &&
        !window.confirm(
            replace
                ? 'Sostituire anche le immagini personalizzate di tutti i prodotti selezionati?'
                : 'Aggiornare i campi selezionati sui prodotti collegati?',
        )
    )
        return;
    busy.value = true;
    failures.value = [];
    let done = 0;
    const list = eligible.value.filter((row) => selected.value.includes(row.id));
    for (const row of list) {
        progress.value = `Elaborazione di ${row.model} · ${done + failures.value.length + 1} di ${list.length}`;
        try {
            await jsonRequest(path, 'post', {
                id: row.id,
                action: action.value,
                markup: !sync || prices.value ? markup.value : 0,
                stock: stock.value,
                images: images.value,
                prices: prices.value,
                restore: replace,
            });
            done++;
        } catch (e) {
            failures.value.push(row.model + ' · ' + (e instanceof Error ? e.message : 'Operazione non riuscita'));
        }
    }
    selected.value = [];
    restore.value = false;
    progress.value = `Completati ${done} di ${list.length} prodotti.`;
    router.reload({ only: ['items', 'more'], onFinish: () => (busy.value = false) });
}
</script>

<template>
    <Head title="Catalogo centrale" />
    <div class="mx-auto grid max-w-6xl gap-5">
        <Card title="Prodotti del catalogo centrale">
            <form class="flex flex-wrap gap-2" @submit.prevent="visit()">
                <input
                    v-model="query"
                    type="search"
                    aria-label="Cerca per nome o modello"
                    placeholder="Cerca per nome o modello"
                    maxlength="120"
                    class="min-w-0 grow rounded-lg border border-zinc-300 px-3 py-2 text-sm"
                    :disabled="busy"
                />
                <Button type="submit" variant="secondary" :disabled="busy">Cerca</Button>
            </form>
            <fieldset :disabled="busy" class="grid gap-4 text-sm">
                <div class="flex flex-wrap gap-2">
                    <Button
                        :variant="action === 'import' ? 'primary' : 'secondary'"
                        @click="
                            action = 'import';
                            selected = [];
                            restore = false;
                        "
                        >Nuova importazione</Button
                    >
                    <Button
                        :variant="action === 'sync' ? 'primary' : 'secondary'"
                        @click="
                            action = 'sync';
                            selected = [];
                            restore = false;
                        "
                        >Sincronizzazione</Button
                    >
                </div>
                <p v-if="action === 'import'">
                    I prodotti saranno salvati in bozza con varianti attive e immagini condivise. Prima di pubblicarli
                    verifica prezzi, categoria e classe IVA.
                </p>
                <div v-else class="grid gap-2">
                    <label
                        ><input v-model="images" type="checkbox" /> Aggiorna le immagini mantenendo quelle
                        personalizzate</label
                    >
                    <label v-if="images" class="pl-5 text-amber-900"
                        ><input v-model="restore" type="checkbox" /> Ripristina anche le foto personalizzate, incluse
                        galleria e varianti</label
                    >
                    <label><input v-model="stock" type="checkbox" /> Sostituisci le giacenze gestite</label>
                    <label><input v-model="prices" type="checkbox" /> Sostituisci i prezzi di vendita</label>
                </div>
                <form class="grid gap-3" @submit.prevent="submit">
                    <label v-if="action === 'import' || prices" class="flex flex-wrap items-center gap-2"
                        >Ricarico sul prezzo centrale (%)
                        <input
                            v-model.number="markup"
                            type="number"
                            min="0"
                            max="1000"
                            required
                            class="w-24 rounded-lg border border-zinc-300 p-2"
                    /></label>
                    <div class="flex flex-wrap items-center justify-between gap-3 rounded-lg bg-zinc-50 p-3">
                        <label
                            ><input
                                type="checkbox"
                                :checked="!!eligible.length && selected.length === eligible.length"
                                :disabled="!eligible.length"
                                @change="
                                    selected = selected.length === eligible.length ? [] : eligible.map((row) => row.id)
                                "
                            />
                            Seleziona disponibili in pagina</label
                        >
                        <Button type="submit" :disabled="disabled"
                            >{{ action === 'import' ? 'Importa in bozza' : 'Sincronizza' }} ({{
                                selected.length
                            }})</Button
                        >
                    </div>
                    <p role="status">{{ progress }}</p>
                    <ul v-if="failures.length" role="alert" class="text-red-700">
                        <li v-for="error in failures" :key="error">{{ error }}</li>
                    </ul>
                    <p v-if="!items.length">Nessun prodotto pubblicato corrisponde alla ricerca.</p>
                    <div
                        v-for="row in items"
                        :key="row.id"
                        class="flex flex-wrap items-center justify-between gap-2 border-b border-zinc-100 pb-3"
                    >
                        <label class="flex min-w-0 items-center gap-3"
                            ><input
                                v-model="selected"
                                type="checkbox"
                                :disabled="!eligible.includes(row)"
                                :value="row.id"
                            /><span class="break-words"
                                ><strong class="block text-zinc-900">{{ row.name }}</strong>{{ row.model }}</span
                            ></label
                        >
                        <Link
                            v-if="row.local_id && !busy"
                            :href="'/admin/catalog/products/' + row.local_id"
                            class="text-mare-800 underline"
                            >Apri prodotto locale</Link
                        >
                        <span v-else-if="!row.local_id" class="text-zinc-500">Da importare</span>
                    </div>
                </form>
                <div class="flex justify-between">
                    <Button v-if="after" variant="secondary" @click="visit()">Prima pagina</Button>
                    <Button v-if="more" class="ml-auto" variant="secondary" @click="visit(items[items.length - 1].id)"
                        >Successiva</Button
                    >
                </div>
            </fieldset>
        </Card>
    </div>
</template>
