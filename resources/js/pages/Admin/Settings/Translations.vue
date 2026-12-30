<script setup lang="ts">
import { Head, Link, useForm } from '@inertiajs/vue3';
import { computed, ref, watch } from 'vue';
import LanguageRegistry from '../../../components/LanguageRegistry.vue';
import PageHeader from '../../../components/PageHeader.vue';
import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import { useAdminLanguage } from '../../../composables/adminLanguage';
import { useAdminPermissions } from '../../../composables/adminPermissions';
import { useRegistry, type StoreLocale } from '../../../composables/storeLanguage';
const { languageNames } = useRegistry();
import { serialize, parseFile, mergeRows } from '../../../composables/translationFiles';

const props = defineProps<{
    definitions?: Record<
        string,
        { name: string; state: string; fallback: string; rtl: boolean; admin?: boolean; shop: boolean }
    >;
    registryVersion?: number;
    draftVersion?: number;
    draftBase?: number;
    published: Record<string, string>;
    fallback?: string;
    previewURL?: string;
    area: string;
    language: StoreLocale;
    revision: number;
    version: number;
    catalog: Record<string, { it: string; en: string; legacy?: string; sources?: string[] }>;
    additions: Record<string, string>;
    coverage: Record<string, [number, number]>;
    changes: Record<string, string>;
    history: { revision: number; actor: number; created: string }[] | null;
    missingProducts?: { id: number; name: string }[] | null;
    missingCount?: number;
    missingPage?: number;
}>();
import messages from '../../../../translations/ui/adminPanel.json';
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
const tr = useInterfaceLanguage({});
const { t } = useAdminLanguage(messages);
const title = t('Lingue e traduzioni', 'Languages and translations');
const can = useAdminPermissions();
const directory = 'home';
const writable = can('settings.write');
const path = '/admin/settings/translations';
const names: Record<string, string> = {
    shop: t('Vetrina', 'Storefront'),
    storefront: t('Messaggi del negozio', 'Store messages'),
    configurator: t('Configuratore', 'Configurator'),
    emails: 'Email',
    admin: t('Amministrazione', 'Administration'),
};
function url(language = props.language, area = props.area, version = 0) {
    return path + '?' + new URLSearchParams({ locale: language, area, version: String(version) });
}
const draft = ref({ ...props.changes });
const form = useForm({
    area: props.area,
    locale: props.language,
    revision: props.revision,
    payload: '',
    draftVersion: props.draftVersion ?? 0,
    action: '',
    selected: [] as string[],
    reviewed: false,
});
const error = ref('');
const source = ref('');
const protect = ref(true);
const skipped = ref(0);
const slug = ref('');
const previewPage = ref(props.area === 'configurator' ? 'product' : 'login');
const previewLink = computed(
    () =>
        props.previewURL?.replace(/\/$/, '') +
        '/' +
        (previewPage.value === 'product' ? 'products/' + encodeURIComponent(slug.value) : previewPage.value) +
        '?translation_preview=' +
        props.area,
);
const query = ref('');
const filter = ref('all');
const limit = ref(25);
const preview = ref(false);
const keys = computed(() => Object.keys(props.catalog));
function standard(k: string) {
    const p = props.catalog[k]!;
    return props.language === 'it' ? p.it : props.language === 'en' ? p.en : (props.additions[k] ?? '');
}
function original(k: string) {
    return standard(k) || (props.fallback === 'en' ? props.catalog[k]!.en : props.catalog[k]!.it);
}
function changed(k: string) {
    return (draft.value[k] || '') !== (props.published[k] || '');
}
const sources = computed(() => [...new Set(keys.value.flatMap((k) => props.catalog[k]!.sources ?? []))].sort());
const scoped = computed(() =>
    keys.value.filter((k) => !source.value || props.catalog[k]!.sources?.includes(source.value)),
);
const covered = computed(() => scoped.value.filter((k) => props.published[k] || standard(k)).length);
const unsaved = computed(() => keys.value.some((k) => (draft.value[k] || '') !== (props.changes[k] || '')));
function effective(k: string) {
    return draft.value[k] || original(k);
}
const matches = computed(() =>
    scoped.value.filter((k) => {
        if (filter.value === 'different' && !changed(k)) return false;
        if (filter.value === 'unused' && props.catalog[k]!.sources?.length) return false;
        if (filter.value === 'selected' && !form.selected.includes(k)) return false;
        if (filter.value === 'missing' && (draft.value[k] || standard(k))) return false;
        if (filter.value === 'custom' && !draft.value[k]) return false;
        return [
            k,
            ...(props.catalog[k]!.sources ?? []),
            props.catalog[k]!.en,
            props.catalog[k]!.it,
            standard(k),
            draft.value[k],
        ]
            .join(' ')
            .toLowerCase()
            .includes(query.value.toLowerCase().trim());
    }),
);
const rows = computed(() => keys.value.filter((k) => draft.value[k]).map((key) => ({ key, value: draft.value[key]! })));
const dirty = computed(() => keys.value.some(changed));
watch([query, filter, source], () => (limit.value = 25));
function reset() {
    if (confirm(t('Reset the entire draft dictionary?'))) {
        draft.value = {};
        form.selected = [];
    }
}
function leave(e: MouseEvent) {
    if (unsaved.value && !window.confirm(t('Abbandonare le modifiche non pubblicate?', 'Discard unpublished changes?')))
        e.preventDefault();
}
function save(action: string) {
    if (action === 'discard' && !confirm(t('Delete your personal draft?'))) return;
    if (props.draftBase !== undefined && props.draftBase !== props.revision && action !== 'discard') {
        if (!confirm(t('The published version has changed. Have you compared all differences?'))) return;
        form.reviewed = true;
    }
    if (
        props.version &&
        props.draftVersion &&
        action !== 'discard' &&
        !confirm(t('Replace the saved draft with this revision too?'))
    )
        return;
    form.action = action;
    form.payload = JSON.stringify(action === 'discard' ? [] : rows.value);
    form.put(path, {
        preserveState: 'errors',
        preserveScroll: true,
        onError: () => {
            preview.value = false;
        },
    });
}
function download(csv: boolean) {
    const data = serialize(
        props.language,
        props.area,
        (form.selected.length ? form.selected : matches.value).map((key) => ({
            key,
            value: draft.value[key] || standard(key),
        })),
        csv,
    );
    const a = document.createElement('a');
    a.href = URL.createObjectURL(new Blob([data], { type: csv ? 'text/csv' : 'application/json' }));
    a.download = props.area + '-' + props.language + (csv ? '.csv' : '.json');
    a.click();
    setTimeout(() => URL.revokeObjectURL(a.href), 1000);
}
async function load(e: Event) {
    const input = e.target as HTMLInputElement;
    const file = input.files?.[0];
    input.value = '';
    if (!file) return;
    error.value = '';
    try {
        if (file.size > 1048576) throw Error('size');
        const aliases = keys.value.map((k) => props.catalog[k]!.legacy).filter((k): k is string => !!k);
        const imported = mergeRows(
            parseFile(await file.text(), props.language, props.area, [...keys.value, ...aliases]),
            props.catalog,
            draft.value,
            props.published,
            standard,
            protect.value,
        );
        draft.value = imported.result;
        skipped.value = imported.skipped;
        form.selected = [];
        source.value = '';
        preview.value = true;
        filter.value = 'all';
        query.value = '';
    } catch {
        error.value = t(
            'Verifica lingua, area, chiavi e formato del file (massimo 1 MiB).',
            'Check language, area, keys and file format (maximum 1 MiB).',
        );
    }
}
</script>
<template>
    <Head :title="title" />
    <PageHeader
        :title="title"
        :description="
            t(
                'Personalizza i testi di questo ambiente. Le modifiche diventano visibili dopo la pubblicazione.',
                'Edit text for this environment. Changes take effect after publishing.',
            )
        "
    >
        <template #actions
            ><Link class="text-sm underline" href="/admin/settings/storefront" @click="leave">{{
                t('Lingue attive e ordine', 'Active languages and order')
            }}</Link></template
        >
    </PageHeader>
    <Link
        v-if="directory && language !== 'it' && language !== 'en'"
        :href="path + '/entries?kind=' + directory + '&locale=' + language"
        class="text-sm underline"
        @click="leave"
        >{{ t('Catalogo e contenuti', 'Catalog and content') }}</Link
    >
    <Link v-if="can('pages.read')" :href="path + '/home?locale=' + language" class="text-sm underline" @click="leave">{{
        t('Sezioni della home', 'Home page sections')
    }}</Link>
    <LanguageRegistry
        v-if="definitions && registryVersion !== undefined"
        :definitions="definitions"
        :version="registryVersion"
    />
    <nav class="flex flex-wrap gap-2">
        <Link
            v-for="(label, code) in languageNames"
            :key="code"
            :href="url(code)"
            @click="leave"
            class="rounded-lg border px-4 py-2 text-sm font-medium"
            :class="language === code ? 'border-mare-700 bg-mare-700 text-white' : 'border-zinc-200 bg-white'"
            >{{ label }}</Link
        >
    </nav>
    <div class="grid gap-3 sm:grid-cols-2 lg:grid-cols-5">
        <Link
            v-for="([done, total], group) in coverage"
            :key="group"
            :href="url(language, String(group))"
            @click="leave"
            class="rounded-xl border bg-white p-4 text-sm"
            :class="group === area ? 'border-mare-600' : 'border-zinc-200'"
        >
            <strong>{{ names[group] }}</strong>
            <div class="my-2 flex justify-between">
                <span>{{ done }} / {{ total }}</span><span>{{ Math.floor((done * 100) / total) }}%</span>
            </div>
            <progress :value="done" :max="total" class="h-1.5 w-full accent-mare-700" />
        </Link>
    </div>
    <Card :title="names[area] + ' · ' + languageNames[language]">
        <div class="flex flex-wrap items-center gap-3 text-sm">
            <input
                v-model="query"
                type="search"
                class="min-w-0 grow rounded-lg border border-zinc-300 p-2"
                :placeholder="t('Cerca testo o chiave', 'Search by text or key')"
            />
            <select v-model="filter" class="rounded-lg border border-zinc-300 p-2" :aria-label="t('Stato', 'Status')">
                <option value="different">{{ t('Differences') }}</option>
                <option value="unused">{{ t('No references') }}</option>
                <option value="selected">{{ t('Selected entries') }}</option>
                <option value="all">{{ t('Tutte', 'All') }}</option>
                <option value="missing">{{ t('Mancanti', 'Missing texts') }}</option>
                <option value="custom">{{ t('Personalizzate', 'Custom') }}</option>
            </select>
            <select v-model="source" :aria-label="t('Page or component')" class="max-w-full rounded-lg border p-2">
                <option value="">{{ t('All pages') }}</option>
                <option v-for="file in sources" :key="file">{{ file }}</option>
            </select>
            <span>{{ t('Published entries') }} {{ covered }} / {{ scoped.length }}</span>
            <label v-if="writable"
                ><input v-model="protect" type="checkbox" /> {{ t('Protect custom translations during import') }}</label
            >
            <Button size="sm" variant="secondary" @click="download(false)">↓ JSON</Button>
            <Button size="sm" variant="secondary" @click="download(true)">↓ CSV</Button>
            <label v-if="writable" class="cursor-pointer rounded-lg border border-zinc-300 px-3 py-2 focus-within:ring"
                >{{ t('Importa', 'Import') }}<input class="sr-only" type="file" accept=".json,.csv" @change="load"
            /></label>
        </div>
        <div
            class="sticky top-0 z-10 my-3 flex flex-wrap items-center gap-3 border-y border-zinc-200 bg-white py-3 text-sm"
        >
            <template v-if="writable">
                <button class="underline" @click="form.selected = matches">{{ t('Select results') }}</button>
                <button v-if="form.selected.length" class="underline" @click="form.selected = []">
                    {{ t('Deselect') }}
                </button>
                <Button size="sm" variant="secondary" :disabled="form.processing" @click="save('draft')">{{
                    t('Save draft')
                }}</Button>
                <button v-if="draftVersion" class="underline" @click="save('discard')">{{ t('Delete draft') }}</button>
                <button
                    v-if="form.selected.length"
                    class="underline"
                    @click="form.selected.forEach((k) => (draft[k] = ''))"
                >
                    {{ t('Reset selection') }}
                </button>
                <button class="underline" @click="reset">{{ t('Reset all') }}</button>
                <template v-if="previewURL && draftVersion && !version && !unsaved">
                    <select v-model="previewPage" :aria-label="t('Storefront preview')" class="rounded border p-2">
                        <option value="">Home</option>
                        <option value="login">Login</option>
                        <option value="products">{{ t('Products') }}</option>
                        <option value="cart">{{ t('Cart') }}</option>
                        <option value="product">{{ t('Product page') }}</option>
                    </select>
                    <input
                        v-if="previewPage === 'product'"
                        v-model.trim="slug"
                        :placeholder="t('Product slug')"
                        :aria-label="t('Product slug')"
                        class="rounded border p-2"
                    />
                    <a
                        v-if="previewPage !== 'product' || /^[a-zA-Z0-9_-]+$/.test(slug)"
                        :href="previewLink"
                        target="_blank"
                        rel="noopener noreferrer"
                        class="underline"
                        >{{ t('Open preview') }}</a
                    >
                </template>
            </template>
            <span>{{ matches.length }} {{ t('voci', 'entries') }} · Rev. {{ version || revision }}</span>
            <Button variant="secondary" size="sm" @click="preview = !preview">{{
                preview ? t('Modifica', 'Edit') : t('Anteprima', 'Preview')
            }}</Button>
            <Button
                v-if="writable"
                :disabled="form.processing || !dirty"
                size="sm"
                @click="save(form.selected.length ? 'selected' : 'publish')"
                >{{
                    form.selected.length
                        ? t('Publish selection') + ' (' + form.selected.length + ')'
                        : t('Pubblica', 'Publish')
                }}</Button
            >
            <span v-if="dirty" class="text-amber-800">{{ t('Bozza non pubblicata', 'Unpublished draft') }}</span>
            <p v-if="skipped" role="status">{{ t('Custom translations preserved') }} · {{ skipped }}</p>
            <p v-if="error || form.errors.payload" class="w-full text-red-700" role="alert">
                {{ error || form.errors.payload }}
            </p>
        </div>
        <p v-if="draftBase !== undefined && draftBase !== revision" role="alert" class="text-amber-800">
            {{ t('Draft based on revision :revision. Review differences before continuing.', { revision: draftBase }) }}
        </p>
        <p class="text-sm text-zinc-600">
            {{
                t(
                    'Lascia il campo vuoto per usare il testo standard. Mantieni i parametri e le interruzioni di riga.',
                    'Leave blank to use the standard text. Keep placeholders and line breaks.',
                )
            }}
        </p>
        <div
            v-for="k in matches.slice(0, limit)"
            :key="k"
            class="grid gap-3 border-b border-zinc-100 py-4 text-sm md:grid-cols-2"
        >
            <div class="min-w-0 break-words">
                <label v-if="writable"
                    ><input v-model="form.selected" :value="k" type="checkbox" /> {{ t('Select entry') }}</label
                >
                <p v-if="changed(k)" class="rounded bg-amber-50 p-2">
                    {{ t('Published text') }} · {{ published[k] || original(k) }}
                </p>
                <details v-if="catalog[k]!.sources?.length">
                    <summary class="cursor-pointer text-xs">{{ tr('Riferimenti', 'References') }}</summary>
                    {{ catalog[k]!.sources?.join(', ') }}
                </details>
                <div class="mb-1 text-xs text-zinc-500">{{ k }} {{ catalog[k]!.legacy }}</div>
                {{ catalog[k]!.it }}
                <span v-if="!standard(k) && !draft[k]" class="ml-1 rounded bg-amber-100 px-2 text-xs text-amber-900">{{
                    t('Mancante', 'Missing')
                }}</span>
            </div>
            <p v-if="preview || !writable" :lang="language" class="whitespace-pre-wrap break-words">
                {{ effective(k) }}
            </p>
            <div v-else>
                <textarea
                    v-model="draft[k]"
                    :aria-label="k"
                    :lang="language"
                    :placeholder="original(k)"
                    rows="2"
                    class="w-full rounded-lg border border-zinc-300 p-2"
                />
                <button v-if="draft[k]" type="button" class="text-xs text-mare-800 underline" @click="draft[k] = ''">
                    {{ t('Ripristina originale', 'Restore original') }}
                </button>
            </div>
        </div>
        <Button v-if="matches.length > limit" variant="secondary" @click="limit += 25">{{
            t('Mostra altre voci', 'Show more')
        }}</Button>
    </Card>
    <Card v-if="history?.length" :title="t('Revisioni', 'Revisions')">
        <div class="flex flex-wrap gap-3 text-sm">
            <Link
                v-for="row in history"
                :key="row.revision"
                class="rounded border border-zinc-200 px-3 py-2"
                :href="url(language, area, row.revision === revision ? 0 : row.revision)"
                @click="leave"
                >#{{ row.revision }} · {{ row.created.slice(0, 16).replace('T', ' ') }} · ID {{ row.actor }}</Link
            >
        </div>
    </Card>
    <Card v-if="missingCount" :title="t('Prodotti da completare', 'Incomplete products') + ' · ' + missingCount">
        <div class="grid gap-2 text-sm sm:grid-cols-2">
            <Link
                v-for="product in missingProducts"
                :key="product.id"
                class="underline"
                :href="'/admin/catalog/products/' + product.id + '?section=english'"
                @click="leave"
                >{{ product.name }}</Link
            >
            <nav v-if="missingPage" class="flex gap-4 sm:col-span-2">
                <Link
                    v-if="missingPage > 1"
                    :href="url(language, area, version) + '&page=' + (missingPage - 1)"
                    @click="leave"
                    >{{ t('Precedente', 'Previous') }}</Link
                ><Link
                    v-if="missingPage * 20 < missingCount"
                    :href="url(language, area, version) + '&page=' + (missingPage + 1)"
                    @click="leave"
                    >{{ t('Successiva', 'Next') }}</Link
                >
            </nav>
        </div>
    </Card>
</template>
