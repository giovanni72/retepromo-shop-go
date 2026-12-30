<script setup lang="ts">
import FilterForm from '../../../components/admin/FilterForm.vue';
import FilterActions from '../../../components/admin/FilterActions.vue';
import { Head, Link, useForm } from '@inertiajs/vue3';
import { ref } from 'vue';
import Alert from '../../../components/Alert.vue';
import PageHeader from '../../../components/PageHeader.vue';
import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import { useRegistry } from '../../../composables/storeLanguage';
import { useAdminLanguage } from '../../../composables/adminLanguage';
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
const tr = useInterfaceLanguage({});
type Row = {
    rich: boolean;
    subject: string;
    seoTitle: string;
    seoDescription: string;
    id: number;
    secondary: number;
    version: string;
    name: string;
    description: string;
    source: string;
    original: string;
};
const props = defineProps<{
    filters: { locale: string; kind: string; search: string; page: number };
    kinds: Record<string, boolean>;
    rows: Row[] | null;
    more: boolean;
}>();
const { t } = useAdminLanguage();
const { languageNames } = useRegistry();
const base = '/admin/settings/translations';
const path = base + '/entries';
const labels: Record<string, string> = {
    home: 'Home',
    print_types: t('Tecniche', 'Techniques'),
    print_positions: t('Posizioni', 'Positions'),
    print_codes: t('Codici stampa', 'Print codes'),
    print_lists: t('Listini stampa', 'Print lists'),
    shipping: t('Spedizioni', 'Shipping'),
    payments: t('Pagamenti', 'Payments'),
    statuses: t('Stati ordine', 'Order statuses'),
    pages: t('Pagine', 'Pages'),
    banners: 'Banner',
    popups: 'Popup',
    categories: t('Categorie', 'Categories'),
    brands: t('Marchi', 'Brands'),
    options: t('Opzioni', 'Options'),
    values: t('Valori opzione', 'Option values'),
    attributes: t('Attributi', 'Attributes'),
    groups: t('Gruppi di attributi', 'Attribute groups'),
    specifications: t('Specifiche prodotto', 'Product specifications'),
};
const title = t('Catalogo e contenuti', 'Catalog and content');
const form = useForm({
    ...props.filters,
    id: 0,
    secondary: 0,
    version: '',
    name: '',
    description: '',
    rich: false,
    subject: '',
    seoTitle: '',
    seoDescription: '',
});
const search = ref(props.filters.search);
const current = ref<Row>();
function edit(row: Row) {
    current.value = row;
    form.clearErrors();
    form.id = row.id;
    form.secondary = row.secondary;
    form.version = row.version;
    form.name = row.name;
    form.description = row.description;
    form.rich = row.rich;
    form.subject = row.subject;
    form.seoTitle = row.seoTitle;
    form.seoDescription = row.seoDescription;
}
function url(kind: string, page = 0, search = '') {
    return path + '?' + new URLSearchParams({ locale: props.filters.locale, kind, page: String(page), search });
}
function save() {
    form.put(path, { preserveState: 'errors', preserveScroll: true });
}

