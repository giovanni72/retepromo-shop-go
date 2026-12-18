<script setup lang="ts">
import { computed } from 'vue';
import Icon from '../Icon.vue';
import type { IconName } from '../icons';
import { useRegionalDate } from '../../composables/regionalDate';
import { useStoreLanguage } from '../../composables/storeLanguage';
import { englishPaymentStatus, paymentStatus, type Order } from '../../types/orders';

const props = defineProps<{
    order: Order;
    dates?: { preparation?: string; shipment?: string; delivery?: string };
}>();
const regionalDate = useRegionalDate();
const { text } = useStoreLanguage();

type Step = { label: string; icon: IconName; done: boolean; detail: string };
const steps = computed(() => {
    const { order, dates = {} } = props;
    const reached = ['pending', 'preparing', 'shipped', 'delivered'].indexOf(order.fulfillment_status);
    const when = (date: string | undefined, fallback: string) => (date ? regionalDate(date, false) : fallback);
    const free = order.gross_cents === '0';
    const payment: Step = {
        label: text('Pagamento', 'Payment'),
        icon: 'card',
        done: free || order.payment_status !== 'pending',
        detail:
            free && order.payment_status === 'pending'
                ? text('Nessun importo dovuto', 'Nothing to pay')
                : order.payment_status === 'paid'
                  ? when(order.paid_at, text(paymentStatus.paid, englishPaymentStatus.paid))
                  : text(paymentStatus[order.payment_status], englishPaymentStatus[order.payment_status]),
    };
    const result: Step[] = [
        {
            label: text('Ricevuto', 'Received'),
            icon: 'cart',
            done: true,
            detail: regionalDate(order.created_at, false),
        },
        {
            label: text('Preparazione', 'Preparation'),
            icon: 'box',
            done: reached > 1,
            detail:
                reached === 0
                    ? text('Da avviare', 'Not started')
                    : reached === 1
                      ? text('In corso', 'In progress')
                      : when(dates.preparation, text('Completata', 'Completed')),
        },
        {
            label: text('Spedizione', 'Shipping'),
            icon: 'arrow-right',
            done: reached > 1,
            detail:
                reached > 1 ? when(dates.shipment, text('Spedito', 'Shipped')) : text('Da spedire', 'Not shipped yet'),
        },
        {
            label: text('Consegna', 'Delivery'),
            icon: 'home',
            done: reached > 2,
            detail:
                reached > 2
                    ? when(dates.delivery, text('Consegnato', 'Delivered'))
                    : text('Da consegnare', 'Not delivered yet'),
        },
    ];
    // Cash on delivery is collected by the courier, every other method before preparation.
    result.splice(order.snapshot.payment.kind === 'cash_on_delivery' ? result.length : 1, 0, payment);
    return result;
});
const current = computed(() => steps.value.findIndex((step) => !step.done));
</script>

<template>
    <ol
        :aria-label="text('Avanzamento dell’ordine', 'Order progress')"
        class="grid rounded-xl border border-zinc-200 bg-white px-5 py-4 shadow-xs sm:grid-cols-5"
    >
        <li
            v-for="(step, index) in steps"
            :key="step.label"
            :aria-current="index === current ? 'step' : undefined"
            class="relative flex gap-3 pb-4 last:pb-0 sm:flex-col sm:items-center sm:gap-2 sm:pb-0 sm:text-center"
        >
            <span
                v-if="index < steps.length - 1"
                aria-hidden="true"
                class="absolute top-9 bottom-0 left-[1.0625rem] w-0.5 sm:top-[1.0625rem] sm:right-[calc(-50%+1.5rem)] sm:bottom-auto sm:left-[calc(50%+1.5rem)] sm:h-0.5 sm:w-auto"
                :class="step.done && steps[index + 1]?.done ? 'bg-brand-600' : 'bg-zinc-200'"
            />
            <span
                class="grid size-9 shrink-0 place-items-center rounded-full ring-1 ring-inset"
                :class="
                    step.done
                        ? 'bg-brand-600 text-white ring-brand-600'
                        : index === current
                          ? 'bg-brand-500/10 text-brand-800 ring-2 ring-brand-600'
                          : 'bg-zinc-50 text-zinc-500 ring-zinc-200'
                "
            >
                <Icon :name="step.done ? 'check' : step.icon" size="md" />
            </span>
            <div class="text-sm">
                <p class="font-semibold" :class="step.done || index === current ? 'text-zinc-900' : 'text-zinc-600'">
                    {{ step.label
                    }}<span v-if="step.done" class="sr-only">&nbsp;{{ text('completato', 'completed') }}</span>
                </p>
                <p class="text-xs text-zinc-600">{{ step.detail }}</p>
            </div>
        </li>
    </ol>
</template>
