<script setup lang="ts">
import { Head, Link, router, useForm } from '@inertiajs/vue3';
import { computed, ref, onMounted, onUnmounted } from 'vue';
import Alert from '../../../components/Alert.vue';
import Card from '../../../components/Card.vue';
import Button from '../../../components/Button.vue';
import PageHeader from '../../../components/PageHeader.vue';
import type { CatalogReferences } from '../../../types/catalog';

type Source = {
    name: string;
    active: boolean;
    catalog: boolean;
    stock: boolean;
    settings: { contact: string; email: string; phone: string; notes: string };
};
type Brand = {
    code: string;
    name: string;
    brand_id: number | null;
    category_id: number | null;
    excluded: boolean;
    rules: string[];
};
type Options = {
    brand: string;
    tax_id: number;
    query: string;
    filter: string;
    fields: string[];
    ids: number[];
    limit: number;
    force: boolean;
    restore: number;
};
type Run = {
    id: number;
    actor: number;
    state: string;
    operation: string;
    options: Options;
    cursor: number;
    total: number;
    message: string;
    created_at: string;
    updated_at: string;
};
type State = {
    ID: number;
    Name: string;
    Model: string;
    Description: string;
    Packs: number;
    Variants: Record<string, { Price: number; Stock: number }>;
};
type Change = { item_id: number; state: string; message: string; before_data: State; after_data: State };
type Entry = {
    id: number;
    name: string;
    model: string;
    brand: string;
    reason: string;
    excluded: boolean;
    missing: boolean;
    problem: string;
    linked: number | null;
    variants: number;
};
type Profile = {
    id: number;
    operation: string;
    name: string;
    options: Options;
    frequency: number;
    automatic: boolean;
    next_at: string;
};
type Product = {
    id: number;
    data: {
        Model: string;
        Name: string;
        Description: string;
        Packs: number;
        Weight: string;
        Images: string[];
        Variants: { SKU: string; Color: string; Size: string; Net: number; EAN: string }[];
    };
};
const props = defineProps<{
    sources: Source[];
    brands: Brand[];
    filters: { brand: string; q: string; filter: string; tab: string; page: number };
    references: CatalogReferences;
    counts: { Products: number; Linked: number; Issues: number; Variants: number; Missing: number };
    runs: Run[];
    run?: Run;
    changes?: Change[];
    items?: Entry[];
    total?: number;
    profiles: Profile[];
    offers?: Record<string, { net: number | null; stock: number | null }>;
    item?: Product;
    local?: State;
    links?: { protected: string[] }[];
}>();
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import labels from '../../../../translations/ui/suppliers.json';
const tr = useInterfaceLanguage(labels);
const path = '/admin/suppliers';
const tabs: Record<string, string> = {
    overview: tr('Overview'),
    settings: 'Configurazione',
    brands: tr('Brands'),
    catalog: tr('Catalogue'),
    import: tr('Imports'),
    prices: tr('Prices'),
    stock: 'Giacenze',
    images: tr('Images'),
    schedule: 'Pianificazioni',
    history: 'Registro',
};
const ops: Record<string, string> = {
    brands: 'Aggiorna marchi',
    diagnostics: tr('Verify connection'),
    catalog: 'Acquisisci catalogo',
    import: tr('Import products'),
    reconcile: 'Riconcilia prodotti',
    stock: 'Aggiorna giacenze',
    prices: 'Carica listino',
    refresh: 'Applica prezzi acquisiti',
    images: 'Recupera immagini',
    descriptions: 'Aggiorna descrizioni',
    restore: 'Ripristina valori',
};
const fields: Record<string, string> = {
    name: tr('Name'),
    description: tr('Description'),
    variants: 'Nuove varianti',
    prices: tr('Prices'),
    packs: 'Confezioni',
    stock: 'Giacenze',
    images: tr('Images'),
};
const statuses: Record<string, string> = {
    queued: tr('Queued'),
    previewing: 'Analisi',
    review: tr('Approval required'),
    applying: 'In esecuzione',
    partial: 'Parziale',
    failed: tr('Error'),
    cancelled: tr('Cancelled'),
    completed: tr('Completed'),
    applied: 'Applicato',
    ready: 'Da applicare',
    warning: tr('To check'),
    error: 'Anomalia',
    unchanged: 'Invariato',
};
const status = (s: string) => statuses[s] ?? (s.startsWith('paused') ? 'In pausa' : s);
const tab = computed(() => props.filters.tab);
const source = computed(() => props.sources[0]);
const query = ref(props.filters.q);
const filter = ref(props.filters.filter);
const brand = ref(props.filters.brand);
const selected = ref<number[]>([]);
const protectedFields = ref(props.links?.[0]?.protected ?? []);
const operation = ref(['stock', 'prices', 'images'].includes(tab.value) ? tab.value : 'import');
const selectedFields = ref(Object.keys(fields));
const tax = ref(0),
    limit = ref(0),
    force = ref(false),
    frequency = ref(0),
    automatic = ref(false),
    profileName = ref('');
