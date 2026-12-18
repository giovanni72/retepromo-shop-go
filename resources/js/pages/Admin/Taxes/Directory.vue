<script setup lang="ts">
import ButtonLink from '../../../components/ButtonLink.vue';
import CatalogPager from '../../../components/catalog/CatalogPager.vue';
import { Head, Link } from '@inertiajs/vue3';
import PageNotices from '../../../components/PageNotices.vue';
import PageHeader from '../../../components/PageHeader.vue';
import { ref } from 'vue';

import Badge from '../../../components/Badge.vue';
import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import FormInput from '../../../components/FormInput.vue';
import FormSelect from '../../../components/FormSelect.vue';
import { useAdminPermissions } from '../../../composables/adminPermissions';
import type { Page } from '../../../types/catalog';
import TaxNav from './TaxNav.vue';

const props = defineProps<{
    directory: 'rates' | 'classes' | 'zones';
    path: string;
    querySuffix: string;
    filters: { q: string; status: string };
    rows: Page<{
        id: number;
        name: string;
        active: boolean;
        basis_points: number;
        rate_name: string;
        country_count: number;
        rule_count: number;
    }>;
    notice: string | null;
}>();
const titles = {
    rates: { plural: 'Aliquote', create: 'Nuova aliquota' },
    classes: { plural: 'Classi fiscali', create: 'Nuova classe fiscale' },
    zones: { plural: 'Zone fiscali', create: 'Nuova zona fiscale' },
};
const title = titles[props.directory];
const can = useAdminPermissions();
const status = ref(props.filters.status);
const percent = new Intl.NumberFormat('it', { maximumFractionDigits: 2 });
</script>

<template>
    <Head :title="title.plural" />
    <PageHeader
        :title="title.plural"
        description="Voci fiscali usate per calcolare l’IVA su prodotti, spedizioni e pagamenti."
    >
        <template #actions>
            <ButtonLink v-if="can('taxes.write')" :href="path + '/new' + querySuffix" icon="plus">
                {{ title.create }}
            </ButtonLink>
        </template>
        <template #nav><TaxNav :current="directory" /></template>
    </PageHeader>
    <PageNotices :notice="notice" />
    <Card>
        <form
            method="get"
            :action="path"
            role="search"
            class="grid items-end gap-3 sm:grid-cols-[minmax(12rem,2fr)_minmax(9rem,1fr)_auto]"
        >
            <FormInput id="fiscal-q" name="q" type="search" label="Cerca per nome" :value="filters.q" maxlength="120" />
            <FormSelect
                id="fiscal-status"
                name="status"
                v-model="status"
                label="Stato"
                :options="[
                    { value: '', label: 'Tutti' },
                    { value: 'active', label: 'Attive' },
                    { value: 'inactive', label: 'Disattivate' },
                ]"
            />
            <div class="flex min-h-11 items-center gap-3">
                <Button type="submit">Filtra</Button>
                <Link :href="path" class="text-sm font-semibold text-mare-800 hover:underline">Azzera</Link>
            </div>
        </form>
    </Card>
    <Card :title="title.plural" icon="tag">
        <template #actions
            ><span class="text-sm tabular-nums text-zinc-600">{{
                rows.total === 1 ? '1 risultato' : rows.total + ' risultati'
            }}</span></template
        >
        <p v-if="!rows.data.length" class="py-4 text-sm text-zinc-600">Nessun risultato.</p>
        <ul v-else class="divide-y divide-zinc-100">
            <li v-for="row in rows.data" :key="row.id" class="flex flex-wrap items-center justify-between gap-2 py-3">
                <div class="grid min-w-0 gap-1">
                    <Link
                        :href="path + '/' + row.id + querySuffix"
                        class="w-fit font-semibold break-words text-mare-800 hover:underline"
                        >{{ row.name }}</Link
                    >
                    <p class="text-sm text-zinc-600">
                        <template v-if="directory === 'zones'">
                            {{ row.country_count === 1 ? '1 paese' : row.country_count + ' paesi' }} ·
                            {{ row.rule_count === 1 ? '1 regola' : row.rule_count + ' regole' }}
                        </template>
                        <template v-else>
                            <span v-if="row.rate_name">{{ row.rate_name }} · </span
                            >{{ percent.format(row.basis_points / 100) }}%
                        </template>
                    </p>
                </div>
                <Badge :variant="row.active ? 'cielo' : 'sabbia'">{{ row.active ? 'Attiva' : 'Disattivata' }}</Badge>
            </li>
        </ul>
        <CatalogPager
            v-if="rows.last_page > 1"
            :page="rows"
            :label="'Pagine ' + title.plural.toLowerCase()"
            :preserve-scroll="false"
        />
    </Card>
</template>
