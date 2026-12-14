<script setup lang="ts">
import { computed, ref } from 'vue';
import { Link, router } from '@inertiajs/vue3';
import Button from '../components/Button.vue';
import Badge from '../components/Badge.vue';
import Card from '../components/Card.vue';
import Icon from '../components/Icon.vue';
import ProductThumbnail from '../components/admin/ProductThumbnail.vue';
import CentralList from './CentralList.vue';
import ProductEditor from './ProductEditor.vue';
import ProductDetail from './ProductDetail.vue';
import { imageURL, catalogURL, money, type Catalog, type Product } from './types';
const props = defineProps<{ catalog: Catalog; view: string }>();
const create = new URLSearchParams(location.search).get('view') === 'new';
const f = props.catalog.Filters;
const filters = ref({ ...f });
const supplier = computed(() => props.catalog.Publications.find((p) => p.Supplier === f.supplier));
const item = computed(() => props.catalog.Products[0]);
const thumbnail = (p: Product) => (p.Thumbnail ? imageURL(props.catalog.Revision, p.ID, p.Thumbnail) : '');
function list(page: number) {
    const params = new URLSearchParams(location.search);
    params.delete('id');
    params.set('page', String(page));
    return '/catalog?' + params;
}
const detail = (p: Product) => catalogURL({ ...f, view: props.view, id: p.ID });
function search() {
    router.visit(catalogURL({ ...filters.value, page: 1, view: props.view }));
}
function changeSupplier() {
    filters.value.brand = 0;
    filters.value.category = '';
    filters.value.q = '';
    search();
}
const pending = ref(false),
    message = ref('');
