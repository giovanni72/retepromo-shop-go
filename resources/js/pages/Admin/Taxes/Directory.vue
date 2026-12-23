<script setup lang="ts">
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import messagesIT from '../../../../translations/ui/adminPanel.json';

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

const tr = useInterfaceLanguage(messagesIT);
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
    rates: { plural: tr('Aliquote', 'Tax rates'), create: tr('Nuova aliquota', 'New tax rate') },
    classes: { plural: tr('Classi fiscali', 'Tax classes'), create: tr('Nuova classe fiscale', 'New tax class') },
    zones: { plural: tr('Zone fiscali', 'Tax zones'), create: tr('Nuova zona fiscale', 'New tax zone') },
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
        :description="tr('Tax rates used to calculate VAT on products, shipments and payments.')"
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
            <FormInput
                id="fiscal-q"
                name="q"
                type="search"
                :label="tr('Search by name')"
                :value="filters.q"
                maxlength="120"
            />
            <FormSelect
                id="fiscal-status"
                name="status"
                v-model="status"
                :label="tr('Status')"
                :options="[
                    { value: '', label: tr('Tutti', 'All items') },
                    { value: 'active', label: tr('Attive', 'Active items') },
                    { value: 'inactive', label: tr('Disattivate', 'Inactive items') },
                ]"
            />
            <div class="flex min-h-11 items-center gap-3">
                <Button type="submit">{{ tr('Filter') }}</Button>
                <Link :href="path" class="text-sm font-semibold text-mare-800 hover:underline">{{ tr('Reset') }}</Link>
            </div>
        </form>
    </Card>
    <Card :title="title.plural" icon="tag">
        <template #actions
            ><span class="text-sm tabular-nums text-zinc-600">{{
                rows.total === 1 ? tr('1 result') : rows.total + ' risultati'
            }}</span></template
        >
        <p v-if="!rows.data.length" class="py-4 text-sm text-zinc-600">{{ tr('No results.') }}</p>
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
                            {{ row.country_count === 1 ? tr('1 country') : row.country_count + ' paesi' }} ·
                            {{ row.rule_count === 1 ? tr('1 rule') : row.rule_count + ' regole' }}
                        </template>
                        <template v-else>
                            <span v-if="row.rate_name">{{ row.rate_name }} · </span
                            >{{ percent.format(row.basis_points / 100) }}%
                        </template>
                    </p>
                </div>
                <Badge :variant="row.active ? 'cielo' : 'sabbia'">{{
                    row.active ? tr('Enable') : tr('Disabled [2]')
                }}</Badge>
            </li>
        </ul>
        <CatalogPager
            v-if="rows.last_page > 1"
            :page="rows"
            :label="tr('Pagine', 'Pages') + ' ' + title.plural.toLowerCase()"
            :preserve-scroll="false"
        />
    </Card>
</template>
