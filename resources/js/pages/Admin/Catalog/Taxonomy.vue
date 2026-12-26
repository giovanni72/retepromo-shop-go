<script setup lang="ts">
import FilterForm from '../../../components/admin/FilterForm.vue';
import FilterActions from '../../../components/admin/FilterActions.vue';
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import messagesIT from '../../../../translations/ui/adminCatalog.json';

import ButtonLink from '../../../components/ButtonLink.vue';
import CatalogPager from '../../../components/catalog/CatalogPager.vue';
import { Head, useForm } from '@inertiajs/vue3';
import PageNotices from '../../../components/PageNotices.vue';
import PageHeader from '../../../components/PageHeader.vue';
import { computed, ref } from 'vue';

import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import FormInput from '../../../components/FormInput.vue';
import FormSelect from '../../../components/FormSelect.vue';
import TaxonomyBranch, { type TaxonomyRow } from '../../../components/catalog/TaxonomyBranch.vue';
import { useAdminPermissions } from '../../../composables/adminPermissions';
import type { Page } from '../../../types/catalog';

const tr = useInterfaceLanguage(messagesIT);
const props = defineProps<{
    kind: 'categories' | 'brands';
    directoryPath: string;
    filters: { q: string; status: string };
    querySuffix: string;
    rows: Page<TaxonomyRow>;
    notice: string | null;
    centralUnavailable: boolean;
    categoryTemplate: { slug: string; name: string; parent: string }[] | null;
    copyResult: { added: number; existing: number; skipped: number } | null;
}>();
const copy = useForm({});
const templateBranches = computed(() => {
    const groups = new Map<string, { name: string; slug: string }[]>();
    const paths = new Map<string, { root: string; path: string }>();
    for (const row of props.categoryTemplate ?? []) {
        const parent = paths.get(row.parent);
        const root = parent?.root ?? row.slug;
        const path = parent?.path ? parent.path + ' / ' + row.name : row.name;
        paths.set(row.slug, { root, path: parent ? path : '' });
        const key = parent ? root : '';
        const children = groups.get(key) ?? [];
        children.push({ name: path, slug: row.slug });
        groups.set(key, children);
    }
    return groups;
});
const category = computed(() => props.kind === 'categories');
const title = computed(() => (category.value ? tr('Categorie', 'Categories') : tr('Marchi', 'Brands')));
const can = useAdminPermissions();
const status = ref(props.filters.status);
const children = computed(() => {
    const groups = new Map<number | null, TaxonomyRow[]>();
    for (const row of props.rows.data) {
        const group = groups.get(row.parent_id);
        if (group) group.push(row);
        else groups.set(row.parent_id, [row]);
    }
    return groups;
});

const listProps = ['rows', 'filters', 'querySuffix', 'notice', 'copyResult'];
</script>