async function enqueue(supplier: string) {
    if (
        pending.value ||
        !window.confirm('Importare il catalogo completo di ' + supplier + '? I prodotti assenti saranno ritirati.')
    )
        return;
    pending.value = true;
    message.value = '';
    try {
        const res = await fetch('/catalog', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json', 'X-Platform-Confirm': 'publish' },
            body: JSON.stringify({ Import: true, Supplier: supplier }),
        });
        if (!res.ok) throw Error();
        router.reload();
    } catch {
        message.value = 'Richiesta non confermata. Verifica le operazioni in corso.';
    } finally {
        pending.value = false;
    }
}
</script>
<template>
    <Card v-if="view === 'imports'" title="Importazioni Koala">
        <p v-if="!catalog.Feeds?.length">Nessun profilo Koala abilitato per questo operatore.</p>
        <div v-for="name in catalog.Feeds" :key="name" class="flex items-center justify-between border-b py-3">
            {{ name }}<Button :disabled="pending" @click="enqueue(name)">Importa e sincronizza</Button>
        </div>
        <p role="alert">{{ message }}</p>
        <div class="my-4 flex items-center justify-between">
            <strong>Ultime richieste</strong><Button variant="secondary" @click="router.reload()">Aggiorna</Button>
        </div>
        <p v-for="(job, index) in catalog.Imports" :key="index">
            {{ job.Created }} UTC · {{ job.Supplier }} · {{ job.Status }}
        </p>
    </Card>
    <p v-else-if="!catalog.Publications.length" class="surface-frame p-5">
        Nessun catalogo pubblicato. Importa una prima revisione dal connettore centrale.
    </p>
    <template v-else-if="view === 'history'">
        <Card title="Ultime 50 revisioni pubblicate">
            <p class="text-zinc-500">Le correzioni mantengono la data della disponibilità comunicata dal fornitore.</p>
            <div
                v-for="pub in catalog.Publications"
                :key="pub.Revision"
                class="flex flex-wrap items-center justify-between gap-3 border-t border-zinc-100 py-3"
            >
                <strong>{{ pub.Supplier }} · Rev. {{ pub.Revision }}</strong
                ><Badge :variant="pub.Manual ? 'sabbia' : 'cielo'">{{
                    pub.Manual ? 'Correzione' : 'Importazione'
                }}</Badge
                ><span>{{ pub.Products }} articoli</span><span>{{ pub.Created }} UTC</span>
            </div>
        </Card>
    </template>
    <template v-else-if="view === 'suppliers'">
        <Card title="Cataloghi pubblicati">
            <p class="text-zinc-500">Ultima revisione per fornitore. Le date sono espresse in UTC.</p>
            <div
                v-for="pub in catalog.Publications"
                :key="pub.Supplier"
                class="flex flex-wrap items-center justify-between gap-3 border-t border-zinc-100 py-4"
            >
                <div>
                    <Link
                        class="font-semibold text-mare-800 hover:underline"
                        :href="catalogURL({ supplier: pub.Supplier })"
                        >{{ pub.Supplier }}</Link
                    >
                    <p class="mt-1 text-xs">{{ pub.Products }} prodotti · Revisione {{ pub.Revision }}</p>
                </div>
                <div>
                    {{ pub.Manual ? 'Correzione' : 'Importazione' }} · {{ pub.Created }}
                    <p class="mt-1 text-xs text-zinc-500">Disponibilità rilevata il {{ pub.StockDate }}</p>
                </div>
                <Link class="font-semibold text-mare-800" :href="catalogURL({ supplier: pub.Supplier })"
                    >Apri prodotti →</Link
                >
            </div>
        </Card>
    </template>
    <ProductEditor
        v-else-if="catalog.Editable && (create || item?.Detail)"
        :catalog="catalog"
        :item="create ? undefined : item"
        :back="create ? catalogURL({ supplier: f.supplier }) : list(f.page)"
    />
    <template v-else-if="item?.Detail"
        ><ProductDetail :product="item" :catalog="catalog" :back="list(f.page)"
    /></template>
    <CentralList v-else-if="view === 'products'" :catalog="catalog" />
    <template v-else>
        <form class="surface-frame grid items-end gap-3 p-5 sm:grid-cols-2 xl:flex" @submit.prevent="search">
            <label class="grid min-w-0 flex-1 gap-1.5 font-medium"
                >Fornitore<select v-model="filters.supplier" class="form-field" @change="changeSupplier">
                    <option v-for="pub in catalog.Publications" :key="pub.Supplier">{{ pub.Supplier }}</option>
                </select></label
            >
            <template v-if="!['categories', 'brands', 'options'].includes(view)">
                <label class="grid min-w-0 flex-1 gap-1.5 font-medium"
                    >Categoria<select v-model="filters.category" class="form-field">
                        <option value="">Tutte</option>
                        <option v-for="cat in catalog.Categories" :key="cat">{{ cat }}</option>
                    </select></label
                >
                <label class="grid min-w-0 flex-1 gap-1.5 font-medium"
                    >Marchio<select v-model="filters.brand" class="form-field">
                        <option :value="0">Tutti</option>
                        <option v-for="brand in catalog.Brands" :key="brand.id" :value="brand.id">
                            {{ brand.name }}
                        </option>
                    </select></label
                >
                <label class="grid min-w-0 flex-[1.4] gap-1.5 font-medium"
                    >Nome o modello<input
                        v-model="filters.q"
                        type="search"
                        class="form-field"
                        placeholder="Cerca nel catalogo"
                        maxlength="120"
                /></label>
                <div class="flex items-center gap-2">
                    <Button type="submit" icon="search">Cerca</Button
                    ><Link :href="catalogURL({ supplier: f.supplier, view })" class="p-2 text-mare-800">Azzera</Link>
                </div>
            </template>
        </form>
        <Card v-if="view === 'options'" title="Opzioni e specifiche del fornitore">
            <p class="mb-4">
                I valori assegnati nelle schede diventano disponibili per gli altri prodotti del fornitore.
            </p>
            <div
                v-for="(label, key) in { color: 'Colori', size: 'Taglie', attribute: 'Specifiche' }"
                :key="key"
                class="mb-4"
            >
                <h3 class="font-semibold">{{ label }}</h3>
                <div class="flex flex-wrap gap-2">
                    <Badge v-for="v in catalog.Vocabulary?.[key]" :key="v">{{ v }}</Badge>
                </div>
            </div>
            <Link class="font-semibold text-brand-800" :href="catalogURL({ supplier: f.supplier })"
                >Gestisci nei prodotti →</Link
            ></Card
        >
        <Card v-else-if="view === 'categories'" title="Categorie del fornitore">
            <Link
                v-for="cat in catalog.Categories"
                :key="cat"
                class="flex items-center gap-3 border-b border-zinc-100 py-3 font-medium text-mare-800"
                :href="catalogURL({ supplier: f.supplier, category: cat })"
                ><Icon name="folder" />{{ cat }} <span class="ml-auto">Vedi prodotti →</span></Link
            >
            <p v-if="!catalog.Categories.length">Nessuna categoria disponibile.</p>
        </Card>
        <Card v-else-if="view === 'brands'" title="Marchi del fornitore">
            <Link
                v-for="brand in catalog.Brands"
                :key="brand.id"
                class="flex items-center gap-3 border-b border-zinc-100 py-3 font-medium text-mare-800"
                :href="catalogURL({ supplier: f.supplier, brand: brand.id })"
                ><Icon name="tag" />{{ brand.name }} <span class="ml-auto">Vedi prodotti →</span></Link
            >
            <p v-if="!catalog.Brands.length">Nessun marchio disponibile.</p>
        </Card>
        <template v-else>
            <p v-if="catalog.Unavailable.length" role="alert" class="rounded-lg bg-amber-50 p-4 text-amber-900">
                Conteggio parziale. Negozi non raggiungibili · {{ catalog.Unavailable.join(', ') }}
            </p>
            <section class="surface-frame overflow-hidden">
                <header class="flex flex-wrap items-center justify-between gap-3 px-5 py-4">
                    <div>
                        <h2 class="font-semibold text-zinc-900">
                            {{ supplier?.Supplier }} · {{ supplier?.Products ?? 0 }} articoli nel catalogo
                        </h2>
                        <p class="mt-1 text-xs text-zinc-500">
                            Prezzi netti · Disponibilità del {{ supplier?.StockDate }} UTC
                        </p>
                    </div>
                    <Badge variant="cielo">Revisione {{ catalog.Revision }}</Badge>
                </header>
                <div v-if="!catalog.Products.length" class="border-t border-zinc-200 p-6">
                    Nessun prodotto trovato.
                    <Link class="text-mare-800 underline" href="/catalog">Torna al catalogo</Link>
                </div>
                <div v-else-if="view === 'images'" class="grid grid-cols-2 gap-4 p-5 md:grid-cols-3 xl:grid-cols-5">
                    <Link
                        v-for="p in catalog.Products"
                        :key="p.ID"
                        class="rounded-lg border border-zinc-200 p-3 font-semibold hover:border-mare-600"
                        :href="detail(p)"
                        ><img
                            v-if="p.Thumbnail"
                            class="mb-3 aspect-square w-full object-contain"
                            :src="thumbnail(p)"
                            :alt="p.Name"
                        />
                        <p v-else>Immagine assente</p>
                        {{ p.Name }}</Link
                    >
                </div>
                <div v-else>
                    <div v-for="p in catalog.Products" :key="p.ID" class="border-t border-zinc-100 p-4 md:hidden">
                        <div class="flex items-center gap-3">
                            <ProductThumbnail :src="thumbnail(p)" :name="p.Name" />
                            <Link :href="detail(p)" class="min-w-0 grow font-semibold wrap-anywhere"
                                >{{ p.Name
                                }}<span class="block text-xs font-normal text-zinc-500"
                                    >{{ p.Model }} ·
                                    {{ p.VariantCount ? p.VariantCount + ' varianti' : 'Semplice' }}</span
                                ></Link
                            >
                            <Link
                                :href="detail(p) + '#shops'"
                                class="inline-flex items-center gap-2 font-semibold text-mare-800"
                                :aria-label="'Negozi associati a ' + p.Name"
                                ><Icon name="users" size="md" />{{ p.Shops.length }}</Link
                            >
                        </div>
                        <div class="mt-3 flex flex-wrap items-end justify-between gap-2 text-xs">
                            <span>Costo<strong class="block text-sm">{{ money(p.Cost, p.Currency) }}</strong></span
                            ><span>Listino<strong class="block text-sm">{{ money(p.List, p.Currency) }}</strong></span
                            ><Badge :variant="p.Stock ? 'primary' : 'secondary'" dot>{{ p.Stock }} pz</Badge>
                        </div>
                    </div>
                    <div class="hidden overflow-x-auto md:block">
                        <table class="w-full text-left text-sm tabular-nums">
                            <thead
                                class="border-y border-zinc-200 bg-zinc-50 text-xs font-medium whitespace-nowrap text-zinc-600"
                            >
                                <tr>
                                    <th class="px-5 py-3">Prodotto</th>
                                    <th v-if="view !== 'prices'" class="hidden px-3 py-3 md:table-cell">
                                        Categoria e marchio
                                    </th>
                                    <th class="px-3 py-3 text-right">Costo</th>
                                    <th class="px-3 py-3 text-right">Listino</th>
                                    <th class="px-3 py-3 text-right">Disponibilità</th>
                                    <th class="px-5 py-3 text-right">Negozi</th>
                                </tr>
                            </thead>
                            <tbody v-for="p in catalog.Products" :key="p.ID" class="border-b border-zinc-100">
                                <tr class="hover:bg-zinc-50">
                                    <td class="px-5 py-3">
                                        <div class="flex min-w-44 items-center gap-3">
                                            <ProductThumbnail :src="thumbnail(p)" :name="p.Name" />
                                            <Link
                                                :href="detail(p)"
                                                class="font-semibold text-zinc-900 hover:text-mare-800 hover:underline"
                                                >{{ p.Name
                                                }}<span class="mt-1 block text-xs font-normal text-zinc-500"
                                                    >{{ p.Model }} ·
                                                    {{
                                                        p.VariantCount ? p.VariantCount + ' varianti' : 'Semplice'
                                                    }}</span
                                                ></Link
                                            >
                                        </div>
                                    </td>
                                    <td v-if="view !== 'prices'" class="hidden px-3 py-3 md:table-cell">
                                        {{ p.Category || '—'
                                        }}<span class="mt-1 block text-xs text-zinc-500">{{ p.Brand }}</span>
                                    </td>
                                    <td class="px-3 py-3 text-right font-medium whitespace-nowrap">
                                        {{ money(p.Cost, p.Currency) }}
                                    </td>
                                    <td class="px-3 py-3 text-right whitespace-nowrap">
                                        {{ money(p.List, p.Currency) }}
                                    </td>
                                    <td class="px-3 py-3 text-right">
                                        <Badge :variant="p.Stock ? 'primary' : 'secondary'" dot>{{ p.Stock }} pz</Badge>
                                    </td>
                                    <td class="px-5 py-3 text-right">
                                        <Link
                                            class="inline-flex items-center gap-2 font-semibold text-mare-800 hover:underline"
                                            :href="detail(p) + '#shops'"
                                            :aria-label="'Negozi associati a ' + p.Name"
                                            ><Icon name="users" size="md" />{{ p.Shops.length }}</Link
                                        >
                                    </td>
                                </tr>
                                <tr v-if="view === 'prices' && p.VariantCount">
                                    <td colspan="5" class="px-5 pb-3 text-xs">
                                        <Link class="font-semibold text-mare-800" :href="detail(p) + '#variants'"
                                            >Consulta costi e listini delle {{ p.VariantCount }} varianti →</Link
                                        >
                                    </td>
                                </tr>
                            </tbody>
                        </table>
                    </div>
                </div>
                <footer class="flex items-center justify-between gap-2 px-5 py-4 text-xs text-zinc-500">
                    Pagina {{ f.page }} · {{ catalog.Products.length }} risultati in pagina
                    <div class="flex gap-4 font-medium text-mare-800">
                        <Link v-if="f.page > 1" :href="list(f.page - 1)">← Precedente</Link
                        ><Link v-if="catalog.More" :href="list(f.page + 1)">Successiva →</Link>
                    </div>
                </footer>
            </section>
        </template>
    </template>
</template>
