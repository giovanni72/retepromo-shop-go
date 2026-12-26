<script setup lang="ts">
import FilterForm from '../../../components/admin/FilterForm.vue';
import FilterActions from '../../../components/admin/FilterActions.vue';
import { useRegionalFormat } from '../../../composables/regionalFormat';
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import messagesIT from '../../../../translations/ui/adminPanel.json';

import { Head, Link } from '@inertiajs/vue3';
import ButtonLink from '../../../components/ButtonLink.vue';
import PageHeader from '../../../components/PageHeader.vue';
import { ref } from 'vue';

import Card from '../../../components/Card.vue';
import CatalogPager from '../../../components/catalog/CatalogPager.vue';
import FormInput from '../../../components/FormInput.vue';
import FormSelect from '../../../components/FormSelect.vue';
import { type Page } from '../../../types/catalog';
const formats = useRegionalFormat();

const tr = useInterfaceLanguage(messagesIT);
type Coupon = {
    id: number;
    code: string;
    kind: string;
    value: number;
    active: boolean;
    expires_on: string;
    usage_limit: number | null;
    uses: number;
};
const props = defineProps<{
    coupons: Page<Coupon>;
    currency: string;
    filters: { q: string; status: string };
    suffix: string;
    canWrite: boolean;
}>();

const path = '/admin/settings/coupons';
const status = ref(props.filters.status);
const statuses = [
    { value: '', label: tr('All') },
    { value: 'active', label: tr('Active [2]') },
    { value: 'inactive', label: tr('Inactive [2]') },
];
const percent = new Intl.NumberFormat(formats.locale.value, { maximumFractionDigits: 2 });
const valueLabel = (coupon: Coupon) =>
    coupon.kind === 'percent' ? percent.format(coupon.value / 100) + '%' : formats.money(coupon.value, props.currency);
const dateLabel = (date: string) => date.split('-').reverse().join('/');

const listProps = ['coupons', 'filters', 'suffix', 'currency', 'canWrite'];
</script>

<template>
    <Head :title="tr('Coupons')" />
    <PageHeader :title="tr('Coupons')" :description="tr('Discount codes that can be used by customers at checkout.')">
        <template #actions>
            <ButtonLink v-if="canWrite" :href="path + '/new' + suffix" icon="plus">{{ tr('New coupon') }}</ButtonLink>
        </template>
    </PageHeader>
    <Card>
        <FilterForm :action="path" class="flex flex-wrap items-end gap-3" :only="listProps" v-slot="actions">
            <FormInput id="coupon-search" name="q" :label="tr('Search by code')" maxlength="40" :value="filters.q" />
            <FormSelect id="coupon-status" v-model="status" name="status" :label="tr('Status')" :options="statuses" />
            <FilterActions v-bind="actions" />
        </FilterForm>
        <p v-if="!coupons.data.length" class="text-sm text-zinc-600">{{ tr('No coupons found.') }}</p>
        <ul v-else class="divide-y divide-zinc-100">
            <li v-for="item in coupons.data" :key="item.id" class="grid gap-1 py-3 text-sm">
                <Link :href="path + '/' + item.id + suffix" class="w-fit font-semibold text-mare-800 hover:underline">{{
                    item.code
                }}</Link>
                <p class="text-zinc-700">{{ valueLabel(item) }} · {{ item.active ? tr('Active') : tr('Inactive') }}</p>
                <p class="text-zinc-600">
                    {{ tr('Uses') }} {{ item.uses
                    }}<span v-if="item.usage_limit !== null"> / {{ item.usage_limit }}</span>
                    <template v-if="item.expires_on"> {{ tr('· Deadline') }} {{ dateLabel(item.expires_on) }}</template>
                </p>
            </li>
        </ul>
        <CatalogPager :only="listProps" :page="coupons" :label="tr('Pages coupon')" />
    </Card>
</template>
