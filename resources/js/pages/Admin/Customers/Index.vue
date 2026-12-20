<script setup lang="ts">
import { Head, Link } from '@inertiajs/vue3';
import { computed } from 'vue';

import Alert from '../../../components/Alert.vue';
import Badge from '../../../components/Badge.vue';
import Button from '../../../components/Button.vue';
import ButtonLink from '../../../components/ButtonLink.vue';
import DataTable, { type DataTableColumn } from '../../../components/DataTable.vue';
import FormInput from '../../../components/FormInput.vue';
import FormSelect from '../../../components/FormSelect.vue';
import CustomerAccess from '../../../components/customer/CustomerAccess.vue';
import PageHeader from '../../../components/PageHeader.vue';
import CatalogPager from '../../../components/catalog/CatalogPager.vue';
import { useAdminLanguage } from '../../../composables/adminLanguage';
import { useAdminPermissions } from '../../../composables/adminPermissions';
import type { Page } from '../../../types/catalog';

type Customer = { id: number; name: string; email: string; group: string; kind: string; active: boolean };
type Filters = Record<'q' | 'name' | 'email' | 'group' | 'kind' | 'state' | 'sort' | 'dir' | 'per_page', string>;
type Sort = 'name' | 'email' | 'group' | 'kind' | 'state';

const props = defineProps<{
    customers: Page<Customer>;
    groups: { id: number; name: string }[];
    filters: Filters;
    filterIssues: Record<string, string[]>;
    pageSizes: number[];
}>();

const path = '/admin/catalog/customers';
const { locale, t } = useAdminLanguage();
const allowed = useAdminPermissions();
const all = computed(() => ({ value: '', label: t('Tutti', 'All') }));
const groups = computed(() => [
    all.value,
    ...props.groups.map((group) => ({ value: String(group.id), label: group.name })),
]);
const kinds = computed(() => [
    all.value,
    { value: 'private', label: t('Privato', 'Individual') },
    { value: 'business', label: t('Azienda', 'Business') },
]);
const states = computed(() => [
    all.value,
    { value: 'active', label: t('Attivi', 'Active') },
    { value: 'inactive', label: t('Disattivati', 'Inactive') },
]);
const pageSizes = computed(() => props.pageSizes.map((size) => ({ value: String(size), label: String(size) })));
const hasFilters = computed(() =>
    ['q', 'name', 'email', 'group', 'kind', 'state'].some((key) => props.filters[key as keyof Filters]),
);
const resetPath = computed(() => path + '?per_page=' + encodeURIComponent(props.filters.per_page));
const error = (key: string) => props.filterIssues[key]?.[0];

function sortLink(key: Sort) {
    const current = props.filters.sort === key;
    const direction = props.filters.dir === 'desc' ? 'descending' : 'ascending';
    const query = new URLSearchParams();
    for (const [field, value] of Object.entries(props.filters)) {
        if (value) query.set(field, value);
    }
    query.set('sort', key);
    query.set('dir', current && direction === 'ascending' ? 'desc' : 'asc');
    return { href: path + '?' + query, direction: current ? direction : undefined } as const;
}

const columns = computed<DataTableColumn<Customer>[]>(() => [
    { key: 'name', label: t('Nome', 'Name'), sort: sortLink('name') },
    { key: 'email', label: 'Email', sort: sortLink('email') },
    { key: 'group', label: t('Gruppo', 'Group'), sort: sortLink('group') },
    { key: 'kind', label: t('Tipo', 'Type'), sort: sortLink('kind') },
    { key: 'active', label: t('Stato', 'Status'), sort: sortLink('state') },
]);
</script>

