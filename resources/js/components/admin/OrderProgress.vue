<script setup lang="ts">
import { computed } from 'vue';
import Icon from '../Icon.vue';
import type { IconName } from '../icons';
import { useRegionalDate } from '../../composables/regionalDate';
import { paymentStatus, type Order } from '../../types/orders';

const props = defineProps<{
    order: Order;
    dates: { preparation?: string; shipment?: string; delivery?: string };
}>();
const regionalDate = useRegionalDate();

type Step = { label: string; icon: IconName; done: boolean; detail: string };
const steps = computed(() => {
    const { order, dates } = props;
    const reached = ['pending', 'preparing', 'shipped', 'delivered'].indexOf(order.fulfillment_status);
    const when = (date: string | undefined, fallback: string) => (date ? regionalDate(date, false) : fallback);
    const free = order.gross_cents === '0';
    const payment: Step = {
        label: 'Pagamento',
        icon: 'card',
        done: free || order.payment_status !== 'pending',
        detail:
            free && order.payment_status === 'pending'
                ? 'Nessun importo dovuto'
                : order.payment_status === 'paid'
                  ? when(order.paid_at, paymentStatus.paid)
                  : paymentStatus[order.payment_status],
    };
    const result: Step[] = [
        { label: 'Ricevuto', icon: 'cart', done: true, detail: regionalDate(order.created_at, false) },
        {
            label: 'Preparazione',
            icon: 'box',
            done: reached > 1,
            detail: reached === 0 ? 'Da avviare' : reached === 1 ? 'In corso' : when(dates.preparation, 'Completata'),
        },
        {
            label: 'Spedizione',
            icon: 'arrow-right',
            done: reached > 1,
            detail: reached > 1 ? when(dates.shipment, 'Spedito') : 'Da spedire',
        },
        {
            label: 'Consegna',
            icon: 'home',
            done: reached > 2,
            detail: reached > 2 ? when(dates.delivery, 'Consegnato') : 'Da consegnare',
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
        aria-label="Avanzamento dell’ordine"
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
                :class="step.done && steps[index + 1]?.done ? 'bg-mare-600' : 'bg-zinc-200'"
            />
            <span
                class="grid size-9 shrink-0 place-items-center rounded-full ring-1 ring-inset"
                :class="
                    step.done
                        ? 'bg-mare-600 text-white ring-mare-600'
                        : index === current
                          ? 'bg-mare-500/10 text-mare-800 ring-2 ring-mare-600'
                          : 'bg-zinc-50 text-zinc-500 ring-zinc-200'
                "
            >
                <Icon :name="step.done ? 'check' : step.icon" size="md" />
            </span>
            <div class="text-sm">
                <p class="font-semibold" :class="step.done || index === current ? 'text-zinc-900' : 'text-zinc-600'">
                    {{ step.label }}<span v-if="step.done" class="sr-only"> completato</span>
                </p>
                <p class="text-xs text-zinc-600">{{ step.detail }}</p>
            </div>
        </li>
    </ol>
</template>
