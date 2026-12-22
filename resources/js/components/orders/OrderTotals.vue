<script setup lang="ts">
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/shop.json';

import { minorMoney } from '../../types/catalog';
import type { OrderSnapshot } from '../../types/orders';
import { useStoreLanguage } from '../../composables/storeLanguage';

const tr = useInterfaceLanguage(messagesIT);
const props = defineProps<{ snapshot: OrderSnapshot }>();
const { locale } = useStoreLanguage();
const money = (value: string | number) =>
    minorMoney(value, props.snapshot.currency, locale.value === 'en' ? 'en-GB' : 'it-IT');
</script>
<template>
    <dl class="grid gap-2 text-sm tabular-nums">
        <div v-if="snapshot.coupon" class="flex justify-between gap-3">
            <dt>Coupon {{ snapshot.coupon.code }}</dt>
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
