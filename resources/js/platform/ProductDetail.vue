<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { Link, router } from '@inertiajs/vue3';
import Card from '../components/Card.vue';
import Button from '../components/Button.vue';
import Badge from '../components/Badge.vue';
import { imageURL, money, states, type Catalog, type Product } from './types';
const props = defineProps<{ catalog: Catalog; product: Product; back: string }>();
const p = props.product;
const detail = p.Detail!;
const original = detail.Product;
const urls = [
    ...new Set([original.image, ...(original.gallery ?? []), ...(original.variants ?? []).map((v) => v.image)]),
]
    .filter((path) => path && detail.Assets[path])
    .map((path) => imageURL(props.catalog.Revision, p.ID, detail.Assets[path].Digest));
const selected = ref(urls[0]);
const editing = ref(false);
const busy = ref(false);
const error = ref('');
const confirm = ref(false);
const start = {
    Supplier: props.catalog.Filters.supplier,
    Revision: props.catalog.Revision,
    ProductID: p.ID,
    Name: original.italian.name,
    Description: original.italian.description,
    Category: p.Category,
    Cost: p.Cost,
    List: p.List,
    Variants: (original.variants ?? []).map((v) => ({
        ID: v.id,
        Cost: v.price,
        List: detail.VariantLists?.[v.id] ?? '',
    })),
};
const edit = ref(structuredClone(start));
const decimal = '[0-9]{1,14}([.,][0-9]{1,12})?';
function normalize(price: string) {
    return price.replace(',', '.');
}
const correction = computed(() => ({
    ...edit.value,
    Cost: normalize(edit.value.Cost),
    List: normalize(edit.value.List),
    Variants: edit.value.Variants.map((v) => ({ ...v, Cost: normalize(v.Cost), List: normalize(v.List) })),
}));
const changes = computed(() => {
    const result: string[] = [];
    const add = (field: string, before: string, after: string) => {
        if (before !== after) result.push(field + ' · ' + (before || '—') + ' → ' + (after || '—'));
    };
    const next = correction.value;
    add('Nome', start.Name, next.Name);
    add('Categoria', start.Category, next.Category);
    if (next.Description !== start.Description) result.push('Descrizione italiana modificata');
    add('Costo', start.Cost, next.Cost);
    add('Listino', start.List, next.List);
    next.Variants.forEach((v, i) => {
        const sku = original.variants?.[i].sku ?? v.ID;
        add('Costo ' + sku, start.Variants[i].Cost, v.Cost);
        add('Listino ' + sku, start.Variants[i].List, v.List);
    });
    return result;
});
const changed = computed(() => changes.value.length > 0);
watch(
    edit,
    () => {
        confirm.value = false;
    },
    { deep: true },
);
function reset() {
    edit.value = structuredClone(start);
    error.value = '';
    confirm.value = false;
    editing.value = false;
}
async function publish() {
    if (!changed.value || busy.value || !confirm.value) return;
    busy.value = true;
    error.value = '';
    try {
        const res = await fetch('/catalog', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json', 'X-Platform-Confirm': 'publish' },
            body: JSON.stringify(correction.value),
        });
        if (!res.ok) {
            error.value =
                res.status === 409
                    ? 'Dati non validi o revisione superata. Controlla gli importi e ricarica la scheda prima di riprovare.'
                    : 'Pubblicazione non confermata. Verifica la revisione.';
            return;
        }
        const message = (await res.json()) as string;
        router.reload({
            onSuccess: () => {
                window.alert(message);
            },
        });
    } catch {
        error.value = 'Connessione interrotta. Verifica la revisione prima di riprovare.';
    } finally {
        busy.value = false;
    }
}
</script>
<template>
    <div class="flex flex-wrap items-center justify-between gap-4">
        <Link class="font-semibold text-mare-800" :href="back">← Torna all’elenco</Link>
        <Button v-if="catalog.Editable && !editing" icon="pencil" @click="editing = true"
            >Modifica scheda e listino</Button
        >
        <Badge v-else-if="!catalog.Editable" variant="secondary">Sola lettura</Badge>
    </div>
    <form class="flex flex-col gap-6" @submit.prevent="publish">
        <Card :title="p.Name"
            ><template #actions><Badge variant="cielo">Rev. {{ catalog.Revision }}</Badge></template>
            <div class="grid gap-6 md:grid-cols-[minmax(180px,30%)_1fr]">
                <div v-if="selected">
                    <img :src="selected" :alt="p.Name" class="h-60 w-full object-contain" />
                    <div v-if="urls.length > 1" class="mt-3 flex flex-wrap gap-2">
                        <button
                            v-for="(url, i) in urls"
                            :key="url"
                            type="button"
                            class="size-14 rounded-lg border p-1"
                            :class="url === selected ? 'border-mare-600' : 'border-zinc-200'"
                            @click="selected = url"
                        >
                            <img :src="url" :alt="'Foto ' + (i + 1)" class="size-full object-contain" />
                        </button>
                    </div>
                </div>
                <div v-else class="grid h-48 place-items-center rounded-lg bg-zinc-50">Immagine assente</div>
                <div class="space-y-4">
                    <p class="text-zinc-500">
                        {{ catalog.Filters.supplier }} · {{ p.Brand }} · {{ p.Model }} · ID {{ p.ID }}
                    </p>
                    <template v-if="editing">
                        <label class="block"
                            >Nome italiano<input v-model="edit.Name" class="form-field" required maxlength="120"
                        /></label>
                        <label class="block"
                            >Categoria<input
                                v-model="edit.Category"
                                class="form-field"
                                list="categories"
                                maxlength="120"
                            /><datalist id="categories">
                                <option v-for="cat in catalog.Categories" :key="cat">{{ cat }}</option>
                            </datalist></label
                        >
                        <label class="block"
                            >Descrizione italiana<textarea
                                v-model="edit.Description"
                                class="form-field h-32 py-2"
                                maxlength="16000"
                            ></textarea>
                        </label>
                    </template>
                    <template v-else
                        ><p class="font-medium">{{ p.Category || 'Senza categoria' }}</p>
                        <p class="whitespace-pre-line">
                            {{ original.italian.description || 'Descrizione italiana assente' }}
                        </p></template
                    >
                    <div class="grid grid-cols-2 gap-4">
                        <label
                            >Costo netto · {{ p.Currency
                            }}<input
                                v-if="editing"
                                v-model="edit.Cost"
                                class="form-field"
                                required
                                :pattern="decimal"
                                inputmode="decimal"
                            /><strong v-else class="block text-lg">{{ money(p.Cost, p.Currency) }}</strong></label
                        >
                        <label
                            >Listino netto · {{ p.Currency
                            }}<input
                                v-if="editing"
                                v-model="edit.List"
                                class="form-field"
                                :pattern="decimal"
                                inputmode="decimal"
                            /><strong v-else class="block text-lg">{{ money(p.List, p.Currency) }}</strong></label
                        >
                    </div>
                    <Badge variant="primary">Disponibilità indicativa · {{ p.Stock }} pz</Badge>
                </div>
            </div></Card
        >
        <Card v-if="original.variants?.length" id="variants" title="Varianti" class="scroll-mt-20">
            <div class="overflow-x-auto">
                <table class="w-full text-left tabular-nums">
                    <thead class="text-xs text-zinc-500">
                        <tr>
                            <th>SKU</th>
                            <th>Colore</th>
                            <th>Taglia</th>
                            <th>Disponibilità</th>
                            <th>Costo netto</th>
                            <th>Listino netto</th>
                        </tr>
                    </thead>
                    <tbody>
                        <tr v-for="(v, i) in original.variants" :key="v.id" class="border-b border-zinc-100">
                            <td class="py-3">{{ v.sku }}</td>
                            <td>{{ v.color || '—' }}</td>
                            <td>{{ v.size || '—' }}</td>
                            <td>{{ v.active ? v.stock : 'Inattiva' }}</td>
                            <td>
                                <input
                                    v-if="editing"
                                    v-model="edit.Variants[i].Cost"
                                    class="form-field min-w-28"
                                    :aria-label="'Costo ' + v.sku"
                                    required
                                    :pattern="decimal"
                                    inputmode="decimal"
                                /><span v-else>{{ money(v.price, p.Currency) }}</span>
                            </td>
                            <td>
                                <input
                                    v-if="editing"
                                    v-model="edit.Variants[i].List"
                                    class="form-field min-w-28"
                                    :aria-label="'Listino ' + v.sku"
                                    :pattern="decimal"
                                    inputmode="decimal"
                                /><span v-else>{{ money(detail.VariantLists?.[v.id] ?? '', p.Currency) }}</span>
                            </td>
                        </tr>
                    </tbody>
                </table>
            </div></Card
        >
        <Card id="shops" title="Negozi associati sul nodo" class="scroll-mt-20">
            <p v-if="catalog.Unavailable.length" class="text-amber-800">
                Dati parziali · {{ catalog.Unavailable.join(', ') }}
            </p>
            <p v-if="!p.Shops.length">Nessuna associazione rilevata.</p>
            <div
                v-for="shop in p.Shops"
                :key="shop.Domain"
                class="flex flex-wrap items-center justify-between gap-2 border-b border-zinc-100 py-2"
            >
                <strong>{{ shop.Domain }}</strong><span>{{ states[shop.State] }} · Rev. {{ shop.Revision }}</span
                ><Badge :variant="shop.Status === 'published' ? 'primary' : 'secondary'">{{
                    shop.Status === 'published' ? 'Pubblicato' : 'Non pubblicato'
                }}</Badge>
            </div>
        </Card>
        <Card v-if="editing" title="Pubblica nel catalogo condiviso">
            <p>
                Per i decimali puoi usare la virgola o il punto. I prezzi delle varianti si modificano singolarmente.
                Lascia vuoto il listino solo se non è disponibile.
            </p>
            <p>
                La modifica raggiungerà tutti i nodi alla sincronizzazione, secondo le regole dei negozi. Una nuova
                importazione del fornitore potrà sostituirla.
            </p>
            <ul v-if="changed" class="rounded-lg bg-zinc-50 p-4 text-sm tabular-nums">
                <li v-for="line in changes" :key="line" class="py-1 wrap-anywhere">{{ line }}</li>
            </ul>
            <label
                ><input v-model="confirm" :disabled="!changed" required type="checkbox" /> Confermo la pubblicazione di
                una nuova revisione per {{ catalog.Filters.supplier }}</label
            >
            <p v-if="error" role="alert" class="text-red-700">{{ error }}</p>
            <div class="flex flex-wrap justify-end gap-2">
                <Button variant="secondary" :disabled="busy" @click="reset">Annulla</Button
                ><Button type="submit" :disabled="!confirm || busy || !changed">{{
                    busy ? 'Pubblicazione…' : 'Pubblica revisione'
                }}</Button>
            </div>
        </Card>
    </form>
</template>
<style scoped>
th,
td {
    padding: 10px 12px;
    white-space: nowrap;
}
</style>
