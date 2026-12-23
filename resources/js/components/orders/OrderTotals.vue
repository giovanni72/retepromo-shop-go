<script setup lang="ts">
import { useRegionalFormat } from '../../composables/regionalFormat';
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/shop.json';

import type { OrderSnapshot } from '../../types/orders';
const formats = useRegionalFormat();

const tr = useInterfaceLanguage(messagesIT);
const props = defineProps<{ snapshot: OrderSnapshot }>();

const money = (value: string | number) => formats.money(value, props.snapshot.currency);
</script>
<template>
    <dl class="grid gap-2 text-sm tabular-nums">
        <div v-if="snapshot.coupon" class="flex justify-between gap-3">
            <dt>{{ tr('Coupon', 'Coupon') }} {{ snapshot.coupon.code }}</dt>
            <dd>−{{ money(snapshot.coupon.discount) }}</dd>
        </div>
        <div class="flex justify-between gap-3">
            <dt>
                {{ tr('Shipping') }}
                <span class="price-tax">{{ tr('including VAT') }}</span>
            </dt>
            <dd>{{ money(snapshot.shipping.fee.gross) }}</dd>
        </div>
        <div class="flex justify-between gap-3">
            <dt>
                {{ tr('Fee') }}
                <span class="price-tax">{{ tr('including VAT') }}</span>
            </dt>
            <dd>{{ money(snapshot.payment.fee.gross) }}</dd>
        </div>
        <div class="flex justify-between gap-3">
            <dt>{{ tr('Subtotal before tax') }}</dt>
            <dd>{{ money(snapshot.totals.net) }}</dd>
        </div>
        <div class="flex justify-between gap-3">
            <dt>{{ tr('VAT') }}</dt>
            <dd>{{ money(snapshot.totals.tax) }}</dd>
        </div>
        <div class="flex justify-between gap-3 border-t border-zinc-200 pt-2 font-semibold">
            <dt>{{ tr('Total') }}</dt>
            <dd>{{ money(snapshot.totals.gross) }}</dd>
        </div>
    </dl>
</template>
