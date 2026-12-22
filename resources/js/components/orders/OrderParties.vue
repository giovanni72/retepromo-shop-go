<script setup lang="ts">
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/shop.json';

import { computed } from 'vue';
import Card from '../Card.vue';
import type { OrderSnapshot } from '../../types/orders';
import { useStoreLanguage } from '../../composables/storeLanguage';

const tr = useInterfaceLanguage(messagesIT);
const props = defineProps<{ snapshot: OrderSnapshot; showGroup?: boolean }>();
const { text } = useStoreLanguage();
const phone = computed(() => props.snapshot.checkout_details?.contact?.account_phone || props.snapshot.address.phone);
function joined(...parts: (string | undefined)[]) {
    return parts.filter(Boolean).join(' ');
}
function addressLines(address: Record<string, string>, kind: 'shipping' | 'billing') {
    const field = (name: string) => address[kind + '_' + name];
    return [
        joined(field('street'), field('number')),
        field('extra') ?? '',
        joined(field('postal'), field('city'), field('region') && `(${field('region')})`, field('country')),
    ];
}
const delivery = computed(() => {
    const address = props.snapshot.address;
    return [
        address.shipping_company ?? '',
        joined(address.recipient_first_name, address.recipient_last_name),
        ...addressLines(address, 'shipping'),
        address.phone && address.phone !== phone.value ? tr('Phone ') + address.phone : '',
    ].filter(Boolean);
});
const billing = computed(() => {
    const data = props.snapshot.billing ?? {};
    return [
        data.billing_company ?? '',
        joined(data.billing_first_name, data.billing_last_name),
        ...addressLines(data, 'billing'),
        data.vat_id ? tr('VAT number ') + data.vat_id : '',
        data.tax_id ? tr('Tax identification number ') + data.tax_id : '',
        data.recipient_code ? tr('Recipient code ') + data.recipient_code : '',
        data.pec ? 'PEC ' + data.pec : '',
    ].filter(Boolean);
});
</script>

<template>
    <div class="grid items-start gap-6 md:grid-cols-2 print:grid-cols-2 print:gap-3">
        <Card :title="tr('Customer')" icon="users">
            <div class="grid gap-1 text-sm">
                <p class="font-semibold text-zinc-900">{{ snapshot.name }}</p>
                <a :href="'mailto:' + snapshot.email" class="w-fit wrap-anywhere text-brand-800 hover:underline">{{
                    snapshot.email
                }}</a>
                <a v-if="phone" :href="'tel:' + phone" class="w-fit text-brand-800 hover:underline">{{ phone }}</a>
                <p v-if="showGroup && snapshot.group_name" class="text-zinc-600">
                    {{ tr('Group') }} {{ snapshot.group_name }}
                </p>
            </div>
            <section v-if="billing.length" class="grid gap-1 border-t border-zinc-100 pt-3 text-sm">
                <h3 class="font-semibold text-zinc-900">{{ tr('Billing') }}</h3>
                <p v-for="line in billing" :key="line" class="wrap-anywhere">{{ line }}</p>
            </section>
            <slot name="customer" />
        </Card>
        <Card :title="tr('Delivery')" icon="home">
            <div class="grid gap-1 text-sm">
                <p class="font-semibold text-zinc-900">
                    {{ text(snapshot.shipping.name, snapshot.shipping.name_en || snapshot.shipping.name) }}
                </p>
                <p v-for="line in delivery" :key="line" class="wrap-anywhere">{{ line }}</p>
                <p v-if="snapshot.shipping.instructions" class="whitespace-pre-line text-zinc-600">
                    {{
                        text(
                            snapshot.shipping.instructions,
                            snapshot.shipping.instructions_en || snapshot.shipping.instructions,
                        )
                    }}
                </p>
            </div>
            <div v-if="snapshot.address.delivery_notes" class="rounded-lg bg-sabbia-200/50 px-3 py-2 text-sm">
                <p class="text-xs font-medium text-zinc-600">{{ tr('Delivery notes') }}</p>
                <p class="wrap-anywhere whitespace-pre-wrap">{{ snapshot.address.delivery_notes }}</p>
            </div>
            <slot name="delivery" />
        </Card>
    </div>
</template>