<template>
    <Head :title="title" />
    <PageHeader
        :title="title"
        :description="
            category
                ? tr('Catalog categories tree and their visibility in showcase.')
                : tr('Brands of products, with logo and visibility in showcase.')
        "
    >
        <template #actions>
            <ButtonLink v-if="category && can('categories.write')" href="/admin/catalog/menu" variant="secondary">{{
                tr('Menu vetrina', 'Storefront menu')
            }}</ButtonLink>
            <ButtonLink
                v-if="$page.props.koalaEnabled && can('categories.write', 'brands.write')"
                href="/admin/catalog/references/import/koala"
                variant="secondary"
                >{{ tr('Import from Koala') }}</ButtonLink
            >
            <ButtonLink v-if="can(kind + '.write')" :href="directoryPath + '/new' + querySuffix" icon="plus">
                {{ category ? tr('New category') : tr('New brand name') }}
            </ButtonLink>
        </template>
    </PageHeader>
    <PageNotices :notice="notice" />
    <p v-if="centralUnavailable" role="status">
        {{
            tr('Albero del centrale temporaneamente non disponibile.', 'Central category tree temporarily unavailable.')
        }}
    </p>
    <template v-if="category && categoryTemplate?.length && can('categories.write')">
        <PageNotices
            v-if="copyResult"
            :notice="
                tr(
                    'Categorie aggiunte: :added. Già presenti: :existing. Saltate per conflitti locali: :skipped.',
                    'Categories added: :added. Already present: :existing. Skipped due to local conflicts: :skipped.',
                    copyResult,
                )
            "
        />
        <Card>
            <details>
                <summary class="cursor-pointer font-semibold">
                    {{ tr('Modello categorie del centrale', 'Central category template') }} ·
                    {{ categoryTemplate.length }}
                </summary>
                <p class="my-3 text-sm text-zinc-600">
                    {{
                        tr(
                            'Copia le categorie attive direttamente dal centrale. I rami in conflitto vengono saltati. Prodotti e categorie locali restano invariati. La copia è indipendente.',
                            'Copy active categories directly from the central catalog. Conflicting branches are skipped. Local products and categories stay unchanged. The copy is independent.',
                        )
                    }}
                </p>
                <div class="mb-4 grid gap-2 sm:grid-cols-2 lg:grid-cols-3">
                    <details
                        v-for="root in templateBranches.get('')"
                        :key="root.slug"
                        class="rounded-lg border border-zinc-200 p-3 text-sm"
                    >
                        <summary class="cursor-pointer font-semibold">{{ root.name }}</summary>
                        <ul class="mt-2 space-y-2">
                            <li v-for="branch in templateBranches.get(root.slug)" :key="branch.slug">
                                {{ branch.name }}
                            </li>
                        </ul>
                    </details>
                </div>
                <Button
                    :disabled="copy.processing"
                    @click="copy.post('/admin/catalog/references/import/central-categories')"
                    >{{ tr('Copia le categorie mancanti', 'Copy missing categories') }}</Button
                >
            </details>
        </Card>
    </template>
    <Card>
        <FilterForm
            :action="directoryPath"
            class="grid items-end gap-3 sm:grid-cols-[minmax(12rem,2fr)_minmax(9rem,1fr)_auto]"
            :only="listProps"
            v-slot="actions"
        >
            <FormInput
                id="taxonomy-q"
                :label="tr('Name or slug')"
                name="q"
                type="search"
                :value="filters.q"
                maxlength="120"
            />
            <FormSelect
                id="taxonomy-status"
                v-model="status"
                name="status"
                :label="tr('Status')"
                :options="[
                    { value: '', label: tr('Tutti', 'All items') },
                    { value: 'active', label: tr('Attivi', 'Active entries') },
                    { value: 'inactive', label: tr('Disattivati', 'Inactive entries') },
                ]"
            />
            <FilterActions v-bind="actions" />
        </FilterForm>
    </Card>
    <Card :title="category ? tr('Categories of catalogue') : tr('Brands of catalogue')" icon="cart">
        <template #actions>
            <span class="text-sm tabular-nums text-zinc-600">
                {{ rows.total === 1 ? tr('1 result') : rows.total + ' risultati' }}
            </span>
        </template>
        <p v-if="!rows.data.length" class="py-4 text-sm text-zinc-600">{{ tr('No results.') }}</p>
        <template v-else>
            <p v-if="rows.data.some((row) => row.context)" class="mb-3 text-sm text-zinc-600">
                {{ tr('The categories marked as ancestors help to recognize the branch and are not counted.') }}
            </p>
            <TaxonomyBranch
                :children="children"
                :directory-path="directoryPath"
                :query-suffix="querySuffix"
                :category="category"
            />
        </template>
        <CatalogPager
            :only="listProps"
            v-if="rows.last_page > 1"
            :page="rows"
            :label="tr('Pagine', 'Pages') + ' ' + title.toLowerCase()"
            :preserve-scroll="false"
        />
    </Card>
</template>
