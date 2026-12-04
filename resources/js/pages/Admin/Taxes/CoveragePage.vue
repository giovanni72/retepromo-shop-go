<script setup lang="ts">
import { Head, Link, setLayoutProps } from '@inertiajs/vue3';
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
setLayoutProps({ title: 'Copertura fiscale' });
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
    <TaxNav current="coverage" />
    <Card title="Copertura fiscale per paese">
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
                ><input v-model="all" name="all" value="true" type="checkbox" /> Mostra tutti i paesi</label
            >
            <Button type="submit">Filtra</Button>
            <Link :href="path" class="self-center text-sm font-semibold text-brand-800 hover:underline">Azzera</Link>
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
                            class="font-semibold text-brand-800 hover:underline"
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
        <nav
            v-if="rows.last_page > 1"
            class="flex flex-wrap items-center justify-between gap-3 border-t border-zinc-200 pt-4 text-sm"
            aria-label="Pagine copertura fiscale"
        >
            <Link
                v-if="rows.prev_page_url"
                :href="rows.prev_page_url"
                class="font-semibold text-brand-800 hover:underline"
                >Precedente</Link
            >
            <span>Pagina {{ rows.current_page }} di {{ rows.last_page }}</span>
            <Link
                v-if="rows.next_page_url"
                :href="rows.next_page_url"
                class="font-semibold text-brand-800 hover:underline"
                >Successiva</Link
            >
        </nav>
    </Card>
</template>