const file = ref<File | null>(null);
const options = computed<Options>(() => ({
    brand: brand.value,
    tax_id: tax.value,
    query: query.value,
    filter: filter.value,
    fields: selectedFields.value,
    ids: selected.value,
    limit: limit.value,
    force: force.value,
    restore: 0,
}));
const config = useForm({
    action: 'settings',
    name: source.value?.name ?? 'Camac',
    active: source.value?.active ?? true,
    settings: source.value?.settings ?? { contact: '', email: '', phone: '', notes: '' },
    token: '',
    stock_token: '',
});
const form = useForm({ action: '' });
function post(action: string, data: Record<string, unknown> = {}) {
    if (form.processing) return;
    form.transform(() => ({ action, ...data })).post(path, { preserveState: 'errors', preserveScroll: false });
}
function start(op: string, opts = options.value, upload: File | null = null) {
    post('start', { operation: op, options: opts, ...(upload ? { file: upload } : {}) });
}
function search() {
    router.get(path, { tab: 'catalog', q: query.value, brand: brand.value, filter: filter.value });
}
function href(name: string, page = 1) {
    const q = new URLSearchParams({ tab: name, page: String(page) });
    if (name === 'catalog') {
        q.set('q', query.value);
        q.set('filter', filter.value);
        q.set('brand', brand.value);
    }
    if (name === 'history' && props.run) {
        q.set('run', String(props.run.id));
        q.set('filter', filter.value);
    }
    return path + '?' + q;
}
function editProfile(p: Profile) {
    operation.value = p.operation;
    profileName.value = p.name;
    frequency.value = p.frequency;
    automatic.value = p.automatic;
    brand.value = p.options.brand;
    filter.value = p.options.filter;
    selectedFields.value = [...p.options.fields];
    limit.value = p.options.limit;
    tax.value = p.options.tax_id;
    selected.value = [...p.options.ids];
    query.value = p.options.query;
    force.value = false;
    file.value = null;
}
function mapBrand(b: Brand) {
    post('brand', { brand: b.code, local: b.brand_id, category: b.category_id, excluded: b.excluded, fields: b.rules });
}
const mappings = ref(
    props.brands.map((b) => ({
        ...b,
        rules: b.rules ?? [],
        brand_id:
            b.brand_id ??
            props.references.brands.find((c) => c.name.toLowerCase() === b.name.toLowerCase())?.id ??
            null,
    })),
);
const running = (s: string) => ['queued', 'previewing', 'applying'].includes(s);
const date = (value: string) => new Date(value).toLocaleString('it-IT');
const price = (n?: number) =>
    n === undefined ? '—' : (n / 100).toLocaleString('it-IT', { style: 'currency', currency: 'EUR' });
