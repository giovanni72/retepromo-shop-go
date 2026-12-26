<script setup lang="ts">
import FilterForm from '../../../components/admin/FilterForm.vue';
import FilterActions from '../../../components/admin/FilterActions.vue';
import CategoryPicker from '../../../components/catalog/CategoryPicker.vue';
import Connections, { type SupplierCard } from '../../../components/admin/SupplierConnections.vue';
import BatchControls from '../../../components/admin/SupplierBatchControls.vue';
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
    category_ids: number[];
    excluded: boolean;
    rules: string[];
};
type Options = {
    direct_brand?: number;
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
    retryable: boolean;
    mass_outlet: boolean;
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
    Status: string;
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
    suspension: string;
    id: number;
    operation: string;
    name: string;
    options: Options;
    frequency: number;
    automatic: boolean;
    next_at: string;
    last_success: string | null;
    last_attempt: string | null;
};
type Product = {
    brand: string;
    Missing: boolean;
    id: number;
    data: {
        Model: string;
        Name: string;
        Description: string;
        Packs: number;
        Weight: string;
        Images: string[];
        Variants: {
            SKU: string;
            Color: string;
            Size: string;
            Net: number;
            NetTiers?: Record<string, number>;
            PriceSource?: string;
            EAN: string;
        }[];
    };
};
const props = defineProps<{
    basicBrands: Record<string, string>;
    onlineCatalogs: Record<string, boolean>;
    catalogFiles: Record<string, string>;
    remoteSources: Record<string, { Endpoint: string; Keys: string[] | null }>;
    fileSources: Record<string, { Name: string; Prefix: string; File: string }>;
    sources: Source[];
    connections?: SupplierCard[];
    brands: Brand[];
    filters: { supplier: string; brand: string; q: string; filter: string; tab: string; page: number };
    references: CatalogReferences;
    counts: { Products: number; Linked: number; Issues: number; Variants: number; Missing: number };
    runs: Run[];
    run?: Run;
    changes?: Change[];
    restorable?: boolean;
    items?: Entry[];
    total?: number;
    profiles: Profile[];
    offers?: Record<string, { net: number | null; stock: number | null; source: string; acquired: string }>;
    item?: Product;
    local?: State;
    links?: { protected: string[] }[];
}>();
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import labels from '../../../../translations/ui/suppliers.json';
const tr = useInterfaceLanguage(labels);
// Historical batch messages are stored in Italian. Preserve quantities, SKUs and connector diagnostics.
const logLabels = Object.entries(labels)
    .filter(([key]) => key.startsWith('suppliers.log.'))
    .map(([key, value]) => [typeof value === 'string' ? value : value.it, key as keyof typeof labels] as const);
function message(text: string) {
    if (!text) return '';
    return text
        .replace(/^·\s*/, '')
        .split(' · ')
        .filter(Boolean)
        .map((part) => {
            if (part === '1 SKU assenti') return tr('supplier.access.oneMissing');
            if (part === '1 anomalie') return tr('supplier.access.oneIssue');
            const prefix = part.match(/^\d+ /)?.[0] ?? '';
            const detail = part.slice(prefix.length);
            const entry = logLabels.find(
                ([it]) => detail === it || detail.startsWith(it + ' ') || detail.startsWith(it + ':'),
            );
            return entry ? prefix + tr(entry[1]) + detail.slice(entry[0].length) : part;
        })
        .join(' · ');
}
const path = '/admin/suppliers';
const csvSupplier = computed(() => props.filters.supplier !== 'camac');
const gor = computed(() => ['roly', 'stamina'].includes(props.filters.supplier));
const fileSource = computed(() => props.fileSources[props.filters.supplier]);
const catalogFile = computed(() => props.catalogFiles[props.filters.supplier]);
const catalogAccept = computed(() =>
    catalogFile.value?.includes('zip')
        ? '.zip'
        : catalogFile.value?.endsWith('.xml')
          ? '.xml'
          : catalogFile.value?.endsWith('.json')
            ? '.json'
            : '.csv',
);
const topPage = ref(1);
const remote = computed(() =>
    props.filters.supplier === 'toptex' ? undefined : props.remoteSources[props.filters.supplier],
);
const fileOnly = computed(() => !!fileSource.value && !catalogFile.value);
const supplierName = computed(
    () =>
        fileSource.value?.Name ??
        ({ camac: 'Camac', innova: 'Innova', roly: 'Roly', stamina: 'Stamina' } as Record<string, string>)[
            props.filters.supplier
        ],
);
const requiresDiscount = computed(() => ['gpitalia', 'james_ross'].includes(props.filters.supplier));
const hasStock = computed(() => !fileSource.value || !!fileSource.value.File);
const customerDiscount = ref('');
const fileHelp = computed(() =>
    props.filters.supplier === 'siggi'
        ? 'SFTP · FTDB2X*.CSV'
        : props.filters.supplier === 'logica'
          ? tr('supplier.access.logica')
          : [catalogFile.value, hasStock.value ? tr('supplier.Stock levels') + ' · ' + fileSource.value?.File : '']
                .filter(Boolean)
                .join(' / '),
);
function selectSupplier(event: Event) {
    const id = (event.target as HTMLSelectElement).value;
    if (Object.hasOwn(props.fileSources, id))
        router.get(path, { supplier: id, tab: tab.value === 'settings' ? 'settings' : 'overview' });
}
const section = computed(() => path + '?supplier=' + props.filters.supplier + '&tab=');
const listBrand = ref('');
const workbook = ref<File | null>(null);