const listProps = ['rows', 'filters', 'more'];
</script>
<template>
    <Head :title="title" />
    <PageHeader :title="title + ' · ' + languageNames[filters.locale]"
        ><template #actions
            ><Link class="text-sm underline" :href="base + '?locale=' + filters.locale">{{
                t('Lingue e traduzioni', 'Languages and translations')
            }}</Link></template
        ></PageHeader
    >
    <nav class="flex flex-wrap gap-2">
        <Link
            v-for="k in Object.keys(kinds).sort()"
            :key="k"
            class="rounded-lg border p-2 text-sm"
            :class="k === filters.kind ? 'bg-mare-700 text-white' : 'bg-white'"
            :href="url(k)"
            >{{ labels[k] }}</Link
        >
        <Link
            v-if="'pages' in kinds"
            class="rounded-lg border bg-white p-2 text-sm"
            :href="base + '/home?locale=' + filters.locale"
            >{{ t('Sezioni della home', 'Home page sections') }}</Link
        >
    </nav>
    <Card :title="labels[filters.kind]">
        <FilterForm
            :action="path"
            class="flex flex-wrap gap-2"
            :only="listProps"
            :reset-href="url(filters.kind)"
            v-slot="actions"
        >
            <input type="hidden" name="locale" :value="filters.locale" /><input
                type="hidden"
                name="kind"
                :value="filters.kind"
            />
            <input
                name="search"
                type="search"
                maxlength="200"
                v-model="search"
                class="min-w-0 grow rounded-lg border p-2"
                :placeholder="t('Nome originale o ID', 'Original name or ID')"
            />
            <FilterActions v-bind="actions" />
        </FilterForm>
        <p v-if="!rows?.length" class="p-3 text-sm">{{ t('Nessun risultato', 'No results') }}</p>
        <div
            v-for="row in rows"
            :key="row.id + '-' + row.secondary"
            class="grid gap-4 border-b py-4 text-sm md:grid-cols-2"
        >
            <div class="break-words">
                <span class="text-xs text-zinc-500">#{{ row.id }} {{ row.secondary || '' }}</span>
                <p class="font-medium">{{ row.source }}</p>
                <p class="line-clamp-4">{{ row.original }}</p>
            </div>
            <form
                v-if="current?.id === row.id && current.secondary === row.secondary"
                class="grid gap-2"
                @submit.prevent="save"
            >
                <label v-if="filters.kind === 'statuses'"
                    >{{ t('Oggetto email', 'Email subject') }}
                    <input
                        class="w-full rounded border p-2"
                        maxlength="160"
                        v-model="form.subject"
                        :lang="filters.locale" /> <small v-text="'{ordine} · {stato} · {cliente}'"
                /></label>
                <input
                    v-model="form.name"
                    :aria-label="tr('Traduzione', 'Translation')"
                    class="rounded border p-2"
                    :lang="filters.locale"
                />
                <textarea
                    v-if="
                        [
                            'statuses',
                            'home',
                            'brands',
                            'categories',
                            'pages',
                            'popups',
                            'shipping',
                            'payments',
                            'banners',
                        ].includes(filters.kind)
                    "
                    v-model="form.description"
                    :placeholder="filters.kind === 'banners' ? 'URL' : tr('Testo', 'Text')"
                    :aria-label="tr('Descrizione', 'Description')"
                    class="rounded border p-2"
                    rows="5"
                    :lang="filters.locale"
                />
                <template v-if="filters.kind === 'pages' || filters.kind === 'home'"
                    ><label v-if="filters.kind === 'pages'"><input type="checkbox" v-model="form.rich" /> HTML</label
                    ><input
                        v-model="form.seoTitle"
                        class="rounded border p-2"
                        :placeholder="tr('Titolo SEO', 'SEO title')"
                    /><textarea
                        v-model="form.seoDescription"
                        class="rounded border p-2"
                        :placeholder="tr('Descrizione SEO', 'SEO description')"
                    />
                </template>
                <Alert v-if="form.errors.name || form.errors.description" tone="error">{{
                    form.errors.name || form.errors.description
                }}</Alert>
                <div class="flex gap-3">
                    <Button size="sm" type="submit" :disabled="form.processing">{{ t('Pubblica', 'Publish') }}</Button
                    ><button type="button" @click="current = undefined">{{ t('Annulla', 'Cancel') }}</button>
                </div>
            </form>
            <div v-else class="break-words">
                <p>{{ row.name || '—' }}</p>
                <p class="line-clamp-4">{{ row.description }}</p>
                <button v-if="kinds[filters.kind]" class="text-mare-700 underline" @click="edit(row)">
                    {{ t('Modifica', 'Edit') }}
                </button>
            </div>
        </div>
        <nav class="flex justify-between py-3">
            <Link
                v-if="filters.page"
                preserve-scroll
                :only="listProps"
                :href="url(filters.kind, filters.page - 1, filters.search)"
                >{{ t('Precedente', 'Previous') }}</Link
            ><Link
                v-if="more"
                preserve-scroll
                :only="listProps"
                :href="url(filters.kind, filters.page + 1, filters.search)"
                >{{ t('Successiva', 'Next') }}</Link
            >
        </nav>
    </Card>
</template>
