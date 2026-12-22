<script setup lang="ts">
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/shop.json';

import type { BankDetails } from '../../types/orders';

const tr = useInterfaceLanguage(messagesIT);

defineProps<{ bank: BankDetails; orderID?: number; orderReference?: string }>();
</script>
<template>
    <dl class="grid gap-1 text-sm">
        <div class="flex flex-wrap gap-x-2">
            <dt class="font-semibold">{{ tr('Beneficiary') }}</dt>
            <dd>{{ bank.beneficiary }}</dd>
        </div>
        <div class="flex flex-wrap gap-x-2">
            <dt class="font-semibold">IBAN</dt>
            <dd class="break-all tabular-nums">{{ bank.iban }}</dd>
        </div>
        <div v-if="bank.bic" class="flex flex-wrap gap-x-2">
            <dt class="font-semibold">BIC/SWIFT</dt>
            <dd class="break-all">{{ bank.bic }}</dd>
        </div>
        <div v-if="orderReference || orderID" class="flex flex-wrap gap-x-2">
            <dt class="font-semibold">{{ tr('Payment reference') }}</dt>
            <dd>{{ tr('Order') }} {{ orderReference || '#' + orderID }}</dd>
        </div>
    </dl>
</template>