const allTabs: Record<string, string> = {
    overview: tr('Overview'),
    settings: tr('supplier.Configuration'),
    brands: tr('Brands'),
    catalog: tr('Catalogue'),
    import: tr('Imports'),
    prices: tr('Prices'),
    stock: tr('supplier.Stock levels'),
    images: tr('Images'),
    schedule: tr('supplier.Schedules'),
    history: tr('supplier.Activity log'),
};
const tabs = computed(() =>
    Object.fromEntries(
        Object.entries(allTabs).filter(([id]) =>
            fileOnly.value
                ? ['overview', 'settings'].includes(id)
                : !fileSource.value || ((id !== 'schedule' || !!remote.value) && (id !== 'stock' || hasStock.value)),
        ),
    ),
);
const ops: Record<string, string> = {
    brands: tr('supplier.Update brands'),
    diagnostics: tr('Verify connection'),
    catalog: tr('supplier.Fetch catalogue'),
    import: tr('Import products'),
    reconcile: tr('supplier.Match products'),
    stock: tr('supplier.Update stock'),
    prices: tr('supplier.Upload price list'),
    refresh: tr('supplier.Apply acquired prices'),
    images: tr('supplier.Fetch images'),
    descriptions: tr('supplier.Update descriptions'),
    restore: tr('supplier.Restore values'),
};
const fields: Record<string, string> = {
    name: tr('Name'),
    description: tr('Description'),
    variants: tr('supplier.New variants'),
    prices: tr('Prices'),
    packs: tr('supplier.Packs'),
    stock: tr('supplier.Stock levels'),
    images: tr('Images'),
};
const statuses: Record<string, string> = {
    queued: tr('Queued'),
    previewing: tr('supplier.Analysing'),
    review: tr('Approval required'),
    applying: tr('supplier.Running'),
    partial: tr('supplier.Partial'),
    failed: tr('Error'),
    cancelled: tr('Cancelled'),
    completed: tr('Completed'),
    applied: tr('supplier.Applied'),
    ready: tr('supplier.Pending application'),
    warning: tr('To check'),
    error: tr('supplier.Issue'),
    unchanged: tr('supplier.Unchanged'),
};
const status = (s: string) => statuses[s] ?? (s.startsWith('paused') ? tr('supplier.Paused') : s);
const tab = computed(() => props.filters.tab);
const source = computed(() => props.sources[0]);
const query = ref(props.filters.q);
const filter = ref(props.filters.filter);
const brand = ref(props.filters.brand);
const selected = ref<number[]>([]);
const protectedFields = ref(props.links?.[0]?.protected ?? []);
const operation = ref(['stock', 'prices', 'images'].includes(tab.value) ? tab.value : 'import');
const selectedFields = ref(
    Object.keys(fields).filter((k) => (!csvSupplier.value || k !== 'images') && (k !== 'stock' || hasStock.value)),
);
const lastTax = props.runs.find(
    (r) =>
        r.operation === 'import' &&
        ['completed', 'partial'].includes(r.state) &&
        r.options.tax_id &&
        props.references.taxClasses.some((c) => c.id === r.options.tax_id),
)?.options.tax_id;
const tax = ref(lastTax ?? 0),
    limit = ref(0),
    force = ref(false),
    frequency = ref(0),
    automatic = ref(false),
    profileName = ref('');
