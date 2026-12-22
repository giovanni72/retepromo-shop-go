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
import { serialize, parseFile } from '../../../composables/translationFiles';

const props = defineProps<{
    definitions?: Record<string, { name: string; state: string; fallback: string; rtl: boolean; shop: boolean }>;
    registryVersion?: number;
    area: string;
    language: StoreLocale;
    revision: number;
    version: number;
    catalog: Record<string, { it: string; en: string; legacy?: string }>;
    additions: Record<string, string>;
    coverage: Record<string, [number, number]>;
    changes: Record<string, string>;
    history: { revision: number; actor: number; created: string }[] | null;
    missingProducts?: { id: number; name: string }[] | null;
    missingCount?: number;
    missingPage?: number;
}>();
const { t } = useAdminLanguage();
const title = t('Lingue e traduzioni', 'Languages and translations');
const can = useAdminPermissions();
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
const form = useForm({ area: props.area, locale: props.language, revision: props.revision, payload: '' });
const error = ref('');
const query = ref('');
const filter = ref('all');
const limit = ref(25);
const preview = ref(false);
const keys = computed(() => Object.keys(props.catalog));
function standard(k: string) {
    const p = props.catalog[k]!;
    return props.language === 'it' ? p.it : props.language === 'en' ? p.en : (props.additions[k] ?? '');
}
function effective(k: string) {
    return draft.value[k] || standard(k) || props.catalog[k]!.it;
}
const matches = computed(() =>
    keys.value.filter((k) => {
        if (filter.value === 'missing' && (draft.value[k] || standard(k))) return false;
        if (filter.value === 'custom' && !draft.value[k]) return false;
        return [k, props.catalog[k]!.en, props.catalog[k]!.it, standard(k), draft.value[k]]
            .join(' ')
            .toLowerCase()
            .includes(query.value.toLowerCase().trim());
    }),
);
const rows = computed(() => keys.value.filter((k) => draft.value[k]).map((key) => ({ key, value: draft.value[key]! })));
const dirty = computed(
    () => props.version > 0 || keys.value.some((k) => (draft.value[k] || '') !== (props.changes[k] || '')),
);
watch([query, filter], () => (limit.value = 25));
function leave(e: MouseEvent) {
    if (dirty.value && !window.confirm(t('Abbandonare le modifiche non pubblicate?', 'Discard unpublished changes?')))
        e.preventDefault();
}
function save() {
    form.payload = JSON.stringify(rows.value);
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
        keys.value.map((key) => ({ key, value: draft.value[key] || standard(key) })),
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
        const values = new Map(
            parseFile(await file.text(), props.language, props.area, [...keys.value, ...aliases]).map((row) => [
                row.key,
                row.value,
            ]),
        );
        for (const k of keys.value) {
            const value = values.get(k) ?? values.get(props.catalog[k]!.legacy ?? '');
            if (value !== undefined) draft.value[k] = value === standard(k) ? '' : value;
        }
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
                <option value="all">{{ t('Tutte', 'All') }}</option>
                <option value="missing">{{ t('Mancanti', 'Missing') }}</option>
                <option value="custom">{{ t('Personalizzate', 'Custom') }}</option>
            </select>
            <Button size="sm" variant="secondary" @click="download(false)">↓ JSON</Button>
            <Button size="sm" variant="secondary" @click="download(true)">↓ CSV</Button>
            <label v-if="writable" class="cursor-pointer rounded-lg border border-zinc-300 px-3 py-2 focus-within:ring"
                >{{ t('Importa', 'Import') }}<input class="sr-only" type="file" accept=".json,.csv" @change="load"
            /></label>
        </div>
        <div
            class="sticky top-0 z-10 my-3 flex flex-wrap items-center gap-3 border-y border-zinc-200 bg-white py-3 text-sm"
        >
            <span>{{ matches.length }} {{ t('voci', 'entries') }} · Rev. {{ version || revision }}</span>
            <Button variant="secondary" size="sm" @click="preview = !preview">{{
                preview ? t('Modifica', 'Edit') : t('Anteprima', 'Preview')
            }}</Button>
            <Button v-if="writable" :disabled="form.processing || !dirty" size="sm" @click="save">{{
                t('Pubblica', 'Publish')
            }}</Button>
            <span v-if="dirty" class="text-amber-800">{{ t('Bozza non pubblicata', 'Unpublished draft') }}</span>
            <p v-if="error || form.errors.payload" class="w-full text-red-700" role="alert">
                {{ error || form.errors.payload }}
            </p>
        </div>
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
                    :placeholder="standard(k) || catalog[k]!.it"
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
