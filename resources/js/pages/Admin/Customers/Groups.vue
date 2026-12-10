<script setup lang="ts">
import DataTable from '../../../components/DataTable.vue';
import { Head, Link } from '@inertiajs/vue3';

import Card from '../../../components/Card.vue';
import CatalogPager from '../../../components/catalog/CatalogPager.vue';
import type { Page } from '../../../types/catalog';

type Group = {
    id: number;
    name_it: string;
    name_en: string;
    tier_count: number;
    quantity_discounts_enabled: boolean;
};

defineProps<{
    groups: Page<Group>;
    defaultGroupID: number;
    guestGroupID: number | null;
    canWrite: boolean;
    notice?: string | null;
}>();
defineOptions({ layout: { title: 'Gruppi cliente' } });
const path = '/admin/catalog/customer-groups';
</script>

<template>
    <Head title="Gruppi cliente" />
    <Link href="/admin/catalog/customers" class="w-fit text-sm font-medium text-brand-800 hover:underline">
        Torna ai clienti
    </Link>
    <p v-if="notice" role="status" class="rounded-lg border border-emerald-200 bg-emerald-50 p-3 text-emerald-900">
        {{ notice }}
    </p>
    <Card title="Gruppi cliente">
        <template #actions>
            <Link v-if="canWrite" :href="path + '/new'" class="text-sm font-semibold text-brand-800 hover:underline">
                Nuovo gruppo
            </Link>
        </template>
        <DataTable
            :rows="groups.data"
            row-key="id"
            :columns="[
                { key: 'name_it', label: 'Gruppo', rowHeader: true },
                { key: 'id', label: 'Assegnazione' },
                { key: 'tier_count', label: 'Sconti per quantità' },
            ]"
            caption="Gruppi cliente"
        >
            <template #cell-name_it="{ row: group }">
                <Link :href="path + '/' + group.id" class="font-semibold text-brand-800 hover:underline">
                    {{ group.name_it }}
                </Link>
                <span v-if="group.name_en !== group.name_it" class="block text-zinc-600">
                    {{ group.name_en }}
                </span>
            </template>
            <template #cell-id="{ row: group }">
                <span v-if="group.id === defaultGroupID" class="block">Predefinito</span>
                <span v-if="group.id === guestGroupID" class="block">Ospiti</span>
                <span v-if="group.id !== defaultGroupID && group.id !== guestGroupID">Manuale</span>
            </template>
            <template #cell-tier_count="{ row: group }">
                {{ group.quantity_discounts_enabled ? 'Attivi' : 'Disattivati' }}
                · {{ group.tier_count }} {{ group.tier_count === 1 ? 'fascia' : 'fasce' }}
            </template>
        </DataTable>
        <CatalogPager :page="groups" label="Pagine gruppi cliente" />
    </Card>
</template>