const file = ref<File | null>(null);
const options = computed<Options>(() => ({
    brand: tab.value === 'catalog' ? props.filters.brand : brand.value,
    tax_id: tax.value,
    query: tab.value === 'catalog' ? props.filters.q : query.value,
    filter: tab.value === 'catalog' ? props.filters.filter : operation.value === 'import' ? filter.value : '',
    fields: selectedFields.value,
    ids: selected.value,
    limit: operation.value === 'import' ? limit.value : 0,
    force: ['import', 'descriptions'].includes(operation.value) && force.value,
    restore: 0,
}));
const form = useForm({ action: '' });
const destinations: Record<string, string> = {
    brand: 'brands',
    direct: 'brands',
    profile: 'profiles',
    delete: 'profiles',
    protect: 'products',
    exclude: 'products',
    transfer: 'transfers',
    pause: 'controls',
    resume: 'controls',
    cancel: 'controls',
    confirm: 'controls',
    confirm_mass: 'controls',
    retry: 'controls',
};
const targetBrand = ref('');
function post(action: string, data: Record<string, unknown> = {}) {
    if (form.processing) return;
    form.transform(() => ({ action, supplier: props.filters.supplier, ...data })).post(
        action === 'start' ? path : path + '/' + destinations[action],
        {
            preserveState: 'errors',
            preserveScroll: false,
        },
    );
}
function start(op: string, opts = options.value, upload: File | null = null) {
    const params =
        op === 'restore'
            ? { restore: opts.restore }
            : ['brands', 'diagnostics'].includes(op)
              ? {}
              : op === 'catalog'
                ? { brand: opts.brand }
                : opts;
    post('start', {
        operation: op,
        options:
            requiresDiscount.value && ['catalog', 'prices'].includes(op)
                ? { ...params, discount: customerDiscount.value }
                : params,
        ...(upload ? { file: upload } : {}),
        ...(op === 'catalog' && props.filters.supplier === 'innova' && opts.brand === 'Gildan' && workbook.value
            ? { workbook: workbook.value }
            : {}),
    });
}
function href(name: string, page = 1) {
    const q = new URLSearchParams({ supplier: props.filters.supplier, tab: name, page: String(page) });
    if (name === 'catalog') {
        q.set('q', props.filters.q);
        q.set('filter', props.filters.filter);
        q.set('brand', props.filters.brand);
    }
    if (name === 'history' && props.run) {
        q.set('run', String(props.run.id));
        q.set('filter', props.filters.filter);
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
    post('brand', {
        brand: b.code,
        local: b.brand_id,
        category_ids: b.category_ids,
        excluded: b.excluded,
        fields: b.rules,
    });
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
const brandSearch = ref('');
const brandActions: Record<string, string> = {
    import: tr('supplier.Import new products'),
    refresh: tr('supplier.Update prices only'),
    descriptions: tr('supplier.Update descriptions only'),
    images: tr('supplier.Update photos'),
    outlet: tr('supplier.Disable outlet products'),
};
const brandMode = ref<Record<string, string>>({});
const visibleBrands = computed(() =>
    mappings.value.filter((b) =>
        (b.name + ' ' + b.code).toLowerCase().includes(brandSearch.value.trim().toLowerCase()),
    ),
);
function direct(b: Brand) {
    const op = brandMode.value[b.code] || 'import';
    if (
        ['images', 'descriptions'].includes(op) &&
        !window.confirm(
            brandActions[op] +
                ' · ' +
                b.name +
                '? ' +
                tr('supplier.Manual edits will be overwritten except for protected fields.'),
        )
    )
        return;
    if (
        op === 'outlet' &&
        !window.confirm(b.name + ' · ' + tr('supplier.Preview products missing from Camac before confirmation?'))
    )
        return;
    post('direct', {
        brand: b.code,
        local: b.brand_id,
        category_ids: b.category_ids,
        fields: b.rules,
        excluded: b.excluded,
        operation: op,
        options: { tax_id: tax.value },
    });
}
function titleFor(r: Run) {
    return r.options.direct_brand
        ? brandActions[r.operation] +
              ' · ' +
              (props.brands.find((b) => b.code === r.options.brand)?.name ?? r.options.brand)
        : ops[r.operation];
}
const running = (s: string) => ['queued', 'previewing', 'applying'].includes(s);
const date = (value: string) => new Date(value).toLocaleString('it-IT');
const price = (n?: number) =>
    n === undefined ? '—' : (n / 100).toLocaleString('it-IT', { style: 'currency', currency: 'EUR' });
const monitored = computed(() =>
    props.profiles.filter((p) => p.frequency > 0 && ['stock', 'refresh'].includes(p.operation)),
);
function overdue(p: Profile) {
    return p.last_success ? Date.now() - Date.parse(p.last_success) > p.frequency * 60000 : !!p.last_attempt;
}
const count = (n: number) => n.toLocaleString('it-IT');
const summary = computed(
    () =>
        [
            [tr('supplier.Products fetched'), props.counts.Products],
            [tr('Variants'), props.counts.Variants],
            [tr('supplier.Linked'), props.counts.Linked],
            [tr('supplier.Issues'), props.counts.Issues],
            [tr('supplier.Discontinued'), props.counts.Missing],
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
            router.reload({ only: ['runs', 'run', 'changes', 'total', 'restorable', 'profiles'] });
    }, 4000);
});
onUnmounted(() => clearInterval(timer));

