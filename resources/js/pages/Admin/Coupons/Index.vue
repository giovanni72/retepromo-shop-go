<script setup lang="ts">
import { Head, Link } from '@inertiajs/vue3';
import { ref } from 'vue';

import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import CatalogPager from '../../../components/catalog/CatalogPager.vue';
import FormInput from '../../../components/FormInput.vue';
import FormSelect from '../../../components/FormSelect.vue';
import { minorMoney, type Page } from '../../../types/catalog';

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
defineOptions({ layout: { title: 'Coupon' } });

const path = '/admin/settings/coupons';
const status = ref(props.filters.status);
const statuses = [
    { value: '', label: 'Tutti' },
    { value: 'active', label: 'Attivi' },
    { value: 'inactive', label: 'Disattivati' },
];
const percent = new Intl.NumberFormat('it-IT', { maximumFractionDigits: 2 });
const valueLabel = (coupon: Coupon) =>
    coupon.kind === 'percent' ? percent.format(coupon.value / 100) + '%' : minorMoney(coupon.value, props.currency);
const dateLabel = (date: string) => date.split('-').reverse().join('/');
</script>

<template>
    <Head title="Coupon" />
    <Card title="Coupon">
        <template #actions>
            <Link
                v-if="canWrite"
                :href="path + '/new' + suffix"
                class="text-sm font-semibold text-brand-800 hover:underline"
            >
                Nuovo coupon
            </Link>
        </template>
        <form method="get" :action="path" class="flex flex-wrap items-end gap-3">
            <FormInput id="coupon-search" name="q" label="Cerca per codice" maxlength="40" :value="filters.q" />
            <FormSelect id="coupon-status" v-model="status" name="status" label="Stato" :options="statuses" />
            <Button type="submit" variant="cielo">Filtra</Button>
            <Link v-if="suffix" :href="path" class="self-end pb-3 text-sm font-medium text-brand-800 hover:underline">
                Azzera filtri
            </Link>
        </form>
        <p v-if="!coupons.data.length" class="text-sm text-zinc-600">Nessun coupon trovato.</p>
        <ul v-else class="divide-y divide-zinc-100">
            <li v-for="item in coupons.data" :key="item.id" class="grid gap-1 py-3 text-sm">
                <Link
                    :href="path + '/' + item.id + suffix"
                    class="w-fit font-semibold text-brand-800 hover:underline"
                    >{{ item.code }}</Link
                >
                <p class="text-zinc-700">{{ valueLabel(item) }} · {{ item.active ? 'Attivo' : 'Disattivato' }}</p>
                <p class="text-zinc-600">
                    Utilizzi {{ item.uses }}<span v-if="item.usage_limit !== null"> / {{ item.usage_limit }}</span>
                    <template v-if="item.expires_on"> · Scadenza {{ dateLabel(item.expires_on) }}</template>
                </p>
            </li>
        </ul>
        <CatalogPager :page="coupons" label="Pagine coupon" />
    </Card>
</template>
