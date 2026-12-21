<script setup lang="ts">
import type { Totals } from '../../types/orders';
import BankCoordinates from '../orders/BankCoordinates.vue';
import type { BankDetails } from '../../types/orders';
import { useStoreLanguage } from '../../composables/storeLanguage';
import PriceAmount from '../../components/PriceAmount.vue';
import { useStoreMoney } from '../../composables/storeMoney';

export type MethodOption = {
    id: number;
    provider_id?: string;
    name: string;
    name_en?: string;
    instructions: string;
    instructions_en?: string;
    delivery_days: number | null;
    fee: Totals;
    bank?: BankDetails;
};

defineProps<{
    name: string;
    label: string;
    options: MethodOption[];
    currency: string;
    disabled?: boolean;
    required?: boolean;
}>();
const model = defineModel<number>({ required: true });
const { text } = useStoreLanguage();
const { priceParts } = useStoreMoney();
const instructions = (method: MethodOption) => text(method.instructions, method.instructions_en || method.instructions);
</script>

<template>
    <fieldset class="grid gap-2" :disabled="disabled">
        <legend class="sr-only">{{ label }}</legend>
        <label
            v-for="method in options"
            :key="method.id"
            class="flex cursor-pointer items-start gap-3 rounded-lg border border-zinc-200 px-4 py-3 text-sm transition-colors hover:border-zinc-400 has-checked:border-brand-600 has-checked:bg-brand-50/60 has-checked:ring-1 has-checked:ring-brand-600 has-focus-visible:outline-2 has-focus-visible:outline-offset-2 has-focus-visible:outline-brand-600 has-disabled:cursor-default"
        >
            <input
                :id="name + '-' + method.id"
                type="radio"
                class="mt-0.5 size-4 shrink-0 accent-brand-600"
                :name="name"
                :value="method.id"
                :checked="model === method.id"
                :required="required"
                @change="model = method.id"
            />
            <span class="grid min-w-0 grow gap-1">
                <span class="flex flex-wrap items-baseline justify-between gap-x-3">
                    <span class="font-semibold wrap-anywhere text-zinc-900">{{
                        text(method.name, method.name_en || method.name)
                    }}</span>
                    <span class="font-medium tabular-nums text-zinc-900"
                        ><template v-if="method.fee.gross === '0'">{{ text('Gratis', 'Free') }}</template
                        ><PriceAmount v-else :parts="priceParts(method.fee.net, method.fee.gross, currency)"
                    /></span>
                </span>
                <span v-if="method.delivery_days !== null" class="text-zinc-600">
                    {{ text('Consegna in', 'Delivery in') }} {{ method.delivery_days }}
                    {{ method.delivery_days === 1 ? text('giorno', 'day') : text('giorni', 'days') }}
                </span>
                <template v-if="model === method.id">
                    <span v-if="method.provider_id === 'payment-paypal'" class="text-zinc-600">{{
                        text(
                            'Completa il pagamento su PayPal e ritorna al negozio.',
                            'Complete payment on PayPal and return to the store.',
                        )
                    }}</span>
                    <span v-if="instructions(method)" class="whitespace-pre-line text-zinc-600">{{
                        instructions(method)
                    }}</span>
                    <BankCoordinates v-if="method.bank" :bank="method.bank" class="mt-1" />
                </template>
            </span>
        </label>
    </fieldset>
</template>
