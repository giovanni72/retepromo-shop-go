<script setup lang="ts">
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import messagesIT from '../../../../translations/ui/adminPanel.json';

import FormCheckbox from '../../../components/FormCheckbox.vue';
import { computed, ref, watch } from 'vue';

import Badge from '../../../components/Badge.vue';
import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import DataTable from '../../../components/DataTable.vue';
import ModelInput from '../../../components/catalog/ModelInput.vue';
import type { TaxCoverageRow, TaxZone } from './zones';

const tr = useInterfaceLanguage(messagesIT);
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
    { key: 'country', label: tr('Country') },
    { key: 'enabled', label: 'Checkout' },
    { key: 'zone_id', label: tr('Taxation') },
    { key: 'direct_rules', label: tr('By country'), align: 'right' },
    { key: 'zone_rules', label: tr('Per zone'), align: 'right' },
    { key: 'fallback', label: tr('Base tax rate'), align: 'right' },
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
    <Card :title="tr('Tax cover')" icon="tag">
        <p class="mb-4 text-sm text-zinc-600">
            {{ tr('For each country see how many classes use a specific rule, a tax area or the basic rate.') }}
        </p>
        <div class="mb-4 flex flex-wrap items-end gap-4">
            <ModelInput
                id="tax-coverage-search"
                v-model="query"
                :label="tr('Search by country or code')"
                maxlength="80"
            />
            <label class="flex min-h-11 items-center gap-2 text-sm">
                <FormCheckbox v-model="all" /> {{ tr('Show all countries') }}
            </label>
        </div>
        <DataTable
            :columns="[...columns]"
            :rows="rows"
            row-key="country"
            :caption="tr('Copertura fiscale per paese', 'Tax coverage by country')"
        >
            <template #cell-country="{ row }">{{ countryName(row.country) }} · {{ row.country }}</template>
            <template #cell-enabled="{ row }">
                <Badge :variant="row.enabled ? 'primary' : 'sabbia'">{{
                    row.enabled ? tr('Enabled') : tr('Disabled')
                }}</Badge>
            </template>
            <template #cell-zone_id="{ row }">
                <template v-for="zone in [zonesByID.get(row.zone_id ?? 0)]" :key="row.country">
                    <Button v-if="zone" size="sm" variant="secondary" @click="emit('edit', zone)">{{
                        zone.name
                    }}</Button>
                    <Badge v-if="zone && !zone.active" class="ml-1" variant="sabbia">{{ tr('Disabled [2]') }}</Badge>
                    <span v-if="!zone">—</span>
                </template>
            </template>
            <template #empty>
                {{ query || all ? tr('No country matches the search.') : tr('No country allowed to checkout.') }}
            </template>
        </DataTable>
        <nav v-if="pages > 1" class="mt-4 flex flex-wrap items-center gap-3" :aria-label="tr('Pages fiscal coverage')">
            <Button size="sm" variant="secondary" :disabled="page === 1" @click="page--">{{ tr('Previous') }}</Button>
            <span class="text-sm" aria-live="polite"
                >{{ tr('Page [2]') }} {{ page }} {{ tr('of [2]') }} {{ pages }}</span
            >
            <Button size="sm" variant="secondary" :disabled="page === pages" @click="page++">{{ tr('Next') }}</Button>
        </nav>
    </Card>
</template>
