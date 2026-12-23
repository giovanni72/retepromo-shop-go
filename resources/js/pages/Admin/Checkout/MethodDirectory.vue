<script setup lang="ts">
import { useRegionalFormat } from '../../../composables/regionalFormat';
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import messagesIT from '../../../../translations/ui/adminPanel.json';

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
import { moneyInput } from '../../../types/catalog';
import { countryLabel, methodKinds, type CheckoutMethod } from '../../../types/checkout-methods';
const formats = useRegionalFormat();

const tr = useInterfaceLanguage(messagesIT);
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
const title = shipping ? tr('Spedizioni', 'Shipping methods') : tr('Pagamenti', 'Payments');
const can = useAdminPermissions();
const creatable = methodKinds.filter((kind) => shippingKinds.includes(kind.value) === shipping);
const price = (cents: number) => formats.money(cents, props.currency);
</script>

<template>
    <Head :title="title" />
    <PageHeader
        :title="title"
        :description="
            shipping
                ? tr('Delivery methods offered at checkout, with areas and costs.')
                : tr('Payment methods offered at checkout.')
        "
    />
    <PageNotices :notice="notice" />
    <PaymentConnections v-if="ownerPayments" :methods="methods" />
    <Card :title="shipping ? tr('Methods of delivery') : tr('Payment Methods')" icon="card">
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
                        {{
                            methodKinds.find((kind) => kind.value === method.kind)?.label ??
                            tr('Pagamento online', 'Online payment')
                        }}
                        <span v-if="method.countries?.length">
                            · {{ method.countries.map(countryLabel).join(', ') }}</span
                        >
                        <span v-else-if="!shipping"> {{ tr('· All countries enabled') }}</span>
                    </p>
                </div>
                <div class="flex flex-wrap items-center gap-3 text-sm text-zinc-600">
                    <span v-if="method.kind === freeShippingKind">{{ tr('Free') }}</span>
                    <span v-else>{{
                        method.fee_kind === 'percent' ? moneyInput(method.fee_value) + '%' : price(method.fee_value)
                    }}</span>
                    <span v-if="method.threshold_cents">
                        {{ shipping ? tr('Free from ') : tr('Minimum ') }}{{ price(method.threshold_cents) }}
                    </span>
                    <Badge v-if="method.bank_needs_setup" variant="sabbia">{{
                        tr('Coordinates to be verified')
                    }}</Badge>
                    <Badge v-else :variant="method.active ? 'cielo' : 'sabbia'">{{
                        method.active ? tr('Active') : tr('Inactive')
                    }}</Badge>
                </div>
            </li>
        </ul>
        <p v-else class="py-4 text-sm text-zinc-600">{{ tr('No configured method.') }}</p>
    </Card>
    <Card
        v-if="can(shipping ? 'shipping.write' : 'payment_methods.write')"
        :title="shipping ? tr('Add a shipment') : tr('Add a payment')"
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
