<script setup lang="ts">
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import messagesIT from '../../../../translations/ui/adminCatalog.json';

import ButtonLink from '../../../components/ButtonLink.vue';
import CatalogPager from '../../../components/catalog/CatalogPager.vue';
import { Head, Link } from '@inertiajs/vue3';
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
}>();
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
    <Card>
        <form
            method="get"
            :action="directoryPath"
            role="search"
            class="grid items-end gap-3 sm:grid-cols-[minmax(12rem,2fr)_minmax(9rem,1fr)_auto]"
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
            <div class="flex min-h-11 items-center gap-3">
                <Button type="submit">{{ tr('Filter') }}</Button>
                <Link :href="directoryPath" class="text-sm font-semibold text-mare-800 hover:underline">{{
                    tr('Reset')
                }}</Link>
            </div>
        </form>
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
            v-if="rows.last_page > 1"
            :page="rows"
            :label="tr('Pagine', 'Pages') + ' ' + title.toLowerCase()"
            :preserve-scroll="false"
        />
    </Card>
</template>
