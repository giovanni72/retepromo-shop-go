<script setup lang="ts">
import FormCheckbox from '../../../components/FormCheckbox.vue';
import CatalogPager from '../../../components/catalog/CatalogPager.vue';
import { Head, Link } from '@inertiajs/vue3';
import PageHeader from '../../../components/PageHeader.vue';
import { ref } from 'vue';

import Badge from '../../../components/Badge.vue';
import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import DataTable from '../../../components/DataTable.vue';
import FormInput from '../../../components/FormInput.vue';
import type { Page } from '../../../types/catalog';
import TaxNav from './TaxNav.vue';
import type { TaxCoverageRow, TaxZone } from './zones';

const props = defineProps<{
    rows: Page<TaxCoverageRow & { country_name: string }>;
    zones: TaxZone[];
    filters: { q: string; all: boolean };
}>();
const path = '/admin/settings/taxes/coverage';
const all = ref(props.filters.all);
const zones = new Map(props.zones.map((zone) => [zone.id, zone]));
const columns = [
    { key: 'country_name', label: 'Paese' },
    { key: 'enabled', label: 'Checkout' },
    { key: 'zone_id', label: 'Zona fiscale' },
    { key: 'direct_rules', label: 'Per paese', align: 'right' },
    { key: 'zone_rules', label: 'Per zona', align: 'right' },
    { key: 'fallback', label: 'Aliquota base', align: 'right' },
] as const;
</script>

<template>
    <Head title="Copertura fiscale" />
    <PageHeader
        title="Copertura fiscale"
        description="Come ogni paese ricava l’aliquota: regola specifica, zona fiscale o aliquota base."
    >
        <template #nav><TaxNav current="coverage" /></template>
    </PageHeader>
    <Card title="Copertura fiscale per paese" icon="tag">
        <p class="text-sm text-zinc-600">
            Numero di classi fiscali che usano una regola per paese, una regola di zona o l’aliquota base.
        </p>
        <form method="get" :action="path" role="search" class="flex flex-wrap items-end gap-3">
            <FormInput
                id="fiscal-coverage-q"
                name="q"
                type="search"
                label="Paese o codice"
                :value="filters.q"
                maxlength="80"
            />
            <label class="flex min-h-11 items-center gap-2 text-sm"
                ><FormCheckbox v-model="all" name="all" value="true" /> Mostra tutti i paesi</label
            >
            <Button type="submit">Filtra</Button>
            <Link :href="path" class="self-center text-sm font-semibold text-mare-800 hover:underline">Azzera</Link>
        </form>
        <DataTable :columns="[...columns]" :rows="rows.data" row-key="country" caption="Copertura fiscale per paese">
            <template #cell-country_name="{ row }">{{ row.country_name }} · {{ row.country }}</template>
            <template #cell-enabled="{ row }">
                <Badge :variant="row.enabled ? 'cielo' : 'sabbia'">{{
                    row.enabled ? 'Abilitato' : 'Disabilitato'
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
                        <span v-if="!zone.active"> · Disattivata</span>
                    </template>
                    <span v-else>—</span>
                </template>
            </template>
            <template #empty>
                {{
                    filters.q || filters.all
                        ? 'Nessun paese corrisponde alla ricerca.'
                        : 'Nessun paese abilitato al checkout.'
                }}
            </template>
        </DataTable>
        <CatalogPager
            v-if="rows.last_page > 1"
            :page="rows"
            label="Pagine copertura fiscale"
            :preserve-scroll="false"
        />
    </Card>
</template>