<template>
    <Head :title="t('Clienti', 'Customers')" />
    <PageHeader
        :title="t('Clienti', 'Customers')"
        :description="
            t(
                'Clienti registrati nel negozio, con gruppo, tipo e stato dell’account.',
                'Customers registered in the store, with group, type and account status.',
            )
        "
    >
        <template #actions>
            <ButtonLink v-if="allowed('customers.create')" :href="path + '/new'" icon="plus">
                {{ t('Nuovo cliente', 'New customer') }}
            </ButtonLink>
        </template>
    </PageHeader>
    <form
        method="get"
        :action="path"
        role="search"
        :aria-label="t('Filtra clienti', 'Filter customers')"
        class="admin-filters"
    >
        <div class="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
            <input type="hidden" name="sort" :value="filters.sort" />
            <input type="hidden" name="dir" :value="filters.dir" />
            <FormInput
                id="customer-name"
                name="name"
                :label="t('Nome', 'Name')"
                type="search"
                maxlength="120"
                :value="filters.name"
                :error="error('name')"
            />
            <FormInput
                id="customer-email"
                name="email"
                label="Email"
                type="search"
                maxlength="120"
                :value="filters.email"
                :error="error('email')"
            />
            <FormSelect
                id="customer-group"
                name="group"
                :label="t('Gruppo', 'Group')"
                :options="groups"
                :model-value="filters.group"
                :error="error('group')"
            />
            <FormSelect
                id="customer-kind"
                name="kind"
                :label="t('Tipo', 'Type')"
                :options="kinds"
                :model-value="filters.kind"
                :error="error('kind')"
            />
            <FormSelect
                id="customer-state"
                name="state"
                :label="t('Stato', 'Status')"
                :options="states"
                :model-value="filters.state"
                :error="error('state')"
            />
            <FormSelect
                id="customer-page-size"
                name="per_page"
                :label="t('Clienti per pagina', 'Customers per page')"
                :options="pageSizes"
                :model-value="filters.per_page"
                :error="error('per_page')"
            />
            <FormInput
                v-if="filters.q || error('q')"
                id="customer-search"
                name="q"
                :label="t('Nome o email', 'Name or email')"
                type="search"
                maxlength="254"
                :value="filters.q"
                :error="error('q')"
            />
            <div class="flex flex-wrap items-center gap-3 sm:col-span-2 xl:col-span-3">
                <Button type="submit">{{ t('Filtra', 'Apply filters') }}</Button>
                <Link
                    v-if="
                        hasFilters ||
                        Object.keys(filterIssues).length ||
                        filters.sort !== 'name' ||
                        filters.dir !== 'asc'
                    "
                    :href="resetPath"
                    class="text-sm font-medium text-mare-800 hover:underline"
                >
                    {{ t('Azzera filtri', 'Clear filters') }}
                </Link>
            </div>
        </div>
    </form>
    <Alert v-if="error('sort') || error('dir')" tone="error">{{ error('sort') || error('dir') }}</Alert>
    <DataTable :columns="columns" :rows="customers.data" row-key="id" :caption="t('Clienti', 'Customers')">
        <template #cell-name="{ row }">
            <Link :href="path + '/' + row.id" class="font-semibold whitespace-nowrap text-mare-800 hover:underline">
                {{ row.name }}
            </Link>
            <CustomerAccess v-if="row.active" :id="row.id" />
        </template>
        <template #cell-kind="{ row }">
            {{ row.kind === 'business' ? t('Azienda', 'Business') : t('Privato', 'Individual') }}
        </template>
        <template #cell-active="{ row }">
            <Badge :variant="row.active ? 'cielo' : 'sabbia'">
                {{ row.active ? t('Attivo', 'Active') : t('Disattivato', 'Inactive') }}
            </Badge>
        </template>
        <template #empty>
            {{
                Object.keys(filterIssues).length
                    ? t('Correggi i filtri per visualizzare i clienti.', 'Correct the filters to view customers.')
                    : t('Nessun cliente trovato.', 'No customers found.')
            }}
        </template>
    </DataTable>
    <CatalogPager :page="customers" :label="t('Pagine clienti', 'Customer pages')" :locale="locale" />
</template>
