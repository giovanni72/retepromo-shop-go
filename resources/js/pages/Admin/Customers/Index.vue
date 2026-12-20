<script setup lang="ts">
import { Head, Link } from '@inertiajs/vue3';
import { computed, ref } from 'vue';

import Alert from '../../../components/Alert.vue';
import Badge from '../../../components/Badge.vue';
import FilterActions from '../../../components/admin/FilterActions.vue';
import ButtonLink from '../../../components/ButtonLink.vue';
import DataTable, { type DataTableColumn } from '../../../components/DataTable.vue';
import FormInput from '../../../components/FormInput.vue';
import FormSelect from '../../../components/FormSelect.vue';
import CustomerAccess from '../../../components/customer/CustomerAccess.vue';
import PageHeader from '../../../components/PageHeader.vue';
import ModelInput from '../../../components/catalog/ModelInput.vue';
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
const advanced = ref({ name: props.filters.name, email: props.filters.email, kind: props.filters.kind });
const advancedCount = computed(() => Object.values(advanced.value).filter(Boolean).length);
const advancedOpen = ref(
    advancedCount.value > 0 || Object.keys(advanced.value).some((key) => props.filterIssues[key]?.length),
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
        <input type="hidden" name="sort" :value="filters.sort" />
        <input type="hidden" name="dir" :value="filters.dir" />
        <div
            class="grid grid-cols-2 items-end gap-3 @md:grid-cols-3 @min-[54rem]:grid-cols-[2fr_1.4fr_1fr_6rem_auto] [&>*]:min-w-0"
        >
            <div class="col-span-full @min-[54rem]:col-span-1">
                <FormInput
                    id="customer-search"
                    name="q"
                    :label="t('Cerca', 'Search')"
                    :placeholder="t('Nome o email', 'Name or email')"
                    type="search"
                    maxlength="254"
                    :value="filters.q"
                    :error="error('q')"
                />
            </div>
            <FormSelect
                id="customer-group"
                name="group"
                :label="t('Gruppo', 'Group')"
                :options="groups"
                :model-value="filters.group"
                :error="error('group')"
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
                :label="t('Per pagina', 'Per page')"
                :options="pageSizes"
                :model-value="filters.per_page"
                :error="error('per_page')"
            />
            <FilterActions
                class="@md:@max-[54rem]:col-span-full"
                v-model="advancedOpen"
                :count="advancedCount"
                :reset-href="resetPath"
            />
        </div>
        <div
            v-show="advancedOpen"
            id="advanced-filters"
            class="grid gap-3 border-t border-zinc-200 pt-2.5 @md:grid-cols-3 [@media(scripting:none)]:grid! [&>*]:min-w-0"
            @invalid.capture="advancedOpen = true"
        >
            <ModelInput
                id="customer-name"
                name="name"
                :label="t('Nome', 'Name')"
                type="search"
                maxlength="120"
                v-model="advanced.name"
                :error="error('name')"
            />
            <ModelInput
                id="customer-email"
                name="email"
                label="Email"
                type="search"
                maxlength="120"
                v-model="advanced.email"
                :error="error('email')"
            />
            <FormSelect
                id="customer-kind"
                name="kind"
                :label="t('Tipo', 'Type')"
                :options="kinds"
                v-model="advanced.kind"
                :error="error('kind')"
            />
        </div>
    </form>
    <Alert v-if="error('sort') || error('dir')" tone="error">{{ error('sort') || error('dir') }}</Alert>
    <DataTable :columns="columns" :rows="customers.data" row-key="id" :caption="t('Clienti', 'Customers')">
        <template #cell-name="{ row }">
            <Link :href="path + '/' + row.id" class="font-semibold whitespace-nowrap text-mare-800 hover:underline">
                {{ row.name }}
            </Link>
        </template>
        <template #cell-kind="{ row }">
            {{ row.kind === 'business' ? t('Azienda', 'Business') : t('Privato', 'Individual') }}
        </template>
        <template #cell-active="{ row }">
            <Badge :variant="row.active ? 'cielo' : 'sabbia'">
                {{ row.active ? t('Attivo', 'Active') : t('Disattivato', 'Inactive') }}
            </Badge>
        </template>
        <template v-if="allowed('customers.impersonate')" #actions="{ row }">
            <CustomerAccess v-if="row.active" :id="row.id" icon-only />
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
