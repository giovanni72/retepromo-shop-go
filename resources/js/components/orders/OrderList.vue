<script lang="ts">
import type { Order } from '../../types/orders';

export type OrderSummary = Pick<
    Order,
    'id' | 'reference' | 'currency' | 'gross_cents' | 'created_at' | 'status' | 'display_status'
>;
</script>

<script setup lang="ts">
import { Link } from '@inertiajs/vue3';

import Icon from '../Icon.vue';
import StatusLabel from './StatusLabel.vue';
import { useRegionalDate } from '../../composables/regionalDate';
import { useStoreLanguage } from '../../composables/storeLanguage';
import { minorMoney } from '../../types/catalog';
import { englishOrderStatus, orderStatus } from '../../types/orders';

defineProps<{ orders: OrderSummary[] }>();
const { path, text, locale } = useStoreLanguage();
const regionalDate = useRegionalDate();
</script>

<template>
    <ul class="-mx-5 -my-5 divide-y divide-zinc-100">
        <li v-for="order in orders" :key="order.id">
            <Link
                :href="path('/account/orders/' + order.reference)"
                class="group flex items-center gap-4 px-5 py-4 hover:bg-zinc-50 focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-brand-600"
            >
                <span class="grid min-w-0 grow gap-x-4 gap-y-2 sm:grid-cols-[minmax(0,1fr)_auto] sm:items-center">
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
                            text(
                                order.display_status?.name_it || orderStatus[order.status],
                                order.display_status?.name_en || englishOrderStatus[order.status],
                            )
                        "
                        :color="order.display_status?.color"
                    />
                </span>
                <span class="text-right font-semibold tabular-nums text-zinc-900 sm:w-28">{{
                    minorMoney(order.gross_cents, order.currency, locale === 'en' ? 'en-GB' : 'it-IT')
                }}</span>
                <Icon name="arrow-right" size="sm" class="text-zinc-400 group-hover:text-brand-800" />
            </Link>
        </li>
    </ul>
</template>
