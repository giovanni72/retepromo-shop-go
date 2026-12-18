<script setup lang="ts">
import FormCheckbox from '../../../components/FormCheckbox.vue';
import { computed, ref, watch } from 'vue';

import Badge from '../../../components/Badge.vue';
import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import DataTable from '../../../components/DataTable.vue';
import ModelInput from '../../../components/catalog/ModelInput.vue';
import type { TaxCoverageRow, TaxZone } from './zones';

const props = defineProps<{
    coverage: TaxCoverageRow[];
    zones: TaxZone[];
    countryOptions: { value: string; label: string }[];
}>();
const emit = defineEmits<{ edit: [zone: TaxZone] }>();
const page = ref(1);
const query = ref('');
const all = ref(false);
const pageSize = 20;
const zonesByID = computed(() => new Map(props.zones.map((zone) => [zone.id, zone])));
const countries = computed(() => new Map(props.countryOptions.map(({ value, label }) => [value, label])));
const countryName = (code: string) => countries.value.get(code) ?? code;
const columns = [
    { key: 'country', label: 'Paese' },
    { key: 'enabled', label: 'Checkout' },
    { key: 'zone_id', label: 'Zona fiscale' },
    { key: 'direct_rules', label: 'Per paese', align: 'right' },
    { key: 'zone_rules', label: 'Per zona', align: 'right' },
    { key: 'fallback', label: 'Aliquota base', align: 'right' },
] as const;
const filtered = computed(() => {
    const search = query.value.trim().toLocaleLowerCase('it');
    return props.coverage
        .filter(
            (row) =>
                (all.value || row.enabled) &&
                (row.country.toLowerCase().includes(search) ||
                    countryName(row.country).toLocaleLowerCase('it').includes(search)),
        )
        .sort((a, b) => countryName(a.country).localeCompare(countryName(b.country), 'it'));
});
const pages = computed(() => Math.max(1, Math.ceil(filtered.value.length / pageSize)));
const rows = computed(() => filtered.value.slice((page.value - 1) * pageSize, page.value * pageSize));
watch([query, all], () => (page.value = 1));
watch(pages, (count) => (page.value = Math.min(page.value, count)));
</script>

<template>
    <Card title="Copertura fiscale" icon="tag">
        <p class="mb-4 text-sm text-zinc-600">
            Per ogni paese vedi quante classi usano una regola specifica, una zona fiscale o l’aliquota base.
        </p>
        <div class="mb-4 flex flex-wrap items-end gap-4">
            <ModelInput id="tax-coverage-search" v-model="query" label="Cerca per paese o codice" maxlength="80" />
            <label class="flex min-h-11 items-center gap-2 text-sm">
                <FormCheckbox v-model="all" /> Mostra tutti i paesi
            </label>
        </div>
        <DataTable :columns="[...columns]" :rows="rows" row-key="country" caption="Copertura fiscale per paese">
            <template #cell-country="{ row }">{{ countryName(row.country) }} · {{ row.country }}</template>
            <template #cell-enabled="{ row }">
                <Badge :variant="row.enabled ? 'primary' : 'sabbia'">{{
                    row.enabled ? 'Abilitato' : 'Disabilitato'
                }}</Badge>
            </template>
            <template #cell-zone_id="{ row }">
                <template v-for="zone in [zonesByID.get(row.zone_id ?? 0)]" :key="row.country">
                    <Button v-if="zone" size="sm" variant="secondary" @click="emit('edit', zone)">{{
                        zone.name
                    }}</Button>
                    <Badge v-if="zone && !zone.active" class="ml-1" variant="sabbia">Disattivata</Badge>
                    <span v-if="!zone">—</span>
                </template>
            </template>
            <template #empty>
                {{ query || all ? 'Nessun paese corrisponde alla ricerca.' : 'Nessun paese abilitato al checkout.' }}
            </template>
        </DataTable>
        <nav v-if="pages > 1" class="mt-4 flex flex-wrap items-center gap-3" aria-label="Pagine copertura fiscale">
            <Button size="sm" variant="secondary" :disabled="page === 1" @click="page--">Precedente</Button>
            <span class="text-sm" aria-live="polite">Pagina {{ page }} di {{ pages }}</span>
            <Button size="sm" variant="secondary" :disabled="page === pages" @click="page++">Successiva</Button>
        </nav>
    </Card>
</template>
