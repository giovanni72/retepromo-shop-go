<script setup lang="ts">
import PaymentConnections from '../../../components/admin/PaymentConnections.vue';
import ButtonLink from '../../../components/ButtonLink.vue';
import { Head, Link } from '@inertiajs/vue3';
import PageNotices from '../../../components/PageNotices.vue';
import PageHeader from '../../../components/PageHeader.vue';

import Badge from '../../../components/Badge.vue';
import Card from '../../../components/Card.vue';
import Icon from '../../../components/Icon.vue';
import { useAdminPermissions } from '../../../composables/adminPermissions';
import { freeShippingKind, shippingKinds } from '../../../types/cart';
import { minorMoney, moneyInput } from '../../../types/catalog';
import { countryLabel, methodKinds, type CheckoutMethod } from '../../../types/checkout-methods';

const props = defineProps<{
    ownerPayments?: boolean;
    family: 'shipping' | 'payments';
    path: string;
    currency: string;
    methods: (Pick<
        CheckoutMethod,
        'id' | 'name' | 'kind' | 'active' | 'fee_kind' | 'fee_value' | 'threshold_cents' | 'countries'
    > & { provider_id?: string; bank_needs_setup: boolean })[];
    notice: string | null;
}>();
const shipping = props.family === 'shipping';
const title = shipping ? 'Spedizioni' : 'Pagamenti';
const can = useAdminPermissions();
const creatable = methodKinds.filter((kind) => shippingKinds.includes(kind.value) === shipping);
const price = (cents: number) => minorMoney(cents, props.currency);
</script>

<template>
    <Head :title="title" />
    <PageHeader
        :title="title"
        :description="
            shipping
                ? 'Metodi di consegna offerti al checkout, con zone e costi.'
                : 'Metodi di pagamento offerti al checkout.'
        "
    />
    <PageNotices :notice="notice" />
    <PaymentConnections v-if="ownerPayments" :methods="methods" />
    <Card :title="shipping ? 'Metodi di consegna' : 'Metodi di pagamento'" icon="card">
        <ul v-if="methods.length" class="divide-y divide-zinc-100">
            <li
                v-for="method in methods"
                :key="method.id"
                class="flex flex-wrap items-start justify-between gap-3 py-3"
            >
                <div class="grid gap-1">
                    <Link :href="path + '/' + method.id" class="w-fit font-semibold text-mare-800 hover:underline">{{
                        method.name
                    }}</Link>
                    <p class="text-sm text-zinc-600">
                        {{ methodKinds.find((kind) => kind.value === method.kind)?.label ?? 'Pagamento online' }}
                        <span v-if="method.countries?.length">
                            · {{ method.countries.map(countryLabel).join(', ') }}</span
                        >
                        <span v-else-if="!shipping"> · Tutti i paesi abilitati</span>
                    </p>
                </div>
                <div class="flex flex-wrap items-center gap-3 text-sm text-zinc-600">
                    <span v-if="method.kind === freeShippingKind">Gratuita</span>
                    <span v-else>{{
                        method.fee_kind === 'percent' ? moneyInput(method.fee_value) + '%' : price(method.fee_value)
                    }}</span>
                    <span v-if="method.threshold_cents">
                        {{ shipping ? 'Gratuita da ' : 'Minimo ' }}{{ price(method.threshold_cents) }}
                    </span>
                    <Badge v-if="method.bank_needs_setup" variant="sabbia">Coordinate da verificare</Badge>
                    <Badge v-else :variant="method.active ? 'cielo' : 'sabbia'">{{
                        method.active ? 'Attivo' : 'Disattivato'
                    }}</Badge>
                </div>
            </li>
        </ul>
        <p v-else class="py-4 text-sm text-zinc-600">Nessun metodo configurato.</p>
    </Card>
    <Card
        v-if="can(shipping ? 'shipping.write' : 'payment_methods.write')"
        :title="shipping ? 'Aggiungi una spedizione' : 'Aggiungi un pagamento'"
        icon="card"
    >
        <div class="flex flex-wrap gap-3">
            <ButtonLink
                v-for="kind in creatable"
                :key="kind.value"
                :href="path + '/new?kind=' + kind.value"
                variant="secondary"
                icon="plus"
                >{{ kind.label }}</ButtonLink
            >
        </div>
    </Card>
</template>
