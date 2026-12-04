<script setup lang="ts">
import CommercialSummary from './CommercialSummary.vue';
import StatusLabel from './StatusLabel.vue';
import { useRegionalDate } from '../../composables/regionalDate';
import { useStoreLanguage } from '../../composables/storeLanguage';
import {
    type Order,
    orderStatus,
    paymentStatus,
    fulfillmentStatus,
    englishOrderStatus,
    englishPaymentStatus,
    englishFulfillmentStatus,
} from '../../types/orders';
defineProps<{ order: Order; lineIds?: number[] | null; showPaymentDate?: boolean }>();
const { text } = useStoreLanguage();
const regionalDate = useRegionalDate();
</script>
<template>
    <div class="flex flex-wrap gap-2 text-sm" :aria-label="text('Stato ordine', 'Order status')">
        <StatusLabel
            :name="
                text(
                    order.display_status?.name_it || orderStatus[order.status],
                    order.display_status?.name_en || englishOrderStatus[order.status],
                )
            "
            :color="order.display_status?.color"
        />
        <template v-if="order.status !== 'cancelled'">
            <span class="rounded bg-sabbia-100 px-2 py-1">
                {{ text(paymentStatus[order.payment_status], englishPaymentStatus[order.payment_status]) }}
                <time
                    v-if="showPaymentDate && order.payment_status === 'paid' && order.paid_at"
                    :datetime="order.paid_at"
                >
                    · {{ regionalDate(order.paid_at) }}
                </time>
            </span>
            <span class="rounded bg-sabbia-100 px-2 py-1">
                {{
                    text(
                        fulfillmentStatus[order.fulfillment_status],
                        englishFulfillmentStatus[order.fulfillment_status],
                    )
                }}
            </span>
        </template>
    </div>
    <CommercialSummary
        :snapshot="order.snapshot"
        :tracking-code="order.tracking_code"
        :tracking-carrier="order.tracking_carrier"
        :tracking-url="order.tracking_url"
        :order-id="order.id"
        :order-reference="order.reference"
        :line-ids="lineIds"
    />
</template>
