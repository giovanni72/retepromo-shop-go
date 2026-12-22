<script lang="ts">
import type { Order } from '../../types/orders';

import { payments, proofs, type CustomerStatus } from './customerStatus';
export type OrderSummary = CustomerStatus & { pickup_order?: boolean } & Pick<
        Order,
        'id' | 'reference' | 'currency' | 'gross_cents' | 'created_at' | 'status' | 'display_status'
    >;
</script>

<script setup lang="ts">
import { useRegionalFormat } from '../../composables/regionalFormat';
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/shop.json';

import { Link } from '@inertiajs/vue3';

import Icon from '../Icon.vue';
import StatusLabel from './StatusLabel.vue';
import { useRegionalDate } from '../../composables/regionalDate';
import { useStoreLanguage } from '../../composables/storeLanguage';
import { englishOrderStatus, orderStatus } from '../../types/orders';
const formats = useRegionalFormat();

const tr = useInterfaceLanguage(messagesIT);
defineProps<{ orders: OrderSummary[] }>();
const { path, text } = useStoreLanguage();
const regionalDate = useRegionalDate();
</script>

<template>
    <ul class="-mx-5 -my-5 divide-y divide-zinc-100">
        <li v-for="order in orders" :key="order.id">
            <Link
                :href="
                    path('/account/orders/' + order.reference) +
                    (order.customer_proof === 'awaiting_confirmation' ? '#proof' : '')
                "
                class="group flex flex-wrap items-center gap-2 px-5 py-4 hover:bg-zinc-50 focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-brand-600"
            >
                <span
                    class="grid min-w-0 grow basis-full sm:basis-0 gap-x-4 gap-y-2 sm:grid-cols-[minmax(0,1fr)_auto] sm:items-center"
                >
                    <span class="grid gap-0.5">
                        <span class="font-semibold wrap-anywhere text-zinc-900 group-hover:text-brand-800">{{
                            order.reference
                        }}</span>
                        <time :datetime="order.created_at" class="text-sm text-zinc-600">{{
                            regionalDate(order.created_at)
                        }}</time>
                    </span>
                    <StatusLabel
                        class="w-fit"
                        :name="
                            order.pickup_order && order.display_status?.role === 'shipped'
                                ? tr('Collection')
                                : order.pickup_order && order.display_status?.role === 'delivered'
                                  ? tr('Collected')
                                  : text(
                                        order.display_status?.name_it || orderStatus[order.status],
                                        order.display_status?.name_en || englishOrderStatus[order.status],
                                    )
                        "
                        :color="order.display_status?.color"
                    />
                    <span class="flex flex-wrap gap-x-5 gap-y-1 text-sm text-zinc-600 sm:col-span-2">
                        <span
                            >{{ tr('Payment') }} ·
                            <strong>{{
                                text(payments[order.customer_payment][0], payments[order.customer_payment][1])
                            }}</strong></span
                        >
                        <span
                            v-if="order.customer_proof"
                            :class="{
                                'rounded bg-amber-100 px-2 text-amber-950':
                                    order.customer_proof === 'awaiting_confirmation',
                            }"
                            >{{ tr('Proof') }} ·
                            <strong>{{
                                text(proofs[order.customer_proof][0], proofs[order.customer_proof][1])
                            }}</strong></span
                        >
                    </span>
                </span>
                <span class="text-right font-semibold tabular-nums text-zinc-900 sm:w-28">{{
                    formats.money(order.gross_cents, order.currency)
                }}</span>
                <Icon name="arrow-right" size="sm" class="text-zinc-400 group-hover:text-brand-800" />
            </Link>
        </li>
    </ul>
</template>
