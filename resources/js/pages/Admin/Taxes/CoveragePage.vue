<script setup lang="ts">
import FilterForm from '../../../components/admin/FilterForm.vue';
import FilterActions from '../../../components/admin/FilterActions.vue';
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import messagesIT from '../../../../translations/ui/adminPanel.json';

import FormCheckbox from '../../../components/FormCheckbox.vue';
import CatalogPager from '../../../components/catalog/CatalogPager.vue';
import { Head, Link } from '@inertiajs/vue3';
import PageHeader from '../../../components/PageHeader.vue';
import { ref } from 'vue';

import Badge from '../../../components/Badge.vue';
import Card from '../../../components/Card.vue';
import DataTable from '../../../components/DataTable.vue';
import FormInput from '../../../components/FormInput.vue';
import type { Page } from '../../../types/catalog';
import TaxNav from './TaxNav.vue';
import type { TaxCoverageRow, TaxZone } from './zones';

const tr = useInterfaceLanguage(messagesIT);
const props = defineProps<{
    rows: Page<TaxCoverageRow & { country_name: string }>;
    zones: TaxZone[];
    filters: { q: string; all: boolean };
}>();
const path = '/admin/settings/taxes/coverage';
const all = ref(props.filters.all);
const zones = new Map(props.zones.map((zone) => [zone.id, zone]));
const columns = [
    { key: 'country_name', label: tr('Country') },
    { key: 'enabled', label: 'Checkout' },
    { key: 'zone_id', label: tr('Taxation') },
    { key: 'direct_rules', label: tr('By country'), align: 'right' },
    { key: 'zone_rules', label: tr('Per zone'), align: 'right' },
    { key: 'fallback', label: tr('Base tax rate'), align: 'right' },
] as const;

const listProps = ['rows', 'filters', 'zones'];
</script>

<template>
    <Head :title="tr('Tax cover')" />
    <PageHeader
        :title="tr('Tax cover')"
        :description="tr('As each country gets the rate: specific rule, tax area or basic rate.')"
    >
        <template #nav><TaxNav current="coverage" /></template>
    </PageHeader>
    <Card :title="tr('Tax cover by country')" icon="tag">
        <p class="text-sm text-zinc-600">
            {{ tr('Number of tax classes that use a rule per country, an area rule or the basic rate.') }}
        </p>
        <FilterForm :action="path" class="flex flex-wrap items-end gap-3" :only="listProps" v-slot="actions">
            <FormInput
                id="fiscal-coverage-q"
                name="q"
                type="search"
                :label="tr('Country or code')"
                :value="filters.q"
                maxlength="80"
            />
            <label class="flex min-h-11 items-center gap-2 text-sm"
                ><FormCheckbox v-model="all" name="all" value="true" /> {{ tr('Show all countries') }}</label
            >
            <FilterActions v-bind="actions" />
        </FilterForm>
        <DataTable
            :columns="[...columns]"
            :rows="rows.data"
            row-key="country"
            :caption="tr('Copertura fiscale per paese', 'Tax coverage by country')"
        >
            <template #cell-country_name="{ row }">{{ row.country_name }} · {{ row.country }}</template>
            <template #cell-enabled="{ row }">
                <Badge :variant="row.enabled ? 'cielo' : 'sabbia'">{{
                    row.enabled ? tr('Enabled') : tr('Disabled')
                }}</Badge>
            </template>
            <template #cell-zone_id="{ row }">
                <template v-for="zone in [zones.get(row.zone_id ?? 0)]" :key="row.country">
                    <template v-if="zone">
                        <Link
                            :href="'/admin/settings/taxes/zones/' + zone.id"
                            class="font-semibold text-mare-800 hover:underline"
                            >{{ zone.name }}</Link
                        >
                        <span v-if="!zone.active"> {{ tr('· Disabled') }}</span>
                    </template>
                    <span v-else>—</span>
                </template>
            </template>
            <template #empty>
                {{
                    filters.q || filters.all
                        ? tr('No country matches the search.')
                        : tr('No country allowed to checkout.')
                }}
            </template>
        </DataTable>
        <CatalogPager
            :only="listProps"
            v-if="rows.last_page > 1"
            :page="rows"
            :label="tr('Pages fiscal coverage')"
            :preserve-scroll="false"
        />
    </Card>
</template>
