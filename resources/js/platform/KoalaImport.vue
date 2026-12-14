<script setup lang="ts">
import { computed, ref, onUnmounted } from 'vue';
import Card from '../components/Card.vue';
import Button from '../components/Button.vue';
import type { Catalog } from './types';
const props = defineProps<{ catalog: Catalog }>();
const catalog = ref(props.catalog),
    source = computed(() => catalog.value.Preview);
const profile = ref(props.catalog.Filters.supplier),
    tab = ref(
        ['categories', 'brands', 'colors'].includes(props.catalog.Filters.category)
            ? props.catalog.Filters.category
            : 'products',
    ),
    brand = ref(0),
    page = ref(1),
    query = ref(''),
    detail = ref(0);
const selected = ref<number[]>([]),
    brands = ref<number[]>([]),
    category = ref(0),
    groupMode = ref(false);
const groups: Record<string, string> = {
    cover: 'Copertina',
    gallery: 'Galleria',
    variant: 'Varianti',
    logo: 'Logo del marchio',
};
const images = ref(Object.keys(groups)),
    omit = ref<Record<number, string[]>>({});
const names: Record<string, string> = {
    categories: 'Categorie',
    brands: 'Marchi',
    colors: 'Colori',
    scan: 'Lettura prodotti',
    photos: 'Miniature',
    select: 'Prodotti selezionati',
    full: 'Riallineamento completo',
};
const loading = ref(false),
    message = ref('');