const count = (n: number) => n.toLocaleString('it-IT');
const summary = computed(
    () =>
        [
            ['Prodotti acquisiti', props.counts.Products],
            [tr('Variants'), props.counts.Variants],
            ['Collegati', props.counts.Linked],
            ['Anomalie', props.counts.Issues],
            ['Fuori catalogo', props.counts.Missing],
        ] as const,
);
let timer: ReturnType<typeof setInterval>;
onMounted(() => {
    timer = setInterval(() => {
        if (
            !document.hidden &&
            !form.processing &&
            (props.runs.some((r) => running(r.state)) || (props.run && running(props.run.state)))
        )
            router.reload({ only: ['runs', 'run', 'changes', 'counts', 'total'] });
    }, 4000);
});
onUnmounted(() => clearInterval(timer));
</script>
<template>
    <Head title="Fornitori · Camac" />
    <div class="suppliers grid min-w-0 gap-5 text-sm text-zinc-800">
        <PageHeader
            :title="source?.name ?? tr('Fornitori', 'Suppliers')"
            description="Catalogo centrale · Camac · API Magento · CMC-"
        >
            <template #badges
                ><span
                    class="rounded-full px-3 py-1 text-xs font-medium"
                    :class="source?.active ? 'bg-emerald-50 text-emerald-800' : 'bg-amber-50 text-amber-900'"
                    >{{ source?.active ? tr('Active') : source ? tr('Suspended') : tr('To set up') }}</span
                ></template
            >
            <template #actions
                ><Button
                    v-if="source?.active"
                    variant="secondary"
                    :disabled="form.processing"
                    @click="start('diagnostics')"
                    >{{ tr('Verify connection') }}</Button
                >
                <Link class="primary" :href="path + '?tab=' + (source ? 'import' : 'settings')">{{
                    source ? 'Nuova operazione' : 'Aggiungi Camac'
                }}</Link></template
            >
        </PageHeader>
        <nav class="flex flex-wrap gap-1 border-b border-zinc-200" :aria-label="tr('Fornitori', 'Suppliers')">
            <Link
                v-for="(label, key) in tabs"
                :key="key"
                :href="path + '?tab=' + key"
                class="border-b-2 px-3 py-2.5 font-medium"
                :class="
                    tab === key ? 'border-mare-600 text-mare-800' : 'border-transparent text-zinc-600 hover:bg-zinc-100'
                "
                >{{ label }}</Link
            >
        </nav>
        <Alert v-if="form.hasErrors || config.hasErrors" tone="error">
            {{ Object.values(form.errors)[0] ?? Object.values(config.errors)[0] }}
        </Alert>
        <Card
            v-if="tab === 'settings'"
            title="Connessione e anagrafica"
            description="Gli indirizzi dei servizi Camac sono predefiniti. Lascia vuoti i token per conservare quelli salvati."
        >
            <form
                class="grid gap-4 md:grid-cols-2"
                @submit.prevent="config.post(path, { onSuccess: () => config.reset('token', 'stock_token') })"
            >
                <label>Nome fornitore<input v-model="config.name" required maxlength="150" /></label>
                <label>Referente<input v-model="config.settings.contact" /></label>
                <label>{{ tr('Email') }}<input v-model="config.settings.email" type="email" /></label>
                <label>{{ tr('Phone') }}<input v-model="config.settings.phone" /></label>
                <label
                    >Token catalogo<input
                        v-model="config.token"
                        type="password"
                        autocomplete="new-password"
                        :placeholder="source?.catalog ? tr('Configured') : 'Token API'"
                /></label>
                <label
                    >Token disponibilità<input
                        v-model="config.stock_token"
                        type="password"
                        autocomplete="new-password"
                        :placeholder="source?.stock ? tr('Configured') : 'Usa il token catalogo'"
                /></label>
                <label class="md:col-span-2">Note interne<textarea v-model="config.settings.notes" rows="3" /></label>
                <label class="inline"><input v-model="config.active" type="checkbox" />Fornitore attivo</label>
                <Button type="submit" :disabled="config.processing">Salva configurazione</Button>
            </form>
        </Card>
        <Card
            v-else-if="!source"
            title="Configura il primo fornitore"
            description="Collega Camac per consultare i marchi e acquisire le schede. Puoi caricare listini e disponibilità anche da file."
        />
        <template v-else>
            <template v-if="tab === 'overview'">
                <div class="grid grid-cols-2 gap-3 lg:grid-cols-5">
                    <Card v-for="[title, value] in summary" :key="title"
                        ><span class="text-xs font-medium text-zinc-500">{{ title }}</span
                        ><strong class="text-2xl tabular-nums">{{ count(value) }}</strong></Card
                    >
                </div>
                <Card
                    title="Operazioni rapide"
                    description="I dati acquisiti restano nel catalogo del fornitore fino alla conferma delle modifiche."
                >
                    <div class="flex flex-wrap gap-2">
                        <Button variant="secondary" @click="start('brands')">Aggiorna marchi</Button
                        ><Link
                            v-for="key in ['brands', 'catalog', 'prices', 'stock', 'images']"
                            :key="key"
                            class="secondary"
                            :href="path + '?tab=' + key"
                            >{{ tabs[key] }}</Link
                        >
                    </div>
                </Card></template
            >
            <Card
                v-if="tab === 'brands'"
                title="Associazioni dei marchi"
                description="Controlla i suggerimenti per nome e salva prima di acquisire il catalogo."
            >
                <template #actions><Button @click="start('brands')">Aggiorna marchi</Button></template>
                <div class="overflow-x-auto">
                    <table>
                        <thead>
                            <tr>
                                <th>Camac</th>
                                <th>Marchio centrale</th>
                                <th>{{ tr('Category') }}</th>
                                <th>Escludi</th>
                                <th>Operazioni</th>
                            </tr>
                        </thead>
                        <tbody>
                            <tr v-for="b in mappings" :key="b.code">
                                <td>
                                    <strong>{{ b.name }}</strong>
                                    <div>{{ b.code }}</div>
                                </td>
                                <td>
                                    <select v-model="b.brand_id" aria-label="Marchio centrale">
                                        <option :value="null">Da associare</option>
                                        <option v-for="c in references.brands" :key="c.id" :value="c.id">
                                            {{ c.name }}
                                        </option>
                                    </select>
                                </td>
                                <td>
                                    <select v-model="b.category_id" :aria-label="tr('Category')">
                                        <option :value="null">{{ tr('No selection') }}</option>
                                        <option v-for="c in references.categories" :key="c.id" :value="c.id">
                                            {{ c.name }}
                                        </option>
                                    </select>
                                </td>
                                <td><input v-model="b.excluded" type="checkbox" aria-label="Escludi" /></td>
                                <td>
                                    <div class="flex gap-2">
                                        <Button size="sm" @click="mapBrand(b)">{{ tr('Save') }}</Button
                                        ><Button
                                            size="sm"
                                            variant="secondary"
                                            :disabled="b.excluded"
                                            @click="start('catalog', { ...options, brand: b.code })"
                                            >Acquisisci</Button
                                        >
                                    </div>
                                    <details>
                                        <summary>Campi autorizzati · tutti se vuoto</summary>
                                        <label v-for="(label, k) in fields" :key="k" class="inline"
                                            ><input v-model="b.rules" type="checkbox" :value="k" />{{ label }}</label
                                        >
                                    </details>
                                </td>
                            </tr>
                        </tbody>
                    </table>
                </div>
                <Link class="text-mare-800 underline" href="/admin/catalog/brands">Gestisci marchi centrali</Link>
            </Card>
            <template v-if="tab === 'catalog'">
                <Card v-if="item" :title="item.data.Name" :description="item.data.Model">
                    <template #actions
                        ><Link :href="href('catalog')" class="secondary">Torna ai risultati</Link></template
                    >
                    <div class="grid gap-5 md:grid-cols-2">
                        <div>
                            <div class="flex gap-2 overflow-x-auto pb-2">
                                <a
                                    v-for="(image, index) in item.data.Images"
                                    :key="image"
                                    :href="path + '/image?item=' + item.id + '&position=' + index"
                                    target="_blank"
                                    rel="noopener"
                                    ><img
                                        class="h-28 w-28 max-w-none rounded-lg border border-zinc-100 object-contain"
                                        loading="lazy"
                                        :alt="item.data.Name"
                                        :src="path + '/image?item=' + item.id + '&position=' + index"
                                /></a>
                            </div>
                            <strong>Camac · confezione {{ item.data.Packs }}</strong>
                            <p class="whitespace-pre-line">{{ item.data.Description }}</p>
                        </div>
                        <div>
                            <strong>{{ local?.ID ? local.Name : 'Ancora da importare' }}</strong>
                            <p>{{ local?.Description }}</p>
                            <Link
                                v-if="local?.ID"
                                class="text-mare-800 underline"
                                :href="'/admin/catalog/products/' + local.ID"
                                >Apri nel catalogo centrale</Link
                            >
                        </div>
                    </div>
                    <div v-if="links?.length" class="flex flex-wrap items-center gap-3">
                        <strong>Proteggi</strong
                        ><label v-for="(label, k) in fields" :key="k" class="inline"
                            ><input v-model="protectedFields" type="checkbox" :value="k" />{{ label }}</label
                        ><Button size="sm" @click="post('protect', { id: item.id, fields: protectedFields })">{{
                            tr('Save')
                        }}</Button>
                    </div>
                    <div class="overflow-x-auto">
                        <table>
                            <thead>
                                <tr>
                                    <th>SKU</th>
                                    <th>{{ tr('Colour') }}</th>
                                    <th>Taglia</th>
                                    <th>EAN</th>
                                    <th>Netto Camac</th>
                                    <th>{{ tr('Central price') }}</th>
                                    <th>Giacenza Camac</th>
                                    <th>Giacenza centrale</th>
                                </tr>
                            </thead>
                            <tbody>
                                <tr v-for="v in item.data.Variants" :key="v.SKU">
                                    <td>{{ v.SKU }}</td>
                                    <td>{{ v.Color }}</td>
                                    <td>{{ v.Size }}</td>
                                    <td>{{ v.EAN }}</td>
                                    <td>{{ ((offers?.[v.SKU]?.net ?? v.Net) / 10000).toFixed(4) }} €</td>
                                    <td>{{ price(local?.Variants[v.SKU]?.Price) }}</td>
                                    <td>{{ offers?.[v.SKU]?.stock ?? '—' }}</td>
                                    <td>{{ local?.Variants[v.SKU]?.Stock ?? '—' }}</td>
                                </tr>
                            </tbody>
                        </table>
                    </div></Card
                >
                <Card v-else title="Catalogo del fornitore" :description="(total ?? 0) + ' risultati'">
                    <form class="flex flex-wrap items-end gap-3" @submit.prevent="search">
                        <label class="grow"
                            >{{ tr('Search') }}<input v-model="query" placeholder="Modello, nome o SKU"
                        /></label>
                        <label
                            >{{ tr('Brand')
                            }}<select v-model="brand">
                                <option value="">{{ tr('All items') }}</option>
                                <option v-for="b in brands" :key="b.code" :value="b.code">{{ b.name }}</option>
                            </select></label
                        >
                        <label
                            >{{ tr('Status')
                            }}<select v-model="filter">
                                <option value="">{{ tr('All items') }}</option>
                                <option value="new">Nuovi</option>
                                <option value="linked">Collegati</option>
                                <option value="modified">Riacquisiti</option>
                                <option value="excluded">Esclusi</option>
                                <option value="issues">Anomalie</option>
                                <option value="missing">Fuori catalogo</option>
                            </select></label
                        >
                        <Button type="submit">{{ tr('Filter') }}</Button>
                    </form>
                    <div class="overflow-x-auto">
                        <table>
                            <thead>
                                <tr>
                                    <th></th>
                                    <th>{{ tr('Product') }}</th>
                                    <th>{{ tr('Brand') }}</th>
                                    <th>{{ tr('Variants') }}</th>
                                    <th>{{ tr('Status') }}</th>
                                    <th></th>
                                </tr>
                            </thead>
                            <tbody>
                                <tr v-for="p in items" :key="p.id">
                                    <td>
                                        <input v-model="selected" type="checkbox" :value="p.id" :aria-label="p.model" />
                                    </td>
                                    <td>
                                        <Link
                                            class="font-semibold text-mare-800 hover:underline"
                                            :href="href('catalog', filters.page) + '&item=' + p.id"
                                            >{{ p.name }}</Link
                                        >
                                        <div class="text-xs">{{ p.model }}</div>
                                    </td>
                                    <td>{{ brands.find((b) => b.code === p.brand)?.name }}</td>
                                    <td>{{ p.variants }}</td>
                                    <td>
                                        {{
                                            p.problem ||
                                            p.reason ||
                                            (p.excluded
                                                ? tr('Excluded')
                                                : p.missing
                                                  ? 'Fuori catalogo'
                                                  : p.linked
                                                    ? tr('Connected')
                                                    : tr('New'))
                                        }}
                                    </td>
                                    <td>
                                        <Button
                                            variant="text"
                                            size="sm"
                                            @click="post('exclude', { id: p.id, excluded: !p.excluded })"
                                            >{{ p.excluded ? tr('Redo') : 'Escludi' }}</Button
                                        >
                                    </td>
                                </tr>
                            </tbody>
                        </table>
                    </div>
                </Card>
            </template>
            <Card
                v-if="!item && ['catalog', 'import', 'prices', 'stock', 'images', 'schedule'].includes(tab)"
                title="Prepara operazione"
                :description="
                    tab === 'catalog'
                        ? selected.length
                            ? selected.length + ' prodotti selezionati'
                            : 'Tutti i risultati del filtro'
                        : 'I nuovi prodotti entrano come bozze. Le varianti assenti conservano la disponibilità precedente.'
                "
            >
                <div class="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
                    <label
                        >{{ tr('Operation')
                        }}<select v-model="operation" @change="file = null">
                            <option
                                v-for="(label, key) in ops"
                                v-show="key !== 'restore'"
                                :key="key"
                                :value="key"
                                :disabled="key === 'restore'"
                            >
                                {{ label }}
                            </option>
                        </select></label
                    >
                    <label v-if="tab !== 'catalog'"
                        >{{ tr('Brand')
                        }}<select v-model="brand">
                            <option value="">Tutti i marchi associati</option>
                            <option v-for="b in brands" :key="b.code" :value="b.code">{{ b.name }}</option>
                        </select></label
                    >
                    <template v-if="operation === 'import'">
                        <label
                            >IVA per i nuovi prodotti<select v-model="tax">
                                <option :value="0">Predefinita del centrale</option>
                                <option v-for="c in references.taxClasses" :key="c.id" :value="c.id">
                                    {{ c.name }}
                                </option>
                            </select></label
                        >
                        <label v-if="tab !== 'catalog'"
                            >Modalità<select v-model="filter">
                                <option value="">Nuovi ed esistenti</option>
                                <option value="new">Solo nuovi</option>
                                <option value="linked">Solo collegati</option>
                            </select></label
                        >
                        <label
                            >Limite di prova · 0 per tutti<input v-model.number="limit" type="number" min="0"
                        /></label>
                    </template>
                    <label v-if="operation === 'prices' || operation === 'stock'"
                        >{{
                            operation === 'prices'
                                ? 'Listino CSV · fino a 192 MB'
                                : 'ZIP Camac · vuoto per usare le API'
                        }}<input
                            :key="operation"
                            type="file"
                            :accept="operation === 'prices' ? '.csv' : '.zip'"
                            @change="file = ($event.target as HTMLInputElement).files?.[0] ?? null"
                    /></label>
                </div>
                <div v-if="operation === 'import'" class="flex flex-wrap gap-4">
                    <label v-for="(label, k) in fields" :key="k" class="inline"
                        ><input v-model="selectedFields" type="checkbox" :value="k" />{{ label }}</label
                    >
                </div>
                <label v-if="['import', 'descriptions'].includes(operation)" class="inline"
                    ><input v-model="force" type="checkbox" />Sostituisci anche testi e confezioni modificati
                    manualmente</label
                >
                <template v-if="tab === 'schedule'">
                    <div class="grid gap-3 md:grid-cols-3">
                        <label
                            >Nome profilo<input v-model="profileName" placeholder="Es. Disponibilità oraria"
                        /></label>
                        <label
                            >Frequenza<select v-model="frequency">
                                <option :value="0">Solo manuale</option>
                                <option :value="60">Ogni ora</option>
                                <option :value="360">Ogni 6 ore</option>
                                <option :value="1440">Giornaliera</option>
                                <option :value="10080">Settimanale</option>
                            </select></label
                        >
                        <label class="inline"
                            ><input v-model="automatic" type="checkbox" />Applica senza anomalie</label
                        >
                    </div>
                    <Button
                        class="self-start"
                        :disabled="
                            !profileName ||
                            form.processing ||
                            force ||
                            ['prices', 'restore', 'reconcile'].includes(operation) ||
                            (operation === 'catalog' && !brand) ||
                            (operation === 'import' && !selectedFields.length)
                        "
                        @click="post('profile', { name: profileName, operation, options, frequency, automatic })"
                        >{{ tr('Save profile') }}</Button
                    >
                    <div
                        v-for="p in profiles"
                        :key="p.id"
                        class="flex flex-wrap items-center gap-3 border-t border-zinc-100 pt-3"
                    >
                        <strong>{{ p.name }}</strong
                        ><span>{{ ops[p.operation] }} · {{ p.frequency ? date(p.next_at) : tr('Manual') }}</span
                        ><Button variant="secondary" size="sm" @click="editProfile(p)">{{ tr('Edit') }}</Button
                        ><Button variant="secondary" size="sm" @click="start(p.operation, p.options)">{{
                            tr('Start [2]')
                        }}</Button
                        ><Button variant="danger-text" size="sm" @click="post('delete', { id: p.id })">{{
                            tr('Delete')
                        }}</Button>
                    </div>
                </template>
                <Button
                    v-else
                    class="self-start"
                    :disabled="
                        !source.active ||
                        form.processing ||
                        (operation === 'prices' && !file) ||
                        (operation === 'catalog' && !brand)
                    "
                    @click="start(operation, options, file)"
                    >{{
                        form.processing
                            ? 'Invio…'
                            : ['catalog', 'diagnostics', 'brands'].includes(operation)
                              ? ops[operation]
                              : 'Prepara anteprima'
                    }}</Button
                >
            </Card>
            <Card
                v-if="run"
                :title="'Lotto #' + run.id + ' · ' + ops[run.operation]"
                :description="status(run.state) + ' · ' + run.message"
            >
                <template #actions><Link class="secondary" :href="path + '?tab=history'">Tutti i lotti</Link></template>
                <progress
                    v-if="running(run.state)"
                    class="w-full accent-teal-700"
                    :value="run.total ? run.cursor : undefined"
                    :max="run.total || 1"
                />
                <div class="flex flex-wrap items-center gap-2">
                    <span v-if="running(run.state)">{{ run.cursor }} {{ run.total ? ' / ' + run.total : '' }}</span>
                    <Button
                        v-if="run.state === 'review' && run.total"
                        :disabled="form.processing"
                        @click="post('confirm', { id: run.id })"
                        >Conferma {{ run.total }} modifiche</Button
                    >
                    <Button v-if="running(run.state)" variant="secondary" @click="post('pause', { id: run.id })">{{
                        tr('Pause')
                    }}</Button>
                    <Button v-if="run.state.startsWith('paused')" @click="post('resume', { id: run.id })">{{
                        tr('Resume')
                    }}</Button>
                    <Button
                        v-if="running(run.state) || run.state.startsWith('paused') || run.state === 'review'"
                        variant="danger-text"
                        @click="post('cancel', { id: run.id })"
                        >{{ tr('Cancel') }}</Button
                    >
                    <Button
                        v-if="
                            ['completed', 'partial'].includes(run.state) &&
                            run.operation !== 'reconcile' &&
                            changes?.length
                        "
                        variant="secondary"
                        @click="start('restore', { ...options, restore: run.id })"
                        >Anteprima ripristino</Button
                    >
                </div>
                <div v-if="total" class="grid gap-2">
                    <details v-for="c in changes" :key="c.item_id" class="rounded-lg border border-zinc-200 p-3">
                        <summary>
                            <strong>{{ c.after_data.Model }}</strong> · {{ status(c.state) }} · {{ c.message }}
                        </summary>
                        <div class="mt-3 grid gap-2 md:grid-cols-2">
                            <div v-for="(v, i) in [c.before_data, c.after_data]" :key="i">
                                <strong>{{ i ? 'Proposta' : tr('Central') }}</strong>
                                <p>{{ v.Name }} · Confezione {{ v.Packs }}</p>
                                <p class="whitespace-pre-line text-xs">{{ v.Description }}</p>
                            </div>
                        </div>
                        <div class="overflow-x-auto">
                            <table>
                                <thead>
                                    <tr>
                                        <th>SKU</th>
                                        <th>{{ tr('Price') }}</th>
                                        <th>{{ tr('Stock') }}</th>
                                    </tr>
                                </thead>
                                <tbody>
                                    <tr v-for="(v, sku) in c.after_data.Variants" :key="sku">
                                        <td>{{ sku }}</td>
                                        <td>{{ price(c.before_data.Variants[sku]?.Price) }} → {{ price(v.Price) }}</td>
                                        <td>{{ c.before_data.Variants[sku]?.Stock ?? '—' }} → {{ v.Stock }}</td>
                                    </tr>
                                </tbody>
                            </table>
                        </div>
                    </details>
                </div>
            </Card>
            <div v-if="total && !item" class="flex items-center justify-between">
                <Link v-if="filters.page > 1" :href="href(tab, filters.page - 1)" class="secondary">{{
                    tr('Previous')
                }}</Link
                ><span>{{ tr('Page') }} {{ filters.page }} · {{ total }} risultati</span
                ><Link
                    v-if="filters.page * (run ? 20 : 25) < total"
                    :href="href(tab, filters.page + 1)"
                    class="secondary"
                    >{{ tr('Next') }}</Link
                >
            </div>
            <Card
                v-if="!run && ['overview', 'history', 'prices', 'images', 'stock'].includes(tab)"
                title="Attività recenti"
            >
                <div v-if="!runs.length" class="text-zinc-500">{{ tr('No registered operation.') }}</div>
                <Link
                    v-for="r in runs.filter((r) => !['stock', 'prices', 'images'].includes(tab) || r.operation === tab)"
                    :key="r.id"
                    class="grid gap-1 border-b border-zinc-100 py-2 hover:text-mare-800 sm:grid-cols-[1fr_auto]"
                    :href="path + '?tab=history&run=' + r.id"
                >
                    <strong>#{{ r.id }} · {{ ops[r.operation] }}</strong
                    ><span :class="['failed', 'partial'].includes(r.state) ? 'text-red-700' : 'text-mare-800'">{{
                        status(r.state)
                    }}</span
                    ><span>{{ r.message }}</span
                    ><span class="text-xs text-zinc-500">{{ date(r.updated_at) }}</span></Link
                >
            </Card>
        </template>
    </div>
</template>
<style scoped>
@reference "../../../../css/app.css";
label {
    @apply grid gap-1.5 text-sm font-medium;
}
label.inline {
    @apply flex items-center gap-2;
}
input:not([type='checkbox']),
select,
textarea {
    @apply min-h-10 w-full min-w-0 rounded-lg border border-zinc-300 bg-white px-3 py-2 font-normal shadow-xs focus:outline-mare-600;
}
input[type='checkbox'] {
    @apply size-4 accent-teal-700;
}
table {
    @apply w-full text-left text-sm;
}
th {
    @apply bg-zinc-50 text-xs font-semibold text-zinc-600;
}
th,
td {
    @apply border-b border-zinc-100 px-3 py-3;
}
summary {
    @apply cursor-pointer;
}
.primary,
.secondary {
    @apply inline-flex min-h-10 items-center rounded-lg border px-4 py-2 text-sm font-medium shadow-xs;
}
.primary {
    @apply border-transparent bg-mare-600 text-white hover:bg-mare-800;
}
.secondary {
    @apply border-zinc-300 bg-white hover:bg-zinc-50;
}
</style>
