<script setup lang="ts">
import { Head, Link } from '@inertiajs/vue3';

import Badge from '../../../components/Badge.vue';
import ButtonLink from '../../../components/ButtonLink.vue';
import CatalogPager from '../../../components/catalog/CatalogPager.vue';
import DataTable from '../../../components/DataTable.vue';
import PageHeader from '../../../components/PageHeader.vue';
import PageNotices from '../../../components/PageNotices.vue';
import type { Page } from '../../../types/catalog';

type Group = {
    id: number;
    name_it: string;
    name_en: string;
    tier_count: number;
    quantity_discounts_enabled: boolean;
    quantity_markup: boolean;
};

defineProps<{
    groups: Page<Group>;
    defaultGroupID: number;
    guestGroupID: number | null;
    canWrite: boolean;
    notice?: string | null;
}>();
const path = '/admin/catalog/customer-groups';
</script>

<template>
    <Head title="Gruppi clienti" />
    <PageHeader
        title="Gruppi clienti"
        back-href="/admin/catalog/customers"
        back-label="Clienti"
        description="Gruppi assegnati ai clienti, con il gruppo predefinito e i prezzi per quantità di ciascuno."
    >
        <template #actions>
            <ButtonLink v-if="canWrite" :href="path + '/new'" icon="plus">Nuovo gruppo</ButtonLink>
        </template>
    </PageHeader>
    <PageNotices :notice="notice" />
    <DataTable
        :rows="groups.data"
        row-key="id"
        :columns="[
            { key: 'name_it', label: 'Gruppo', rowHeader: true },
            { key: 'id', label: 'Assegnazione' },
            { key: 'tier_count', label: 'Prezzi per quantità' },
        ]"
        caption="Gruppi clienti"
        empty="Nessun gruppo clienti."
    >
        <template #cell-name_it="{ row: group }">
            <Link :href="path + '/' + group.id" class="font-semibold text-mare-800 hover:underline">
                {{ group.name_it }}
            </Link>
            <span v-if="group.name_en !== group.name_it" class="block text-zinc-600">
                {{ group.name_en }}
            </span>
        </template>
        <template #cell-id="{ row: group }">
            <span class="flex flex-wrap gap-1.5">
                <Badge v-if="group.id === defaultGroupID" variant="primary" dot>Predefinito</Badge>
                <Badge v-if="group.id === guestGroupID" variant="cielo">Ospiti</Badge>
                <span v-if="group.id !== defaultGroupID && group.id !== guestGroupID" class="text-zinc-600">
                    Manuale
                </span>
            </span>
        </template>
        <template #cell-tier_count="{ row: group }">
            {{ group.quantity_discounts_enabled ? (group.quantity_markup ? 'Ricarico' : 'Sconto') : 'Disattivati' }}
            · {{ group.tier_count }} {{ group.tier_count === 1 ? 'fascia' : 'fasce' }}
        </template>
    </DataTable>
    <CatalogPager :page="groups" label="Pagine gruppi cliente" />
</template>