const jobs = computed(() => catalog.value.Imports?.filter((j) => j.Supplier === profile.value) ?? []);
const busy = computed(() => jobs.value.some((j) => j.Status === 'In attesa o in corso'));
const count = computed(() =>
    groupMode.value
        ? (source.value?.Brands?.filter((b) => brands.value.includes(b.ID)).reduce((n, b) => n + b.Count, 0) ?? 0)
        : selected.value.length,
);
const list = computed(() =>
    tab.value === 'categories'
        ? source.value?.Categories
        : tab.value === 'brands'
          ? source.value?.Manufacturers
          : source.value?.Colors,
);
const terms = computed(() => list.value?.filter((t) => t.Name.toLowerCase().includes(query.value.toLowerCase())) ?? []);
function reset() {
    selected.value = [];
    brands.value = [];
    omit.value = {};
    category.value = 0;
    detail.value = 0;
}
let sequence = 0;
async function refresh() {
    const ticket = ++sequence;
    const params = new URLSearchParams({
        view: 'imports',
        supplier: profile.value,
        page: String(page.value),
        category: tab.value,
    });
    if (brand.value) params.set('brand', String(brand.value));
    if (detail.value) params.set('id', String(detail.value));
    if (query.value && tab.value === 'products') params.set('q', query.value);
    loading.value = true;
    try {
        const res = await fetch('/catalog?' + params, { headers: { 'X-Inertia': 'true' } });
        if (!res.ok) throw Error();
        const next: Catalog = (await res.json()).props.report.Catalog;
        if (ticket !== sequence) return;
        if (next.Filters.supplier !== profile.value) throw Error();
        if (next.Preview?.Scan !== source.value?.Scan) reset();
        catalog.value = next;
        message.value = '';
    } catch {
        if (ticket === sequence) message.value = 'Lettura non riuscita. Aggiorna il pannello.';
    } finally {
        if (ticket === sequence) loading.value = false;
    }
}
const timer = setInterval(() => {
    if (busy.value && !loading.value) void refresh();
}, 4500);
onUnmounted(() => {
    clearInterval(timer);
    sequence++;
});
function open(section: string) {
    tab.value = section;
    query.value = '';
    brand.value = 0;
    search();
}
function search() {
    page.value = 1;
    detail.value = 0;
    void refresh();
}
function show(id: number) {
    detail.value = detail.value === id ? 0 : id;
    void refresh();
}
function toggle(key: string) {
    const id = detail.value;
    const excluded = omit.value[id] ?? [];
    omit.value[id] = excluded.includes(key) ? excluded.filter((x) => x !== key) : [...excluded, key];
}
async function enqueue(mode: string, offset = 0) {
    if (loading.value || busy.value || catalog.value.Filters.supplier !== profile.value) return;
    const selection: Record<string, unknown> = { Mode: mode };
    if (mode === 'select') {
        if (
            !count.value ||
            !window.confirm(
                'Pubblicare ' +
                    count.value +
                    ' prodotti nel catalogo centrale? Gli altri prodotti resteranno invariati.',
            )
        )
            return;
        Object.assign(selection, {
            Scan: source.value?.Scan,
            Products: groupMode.value ? [] : selected.value,
            Brands: groupMode.value ? brands.value : [],
            Images: images.value,
            Category: category.value,
            Omit: Object.fromEntries(Object.entries(omit.value).filter(([id]) => selected.value.includes(Number(id)))),
        });
    } else if (mode === 'photos')
        Object.assign(selection, { Scan: source.value?.Scan, Products: [detail.value], Offset: offset });
    else if (mode === 'full') {
        if (
            !window.confirm(
                'Riallineare tutto il catalogo' +
                    ' ignorando i filtri? I prodotti assenti saranno ritirati dai negozi.',
            )
        )
            return;
    } else if (
        mode !== 'scan' &&
        !window.confirm('Aggiornare ' + names[mode].toLowerCase() + ' nel catalogo centrale?')
    )
        return;
    loading.value = true;
    try {
        const res = await fetch('/catalog', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json', 'X-Platform-Confirm': 'publish' },
            body: JSON.stringify({ Import: true, Supplier: profile.value, Selection: selection }),
        });
        if (!res.ok) throw Error();
        if (mode === 'select' || mode === 'full') reset();
        await refresh();
    } catch {
        message.value = 'Operazione non confermata. Aggiorna la lista e verifica la selezione.';
        loading.value = false;
    }
}
</script>
<template>
    <div class="grid gap-5 text-sm">
        <Card title="Importazioni Koala">
            <p v-if="!catalog.Feeds?.length">Nessun profilo abilitato.</p>
            <template v-else>
                <div class="flex flex-wrap items-center gap-3">
                    <label v-if="catalog.Feeds.length > 1"
                        >Sorgente
                        <select
                            v-model="profile"
                            class="form-field"
                            :disabled="loading"
                            @change="
                                reset();
                                open('products');
                            "
                        >
                            <option v-for="name in catalog.Feeds" :key="name">{{ name }}</option>
                        </select></label
                    >
                    <Button variant="secondary" :disabled="loading" @click="refresh">Aggiorna</Button>
                    <span v-if="busy" role="status">Operazione in coda o in corso…</span>
                    <span v-else-if="jobs.length" role="status"
                        >{{ names[jobs[0].Mode] }} · {{ jobs[0].Status }} · {{ jobs[0].Processed }}</span
                    >
                </div>
                <p role="alert" class="text-red-700">{{ message }}</p>
                <nav class="mt-4 flex flex-wrap gap-2">
                    <Button
                        v-for="key in ['categories', 'brands', 'colors', 'products']"
                        :key="key"
                        :variant="tab === key ? 'primary' : 'secondary'"
                        :disabled="loading"
                        @click="open(key)"
                        >{{ names[key] ?? 'Prodotti e immagini' }}</Button
                    >
                </nav>
            </template>
        </Card>
        <template v-if="source && profile === catalog.Filters.supplier">
            <Card v-if="tab !== 'products'" :title="names[tab]">
                <div class="flex flex-wrap items-center gap-3">
                    <Button :disabled="busy || loading" @click="enqueue(tab)"
                        >Importa {{ names[tab].toLowerCase() }} da Koala</Button
                    >
                    <select v-if="tab === 'colors'" v-model="brand" class="form-field" @change="search">
                        <option :value="0">Tutti i marchi</option>
                        <option v-for="b in source.Manufacturers" :key="b.ID" :value="b.ID">{{ b.Name }}</option>
                    </select>
                    <input
                        v-model="query"
                        type="search"
                        class="form-field"
                        placeholder="Cerca nel catalogo centrale"
                        @input="page = 1"
                    />
                    <span>{{ terms.length }} risultati</span>
                </div>
                <p class="my-3 text-zinc-500">
                    L’importazione aggiorna l’intero elenco del profilo. I filtri servono per consultare i dati già
                    importati.
                </p>
                <div
                    v-for="row in terms.slice((page - 1) * 50, page * 50)"
                    :key="row.ID"
                    class="flex flex-wrap items-center gap-3 border-t border-zinc-100 py-2"
                >
                    <span>#{{ row.ID }}</span><strong>{{ row.Name }}</strong>
                    <span v-if="row.Category"
                        >{{
                            row.Category.parent_id
                                ? 'In ' + source.Categories?.find((c) => c.ID === row.Category?.parent_id)?.Name
                                : 'Radice'
                        }}
                        · {{ row.Category.active ? 'Attiva' : 'Disattivata' }}</span
                    >
                    <template v-if="tab === 'colors'"
                        ><span
                            >{{ source.Manufacturers?.find((b) => b.ID === row.Brand)?.Name ?? '#' + row.Brand }} ·
                            {{ row.Code }}</span
                        ><span v-for="hex in row.Hex" :key="hex" class="flex items-center gap-1"
                            ><span class="size-5 rounded-full border" :style="{ backgroundColor: hex }"></span
                            >{{ hex }}</span
                        ></template
                    >
                    <Button
                        v-if="tab === 'brands'"
                        variant="secondary"
                        @click="
                            tab = 'products';
                            brand = row.ID;
                            query = '';
                            search();
                        "
                        >Vedi prodotti</Button
                    >
                </div>
                <div v-if="terms.length > 50" class="flex gap-2">
                    <Button :disabled="page === 1" @click="page--">Indietro</Button
                    ><Button :disabled="page * 50 >= terms.length" @click="page++">Avanti</Button>
                </div>
            </Card>
            <template v-else>
                <Card title="Prodotti e immagini">
                    <div class="flex flex-wrap items-center gap-3">
                        <Button :disabled="loading || busy" @click="enqueue('scan')">Leggi prodotti da Koala</Button>
                        <span
                            >La lettura prepara l’anteprima senza pubblicare. Una nuova lettura azzera la
                            selezione.</span
                        >
                    </div>
                    <template v-if="source.Scan">
                        <div class="my-4 flex gap-5">
                            <label
                                ><input v-model="groupMode" type="radio" :value="false" @change="reset" /> Singoli
                                prodotti</label
                            ><label
                                ><input v-model="groupMode" type="radio" :value="true" @change="reset" /> Marchi
                                interi</label
                            >
                        </div>
                        <div v-if="groupMode" class="grid gap-3 sm:grid-cols-3">
                            <label v-for="b in source.Brands" :key="b.ID"
                                ><input v-model="brands" type="checkbox" :value="b.ID" /> {{ b.Name }} ·
                                {{ b.Count }} prodotti</label
                            >
                        </div>
                        <template v-else>
                            <form class="flex flex-wrap items-center gap-3" @submit.prevent="search">
                                <select v-model="brand" class="form-field" @change="search">
                                    <option :value="0">Tutti i marchi</option>
                                    <option v-for="b in source.Brands" :key="b.ID" :value="b.ID">
                                        {{ b.Name }} ({{ b.Count }})
                                    </option>
                                </select>
                                <input
                                    v-model="query"
                                    type="search"
                                    maxlength="100"
                                    placeholder="Codice, SKU, ID o nome"
                                    class="form-field"
                                />
                                <Button type="submit" variant="secondary">Cerca</Button>
                                <Button
                                    variant="secondary"
                                    @click="
                                        selected = [
                                            ...new Set([...selected, ...(source.Products ?? []).map((p) => p.ID)]),
                                        ]
                                    "
                                    >Seleziona pagina</Button
                                >
                            </form>
                            <p class="my-3 text-zinc-500">{{ source.Total }} prodotti · Pagina {{ page }}</p>
                            <div v-for="p in source.Products" :key="p.ID" class="border-t border-zinc-200 py-3">
                                <div class="flex flex-wrap items-center gap-3">
                                    <label class="flex flex-1 items-center gap-3 font-medium"
                                        ><input v-model="selected" type="checkbox" :value="p.ID" />{{ p.Model }} ·
                                        {{ p.Name }}</label
                                    >
                                    <span
                                        >{{ source.Brands?.find((b) => b.ID === p.Brand)?.Name }} ·
                                        {{ p.Variants }} varianti</span
                                    ><strong>{{ p.Cost }} {{ p.Currency }}</strong>
                                    <Button variant="secondary" :disabled="!p.Photos || loading" @click="show(p.ID)"
                                        >{{ p.Photos }} immagini</Button
                                    >
                                </div>
                                <div v-if="detail === p.ID && !loading" class="my-3 rounded-xl bg-zinc-50 p-4">
                                    <div class="flex flex-wrap gap-2">
                                        <Button
                                            v-for="n in Math.ceil(p.Photos / 12)"
                                            :key="n"
                                            variant="secondary"
                                            :disabled="busy"
                                            @click="enqueue('photos', (n - 1) * 12)"
                                            >Carica miniature {{ (n - 1) * 12 + 1 }}–{{
                                                Math.min(n * 12, p.Photos)
                                            }}</Button
                                        >
                                    </div>
                                    <div class="mt-3 grid gap-3 md:grid-cols-3">
                                        <label
                                            v-for="pic in source.Photos"
                                            :key="pic.Key"
                                            class="flex items-center gap-2 break-all"
                                        >
                                            <input
                                                type="checkbox"
                                                :checked="images.includes(pic.Group) && !omit[p.ID]?.includes(pic.Key)"
                                                :disabled="!images.includes(pic.Group)"
                                                @change="toggle(pic.Key)"
                                            />
                                            <img
                                                v-if="source.Thumbnails?.[pic.Key]"
                                                :src="'data:image/png;base64,' + source.Thumbnails[pic.Key]"
                                                alt=""
                                                class="size-20 object-contain"
                                            />
                                            {{ pic.Label }} · {{ pic.Path }}</label
                                        >
                                    </div>
                                </div>
                            </div>
                            <div class="flex gap-2">
                                <Button
                                    variant="secondary"
                                    :disabled="page === 1 || loading"
                                    @click="
                                        page--;
                                        detail = 0;
                                        refresh();
                                    "
                                    >Indietro</Button
                                ><Button
                                    variant="secondary"
                                    :disabled="page * 20 >= source.Total || loading"
                                    @click="
                                        page++;
                                        detail = 0;
                                        refresh();
                                    "
                                    >Avanti</Button
                                >
                            </div>
                        </template>
                    </template>
                </Card>
                <Card v-if="source.Scan" title="Pubblica la selezione">
                    <div class="flex flex-wrap items-center gap-4">
                        <label v-for="(label, key) in groups" :key="key"
                            ><input type="checkbox" v-model="images" :value="key" /> {{ label }}</label
                        >
                    </div>
                    <p class="my-3 text-zinc-500">
                        Se disattivi un gruppo di immagini, quelle già presenti restano disponibili. Puoi importare le
                        schede anche senza foto.
                    </p>
                    <label
                        >Categoria
                        <select class="form-field" v-model="category">
                            <option :value="0">Mantieni la categoria del profilo o della scheda</option>
                            <option v-for="c in source.Categories" :key="c.ID" :value="c.ID">
                                {{ c.Name }} · #{{ c.ID }}
                            </option>
                        </select></label
                    >
                    <div class="mt-4 flex flex-wrap gap-3">
                        <Button :disabled="!count || loading || busy" @click="enqueue('select')"
                            >Importa {{ count }} prodotti</Button
                        ><Button variant="secondary" @click="reset">Azzera selezione</Button>
                    </div>
                </Card>
                <details class="surface-frame p-5">
                    <summary class="cursor-pointer font-semibold">Riallineamento completo del profilo</summary>
                    <p class="my-3">
                        Ignora la selezione e importa tutti i prodotti e le immagini. Ritira i prodotti assenti dalla
                        sorgente.
                    </p>
                    <Button :disabled="busy || loading" @click="enqueue('full')">Riallinea tutto</Button>
                </details>
            </template>
            <Card title="Ultime operazioni"
                ><p v-for="(job, index) in jobs" :key="index" class="border-b border-zinc-100 py-2">
                    {{ job.Created }} UTC · {{ names[job.Mode] }} · {{ job.Status }} · {{ job.Processed }}
                </p></Card
            >
        </template>
    </div>
</template>