const listProps = ['items', 'total', 'filters'];
</script>
<template>
    <Head :title="csvSupplier ? supplierName : tr('supplier.Suppliers · Camac')" />
    <div class="suppliers grid min-w-0 gap-5 text-sm text-zinc-800">
        <div class="flex flex-wrap gap-2">
            <Link
                v-for="name in ['Camac', 'Innova', 'Roly', 'Stamina']"
                :key="name"
                :class="name.toLowerCase() === filters.supplier ? 'primary' : 'secondary'"
                :href="
                    path + '?supplier=' + name.toLowerCase() + '&tab=' + (tab === 'settings' ? 'settings' : 'overview')
                "
                >{{ name }}</Link
            >
            <label class="inline-flex items-center gap-2"
                >{{ tr('supplier.access.others') }}
                <select :value="fileSource ? filters.supplier : ''" @change="selectSupplier">
                    <option value="" disabled>{{ tr('Fornitori', 'Suppliers') }}</option>
                    <option v-for="(supplier, id) in fileSources" :key="id" :value="id">{{ supplier.Name }}</option>
                </select></label
            >
        </div>
        <PageHeader
            :title="tab === 'settings' ? tr('Fornitori', 'Suppliers') : (source?.name ?? tr('Fornitori', 'Suppliers'))"
            :description="
                tab === 'settings'
                    ? tr('supplier.Connection and details')
                    : csvSupplier
                      ? fileSource
                          ? fileHelp
                          : gor
                            ? tr('supplier.access.gorFiles')
                            : tr('supplier.access.innovaFiles')
                      : tr('supplier.Central catalogue · Camac · Magento API · CMC-')
            "
        >
            <template v-if="tab !== 'settings'" #badges
                ><span
                    class="rounded-full px-3 py-1 text-xs font-medium"
                    :class="source?.active ? 'bg-emerald-50 text-emerald-800' : 'bg-amber-50 text-amber-900'"
                    >{{ source?.active ? tr('Active') : source ? tr('Suspended') : tr('To set up') }}</span
                ></template
            >
            <template v-if="tab !== 'settings'" #actions
                ><Button
                    v-if="source?.active && !csvSupplier"
                    variant="secondary"
                    :disabled="form.processing"
                    @click="start('diagnostics')"
                    >{{ tr('Verify connection') }}</Button
                >
                <a
                    v-if="filters.supplier === 'siggi' && source?.active"
                    class="primary"
                    :href="path + '/siggi/dispo.csv'"
                    download
                    >↓ dispo.csv</a
                >
                <Link
                    v-else
                    class="primary"
                    :href="section + (source ? (fileOnly ? 'stock' : 'brands') : 'settings')"
                    >{{
                        csvSupplier
                            ? tr(
                                  source
                                      ? fileOnly
                                          ? 'supplier.Update stock'
                                          : 'supplier.Fetch catalogue'
                                      : 'supplier.Configuration',
                              )
                            : source
                              ? tr('supplier.Import by brand')
                              : tr('supplier.Add Camac')
                    }}</Link
                ></template
            >
        </PageHeader>
        <nav class="flex flex-wrap gap-1 border-b border-zinc-200" :aria-label="tr('Fornitori', 'Suppliers')">
            <Link
                v-for="(label, key) in tabs"
                :key="key"
                :href="section + key"
                class="border-b-2 px-3 py-2.5 font-medium"
                :class="
                    tab === key ? 'border-mare-600 text-mare-800' : 'border-transparent text-zinc-600 hover:bg-zinc-100'
                "
                >{{ label }}</Link
            >
        </nav>
        <Alert
            v-if="runs.some((r) => r.state === 'queued' && Date.now() - Date.parse(r.updated_at) > 300000)"
            tone="warning"
            >{{ tr('supplier.Queued for over 5 minutes. Check the supplier worker and scheduler.') }}</Alert
        >
        <Alert v-for="p in profiles.filter((p) => p.suspension)" :key="p.id" tone="warning">
            <Link :href="section + 'schedule'"
                >{{ p.name }} · {{ tr('supplier.Schedule suspended') }} · {{ message(p.suspension) }}</Link
            >
        </Alert>
        <Alert v-if="form.hasErrors" tone="error">
            {{ Object.values(form.errors)[0] }}
        </Alert>
        <Connections
            v-if="tab === 'settings'"
            :remote-sources="remoteSources"
            :file-sources="fileSources"
            :cards="connections ?? []"
            :initial-id="filters.supplier"
            :key="filters.supplier"
        />
        <Card
            v-else-if="!source"
            :title="tr('supplier.Set up your first supplier')"
            :description="
                csvSupplier
                    ? fileSource
                        ? fileHelp
                        : gor
                          ? tr('supplier.access.gorFiles')
                          : tr('supplier.access.innova')
                    : tr(
                          'supplier.Connect Camac to fetch brands and products. You can also upload price lists and stock files.',
                      )
            "
        />
        <template v-else>
            <template v-if="tab === 'overview' && filters.supplier !== 'siggi'">
                <div class="grid grid-cols-2 gap-3 lg:grid-cols-5">
                    <Card v-for="[title, value] in summary" :key="title"
                        ><span class="text-xs font-medium text-zinc-500">{{ title }}</span
                        ><strong class="text-2xl tabular-nums">{{ count(value) }}</strong></Card
                    >
                </div>
                <Alert v-for="p in monitored" :key="p.id" :tone="overdue(p) ? 'warning' : 'info'">
                    <strong>{{ p.name }}</strong> {{ tr('supplier.· Last completed batch') }}
                    {{ p.last_success ? date(p.last_success) : tr('supplier.none') }} {{ tr('supplier.· Frequency') }}
                    {{ p.frequency }} min
                    <Link v-if="overdue(p)" class="underline" :href="section + 'history'">
                        {{ tr('supplier.Check log') }}</Link
                    >
                </Alert>
                <Card
                    :title="tr('supplier.Quick actions')"
                    :description="tr('supplier.Data stays in the supplier catalogue until you confirm changes.')"
                >
                    <div class="flex flex-wrap gap-2">
                        <Button v-if="!csvSupplier" variant="secondary" @click="start('brands')">{{
                            tr('supplier.Update brands')
                        }}</Button
                        ><Link
                            v-for="key in ['brands', 'catalog', 'prices', 'stock', 'images']"
                            :key="key"
                            class="secondary"
                            :href="section + key"
                            >{{ tabs[key] }}</Link
                        >
                    </div>
                </Card></template
            >
            <Card
                v-if="csvSupplier && tab === 'brands'"
                :title="tr('supplier.Fetch catalogue')"
                :description="
                    fileSource ? fileHelp : gor ? tr('supplier.access.gorFiles') : tr('supplier.access.innova')
                "
            >
                <div v-if="filters.supplier === 'toptex'" class="mb-4 grid gap-3 md:grid-cols-3 items-end">
                    <label
                        >{{ tr('Brand') }}<input v-model.trim="listBrand" maxlength="150" @input="topPage = 1"
                    /></label>
                    <label>{{ tr('Page') }}<input type="number" v-model.number="topPage" min="1" max="100000" /></label>
                    <a
                        class="secondary"
                        v-if="source?.active && listBrand && topPage >= 1 && topPage <= 100000"
                        :href="
                            path + '/toptex/products.json?brand=' + encodeURIComponent(listBrand) + '&page=' + topPage
                        "
                        download
                        >↓ TopTex · JSON</a
                    >
                    <p class="md:col-span-3">{{ tr('supplier.access.toptex') }}</p>
                </div>
                <div class="grid gap-3 md:grid-cols-3 items-end">
                    <label
                        >{{
                            onlineCatalogs[filters.supplier]
                                ? catalogFile + ' · ' + tr('supplier.access.autoFile')
                                : catalogFile || tr('supplier.CSV price list · up to 192 MB')
                        }}<input
                            type="file"
                            :accept="catalogAccept"
                            @change="file = ($event.target as HTMLInputElement).files?.[0] ?? null"
                    /></label>
                    <label v-if="filters.supplier === 'basic' && !file"
                        >{{ tr('Brand')
                        }}<select v-model="listBrand">
                            <option value="">—</option>
                            <option v-for="(label, code) in basicBrands" :key="code" :value="code">
                                {{ label }} ({{ code }})
                            </option>
                        </select></label
                    >
                    <label v-if="requiresDiscount"
                        >{{ tr('supplier.access.discount') }} (%)<input
                            v-model.trim="customerDiscount"
                            inputmode="decimal"
                            required
                    /></label>
                    <label v-if="!fileSource && !gor"
                        >{{ tr('supplier.access.innovaBrand')
                        }}<input v-model.trim="listBrand" @input="workbook = null" placeholder="Gildan"
                    /></label>
                    <label v-if="!fileSource && !gor && listBrand === 'Gildan'"
                        >Excel Gildan (.xlsx)
                        <input
                            type="file"
                            accept=".xlsx"
                            @change="workbook = ($event.target as HTMLInputElement).files?.[0] ?? null"
                        />
                    </label>
                    <Button
                        :disabled="
                            (!file &&
                                (!onlineCatalogs[filters.supplier] || (filters.supplier === 'basic' && !listBrand))) ||
                            form.processing ||
                            !source.active ||
                            (requiresDiscount && !customerDiscount)
                        "
                        @click="
                            start(
                                'catalog',
                                {
                                    ...options,
                                    brand: fileSource
                                        ? filters.supplier === 'basic' && !file
                                            ? listBrand
                                            : ''
                                        : gor
                                          ? supplierName
                                          : listBrand,
                                },
                                file,
                            )
                        "
                        >{{ tr('supplier.Fetch only') }}</Button
                    >
                </div></Card
            >
            <Card
                v-if="tab === 'brands'"
                :title="csvSupplier ? tr('Brands') : tr('supplier.Direct import by brand')"
                :description="
                    csvSupplier
                        ? fileSource
                            ? fileHelp
                            : gor
                              ? tr('supplier.access.gorFiles')
                              : tr('supplier.access.innovaFiles')
                        : tr(
                              'supplier.Select a brand. Valid new products are saved as drafts. Existing products stay unchanged. See the log for rejected items.',
                          )
                "
            >
                <template #actions
                    ><Button v-if="!csvSupplier" variant="secondary" @click="start('brands')">{{
                        tr('supplier.Update brands')
                    }}</Button></template
                >
                <div class="flex flex-wrap gap-3">
                    <label class="grow"
                        >{{ tr('supplier.Find brand')
                        }}<input
                            v-model="brandSearch"
                            type="search"
                            :placeholder="csvSupplier ? tr('Brand') : tr('supplier.Camac name or code')"
                    /></label>
                    <label
                        >{{ tr('supplier.VAT for new products')
                        }}<select v-model="tax">
                            <option :value="0">{{ tr('supplier.Central default') }}</option>
                            <option v-for="c in references.taxClasses" :key="c.id" :value="c.id">{{ c.name }}</option>
                        </select></label
                    >
                </div>
                <p v-if="!csvSupplier" class="text-xs text-zinc-600">
                    {{
                        tr(
                            'supplier.Each action refreshes Camac first. Outlet means products no longer listed by the supplier. Mappings are saved when you start.',
                        )
                    }}
                </p>
                <div class="overflow-x-auto">
                    <table>
                        <thead>
                            <tr>
                                <th>{{ supplierName }}</th>
                                <th>{{ tr('supplier.Central brand') }}</th>
                                <th>{{ tr('Categorie', 'Categories') }}</th>
                                <th>{{ tr('supplier.Exclude') }}</th>
                                <th>{{ tr('supplier.Operations') }}</th>
                            </tr>
                        </thead>
                        <tbody>
                            <tr v-for="b in visibleBrands" :key="b.code">
                                <td>
                                    <strong>{{ b.name }}</strong>
                                    <div>{{ b.code }}</div>
                                </td>
                                <td>
                                    <select v-model="b.brand_id" :aria-label="tr('supplier.Central brand')">
                                        <option :value="null">{{ tr('supplier.Unmapped') }}</option>
                                        <option v-for="c in references.brands" :key="c.id" :value="c.id">
                                            {{ c.name }}
                                        </option>
                                    </select>
                                </td>
                                <td>
                                    <CategoryPicker
                                        :options="references.categories"
                                        :label="tr('Categorie', 'Categories')"
                                        v-model="b.category_ids"
                                    />
                                </td>
                                <td>
                                    <input v-model="b.excluded" type="checkbox" :aria-label="tr('supplier.Exclude')" />
                                </td>
                                <td>
                                    <div v-if="!csvSupplier" class="flex flex-wrap items-center gap-2">
                                        <select
                                            class="min-w-52"
                                            :aria-label="tr('supplier.Operation') + ' ' + b.name"
                                            :value="brandMode[b.code] ?? 'import'"
                                            @change="brandMode[b.code] = ($event.target as HTMLSelectElement).value"
                                        >
                                            <option v-for="(label, key) in brandActions" :key="key" :value="key">
                                                {{ label }}
                                            </option>
                                        </select>
                                        <Button
                                            size="sm"
                                            :disabled="form.processing || !source.active || b.excluded || !b.brand_id"
                                            @click="direct(b)"
                                            >{{
                                                (brandMode[b.code] ?? 'import') === 'import'
                                                    ? tr('supplier.Import')
                                                    : brandMode[b.code] === 'outlet'
                                                      ? tr('supplier.Disable')
                                                      : tr('supplier.Update')
                                            }}</Button
                                        >
                                    </div>
                                    <div class="flex gap-2">
                                        <Link
                                            v-if="b.brand_id && brandMode[b.code] === 'outlet'"
                                            class="secondary"
                                            :href="
                                                '/admin/catalog/products?brand_id=' +
                                                b.brand_id +
                                                '&status=published&model=CMC-'
                                            "
                                            >{{ tr('Catalogue') }}</Link
                                        >
                                        <Button size="sm" variant="text" @click="mapBrand(b)">{{
                                            tr('supplier.Save mapping')
                                        }}</Button>
                                        <Link
                                            v-if="csvSupplier && b.brand_id && !b.excluded"
                                            class="secondary"
                                            :href="section + 'import&brand=' + encodeURIComponent(b.code)"
                                            >{{ tr('supplier.Prepare preview') }}</Link
                                        >
                                        <Button
                                            v-if="!csvSupplier"
                                            size="sm"
                                            variant="text"
                                            :disabled="b.excluded"
                                            @click="start('catalog', { ...options, brand: b.code })"
                                            >{{ tr('supplier.Fetch only') }}</Button
                                        >
                                    </div>
                                    <details>
                                        <summary>{{ tr('supplier.Allowed fields · empty allows all') }}</summary>
                                        <label
                                            v-for="(label, k) in fields"
                                            v-show="k !== 'stock' || hasStock"
                                            :key="k"
                                            class="inline"
                                            ><input v-model="b.rules" type="checkbox" :value="k" />{{ label }}</label
                                        >
                                    </details>
                                </td>
                            </tr>
                        </tbody>
                    </table>
                </div>
                <Link class="text-mare-800 underline" href="/admin/catalog/brands">{{
                    tr('supplier.Manage central brands')
                }}</Link>
            </Card>
            <template v-if="tab === 'catalog'">
                <Card v-if="item" :title="item.data.Name" :description="item.data.Model">
                    <template #actions
                        ><Link :href="href('catalog')" class="secondary">{{
                            tr('supplier.Back to results')
                        }}</Link></template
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
                            <strong
                                >{{ tr('supplier.Camac · pack').replace('Camac', supplierName) }}
                                {{ item.data.Packs }}</strong
                            >
                            <p class="whitespace-pre-line">{{ item.data.Description }}</p>
                        </div>
                        <div>
                            <strong>{{ local?.ID ? local.Name : tr('supplier.Not yet imported') }}</strong>
                            <p>{{ local?.Description }}</p>
                            <Link
                                v-if="local?.ID"
                                class="text-mare-800 underline"
                                :href="'/admin/catalog/products/' + local.ID"
                                >{{ tr('supplier.Open in central catalogue') }}</Link
                            >
                        </div>
                    </div>
                    <form
                        v-if="item.Missing && !csvSupplier"
                        class="flex flex-wrap items-end gap-3"
                        @submit.prevent="post('transfer', { id: item.id, from: item.brand, brand: targetBrand })"
                    >
                        <label
                            >{{ tr('supplier.Transfer from brand') }} {{ item.brand
                            }}<select v-model="targetBrand" required>
                                <option value="">{{ tr('supplier.Select destination') }}</option>
                                <option
                                    v-for="b in brands.filter(
                                        (b) => b.code !== item?.brand && b.brand_id && !b.excluded,
                                    )"
                                    :key="b.code"
                                    :value="b.code"
                                >
                                    {{ b.name }}
                                </option>
                            </select></label
                        >
                        <Button type="submit" :disabled="!targetBrand || form.processing">{{
                            tr('supplier.Transfer model')
                        }}</Button>
                        <p>
                            {{
                                tr(
                                    'supplier.The linked product will also change brand. Fetch the destination catalogue again to refresh the product.',
                                )
                            }}
                        </p>
                    </form>
                    <div v-if="links?.length" class="flex flex-wrap items-center gap-3">
                        <strong>{{ tr('supplier.Protect') }}</strong
                        ><label v-for="(label, k) in fields" v-show="k !== 'stock' || hasStock" :key="k" class="inline"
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
                                    <th>{{ tr('supplier.Size') }}</th>
                                    <th>EAN</th>
                                    <th>
                                        {{ tr('supplier.Camac net price').replace('Camac', supplierName) }}
                                    </th>
                                    <th>{{ tr('Central price') }}</th>
                                    <th>
                                        {{ tr('supplier.Camac stock').replace('Camac', supplierName) }}
                                    </th>
                                    <th>{{ tr('supplier.Central stock') }}</th>
                                </tr>
                            </thead>
                            <tbody>
                                <tr v-for="v in item.data.Variants" :key="v.SKU">
                                    <td>{{ v.SKU }}</td>
                                    <td>{{ v.Color }}</td>
                                    <td>{{ v.Size }}</td>
                                    <td>{{ v.EAN }}</td>
                                    <td>
                                        {{ ((offers?.[v.SKU]?.net ?? v.Net) / 10000).toFixed(4) }} €<small
                                            v-if="offers?.[v.SKU]"
                                            class="block"
                                            >{{
                                                offers[v.SKU].source === 'CSV'
                                                    ? 'CSV'
                                                    : v.PriceSource || (csvSupplier ? 'CSV' : tr('Catalogue'))
                                            }}
                                            · {{ date(offers[v.SKU].acquired) }}</small
                                        >
                                        <template v-if="offers?.[v.SKU]?.source !== 'CSV'">
                                            <small v-for="(net, qty) in v.NetTiers" :key="qty" class="block"
                                                >{{ qty }} × {{ (net / 10000).toFixed(4) }} €</small
                                            >
                                        </template>
                                    </td>
                                    <td>{{ price(local?.Variants[v.SKU]?.Price) }}</td>
                                    <td>{{ offers?.[v.SKU]?.stock ?? '—' }}</td>
                                    <td>{{ local?.Variants[v.SKU]?.Stock ?? '—' }}</td>
                                </tr>
                            </tbody>
                        </table>
                    </div></Card
                >
                <Card
                    v-else
                    :title="tr('supplier.Supplier catalogue')"
                    :description="(total ?? 0) + ' ' + tr('supplier.results')"
                >
                    <FilterForm
                        class="flex flex-wrap items-end gap-3"
                        :action="path"
                        :only="listProps"
                        :reset-href="section + 'catalog'"
                        v-slot="actions"
                    >
                        <input type="hidden" name="supplier" :value="filters.supplier" />
                        <input type="hidden" name="tab" value="catalog" />
                        <label class="grow"
                            >{{ tr('Search')
                            }}<input name="q" v-model="query" :placeholder="tr('supplier.Model, name or SKU')"
                        /></label>
                        <label
                            >{{ tr('Brand')
                            }}<select name="brand" v-model="brand">
                                <option value="">{{ tr('All items') }}</option>
                                <option v-for="b in brands" :key="b.code" :value="b.code">{{ b.name }}</option>
                            </select></label
                        >
                        <label
                            >{{ tr('Status')
                            }}<select name="filter" v-model="filter">
                                <option value="">{{ tr('All items') }}</option>
                                <option value="new">{{ tr('supplier.New') }}</option>
                                <option value="linked">{{ tr('supplier.Linked') }}</option>
                                <option value="modified">{{ tr('supplier.Fetched again') }}</option>
                                <option value="excluded">{{ tr('supplier.Excluded') }}</option>
                                <option value="issues">{{ tr('supplier.Issues') }}</option>
                                <option value="missing">{{ tr('supplier.Discontinued') }}</option>
                            </select></label
                        >
                        <FilterActions v-bind="actions" />
                    </FilterForm>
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
                                            message(p.problem) ||
                                            message(p.reason) ||
                                            (p.excluded
                                                ? tr('Excluded')
                                                : p.missing
                                                  ? tr('supplier.Discontinued')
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
                                            >{{ p.excluded ? tr('Redo') : tr('supplier.Exclude') }}</Button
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
                :title="tr('supplier.Prepare operation')"
                :description="
                    tab === 'catalog'
                        ? selected.length
                            ? selected.length + ' ' + tr('supplier.products selected')
                            : tr('supplier.All matching results')
                        : tr('supplier.New products start as drafts. Missing variants retain their previous stock.')
                "
            >
                <div class="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
                    <label
                        >{{ tr('Operation')
                        }}<select
                            v-model="operation"
                            @change="
                                file = null;
                                force = false;
                                limit = 0;
                                if (tab !== 'catalog') filter = '';
                            "
                        >
                            <option
                                v-for="(label, key) in ops"
                                v-show="
                                    key !== 'restore' &&
                                    !(csvSupplier && ['brands', 'catalog', 'diagnostics'].includes(key))
                                "
                                :key="key"
                                :value="key"
                                :disabled="
                                    key === 'restore' ||
                                    (csvSupplier && ['brands', 'catalog', 'diagnostics'].includes(key))
                                "
                            >
                                {{ label }}
                            </option>
                        </select></label
                    >
                    <label v-if="tab !== 'catalog'"
                        >{{ tr('Brand')
                        }}<select v-model="brand">
                            <option value="">{{ tr('supplier.All mapped brands') }}</option>
                            <option v-for="b in brands" :key="b.code" :value="b.code">{{ b.name }}</option>
                        </select></label
                    >
                    <template v-if="operation === 'import'">
                        <label
                            >{{ tr('supplier.VAT for new items')
                            }}<select v-model="tax">
                                <option :value="0">{{ tr('supplier.Central default') }}</option>
                                <option v-for="c in references.taxClasses" :key="c.id" :value="c.id">
                                    {{ c.name }}
                                </option>
                            </select></label
                        >
                        <label v-if="tab !== 'catalog'"
                            >{{ tr('supplier.Mode')
                            }}<select v-model="filter">
                                <option value="">{{ tr('supplier.New and existing') }}</option>
                                <option value="new">{{ tr('supplier.New only') }}</option>
                                <option value="linked">{{ tr('supplier.Linked only') }}</option>
                            </select></label
                        >
                        <label
                            >{{ tr('supplier.Test limit · 0 for all')
                            }}<input v-model.number="limit" type="number" min="0"
                        /></label>
                    </template>
                    <label v-if="requiresDiscount && operation === 'prices'"
                        >{{ tr('supplier.access.discount') }} (%)<input
                            v-model.trim="customerDiscount"
                            inputmode="decimal"
                            required
                    /></label>
                    <label v-if="operation === 'prices' || operation === 'stock'"
                        >{{
                            operation === 'prices'
                                ? catalogFile || tr('supplier.CSV price list · up to 192 MB')
                                : csvSupplier
                                  ? fileSource
                                      ? fileSource.File + (remote ? ' · ' + tr('supplier.access.autoFile') : '')
                                      : gor
                                        ? tr('supplier.access.gorStock')
                                        : tr('supplier.access.innovaStock')
                                  : tr('supplier.Camac ZIP · leave empty to use the API')
                        }}<input
                            :key="operation"
                            type="file"
                            :accept="
                                fileSource
                                    ? operation === 'prices'
                                        ? catalogAccept
                                        : '.' + fileSource.File.split('.').pop()?.toLowerCase()
                                    : csvSupplier || operation === 'prices'
                                      ? '.csv'
                                      : '.zip'
                            "
                            @change="file = ($event.target as HTMLInputElement).files?.[0] ?? null"
                    /></label>
                </div>
                <div v-if="operation === 'import'" class="flex flex-wrap gap-4">
                    <label v-for="(label, k) in fields" v-show="k !== 'stock' || hasStock" :key="k" class="inline"
                        ><input v-model="selectedFields" type="checkbox" :value="k" />{{ label }}</label
                    >
                </div>
                <label v-if="['import', 'descriptions'].includes(operation)" class="inline"
                    ><input v-model="force" type="checkbox" />{{
                        tr('supplier.Also replace manually edited text and packs')
                    }}</label
                >
                <template v-if="tab === 'schedule'">
                    <div class="grid gap-3 md:grid-cols-3">
                        <label
                            >{{ tr('supplier.Profile name')
                            }}<input v-model="profileName" :placeholder="tr('supplier.E.g. hourly stock')"
                        /></label>
                        <label
                            >{{ tr('supplier.Frequency')
                            }}<select v-model="frequency">
                                <option :value="0">{{ tr('supplier.Manual only') }}</option>
                                <option :value="60">{{ tr('supplier.Hourly') }}</option>
                                <option :value="360">{{ tr('supplier.Every 6 hours') }}</option>
                                <option :value="1440">{{ tr('supplier.Daily') }}</option>
                                <option :value="10080">{{ tr('supplier.Weekly') }}</option>
                            </select></label
                        >
                        <label class="inline"
                            ><input v-model="automatic" type="checkbox" />{{ tr('supplier.Apply if no issues') }}</label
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
                        (operation === 'prices' && requiresDiscount && !customerDiscount) ||
                        ((operation === 'prices' || (fileSource && !remote && operation === 'stock')) && !file) ||
                        (operation === 'catalog' && !brand)
                    "
                    @click="start(operation, options, file)"
                    >{{
                        form.processing
                            ? tr('supplier.Sending…')
                            : ['catalog', 'diagnostics', 'brands'].includes(operation)
                              ? ops[operation]
                              : tr('supplier.Prepare preview')
                    }}</Button
                >
            </Card>
            <Card
                v-if="run"
                :title="tr('supplier.Batch #') + run.id + ' · ' + titleFor(run)"
                :description="status(run.state) + ' · ' + message(run.message)"
            >
                <template #actions
                    ><Link class="secondary" :href="section + 'history'">{{
                        tr('supplier.All batches')
                    }}</Link></template
                >
                <BatchControls
                    :run="run"
                    :active="running(run.state)"
                    :processing="form.processing"
                    :restorable="!!restorable"
                    @action="post($event, { id: run.id })"
                    @restore="start('restore', { ...options, restore: run.id })"
                />
                <div class="flex gap-3 text-mare-800">
                    <Link :href="section + 'history&run=' + run.id + '&filter=error'">{{
                        tr('supplier.Issues only')
                    }}</Link
                    ><Link :href="section + 'history&run=' + run.id">{{ tr('supplier.All results') }}</Link
                    ><Link :href="section + 'brands'">{{ tr('supplier.Back to brands') }}</Link>
                </div>
                <p v-if="!total && filters.filter === 'error'">{{ tr('supplier.No issues recorded') }}</p>
                <div v-if="total" class="grid gap-2">
                    <details v-for="c in changes" :key="c.item_id" class="rounded-lg border border-zinc-200 p-3">
                        <summary>
                            <strong>{{ c.after_data.Model }}</strong> · {{ status(c.state) }} · {{ message(c.message) }}
                        </summary>
                        <div v-if="c.state !== 'unchanged'" class="mt-3 grid gap-2 md:grid-cols-2">
                            <div v-for="(v, i) in [c.before_data, c.after_data]" :key="i">
                                <strong>{{
                                    i
                                        ? c.state === 'applied'
                                            ? tr('supplier.Applied')
                                            : tr('supplier.Proposed')
                                        : tr('Central')
                                }}</strong>
                                <p>
                                    {{ v.Name }}
                                    {{
                                        v.Status === 'draft'
                                            ? tr('supplier.· Draft')
                                            : v.Status === 'published'
                                              ? tr('supplier.· Published')
                                              : ''
                                    }}
                                    {{ tr('supplier.· Pack') }} {{ v.Packs }}
                                </p>
                                <p class="whitespace-pre-line text-xs">{{ v.Description }}</p>
                            </div>
                        </div>
                        <div v-if="c.state !== 'unchanged'" class="overflow-x-auto">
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
                <Link
                    v-if="filters.page > 1"
                    preserve-scroll
                    :only="tab === 'catalog' ? listProps : []"
                    :href="href(tab, filters.page - 1)"
                    class="secondary"
                    >{{ tr('Previous') }}</Link
                ><span>{{ tr('Page') }} {{ filters.page }} · {{ total }} {{ tr('supplier.results') }}</span
                ><Link
                    v-if="filters.page * (run ? 20 : 25) < total"
                    preserve-scroll
                    :only="tab === 'catalog' ? listProps : []"
                    :href="href(tab, filters.page + 1)"
                    class="secondary"
                    >{{ tr('Next') }}</Link
                >
            </div>
            <Card
                v-if="!run && ['overview', 'history', 'prices', 'images', 'stock'].includes(tab)"
                :title="tr('supplier.Recent activity')"
            >
                <div v-if="!runs.length" class="text-zinc-500">{{ tr('No registered operation.') }}</div>
                <Link
                    v-for="r in runs.filter((r) => !['stock', 'prices', 'images'].includes(tab) || r.operation === tab)"
                    :key="r.id"
                    class="grid gap-1 border-b border-zinc-100 py-2 hover:text-mare-800 sm:grid-cols-[1fr_auto]"
                    :href="section + 'history&run=' + r.id"
                >
                    <strong>#{{ r.id }} · {{ titleFor(r) }}</strong
                    ><span :class="['failed', 'partial'].includes(r.state) ? 'text-red-700' : 'text-mare-800'">{{
                        status(r.state)
                    }}</span
                    ><span>{{ message(r.message) }}</span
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
