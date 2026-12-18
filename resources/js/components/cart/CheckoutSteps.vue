<script setup lang="ts">
import { Link } from '@inertiajs/vue3';
import { computed } from 'vue';

import Icon from '../Icon.vue';
import { useStoreLanguage } from '../../composables/storeLanguage';

const steps = ['cart', 'details', 'methods', 'done'] as const;
const props = defineProps<{ current: (typeof steps)[number]; cartHref?: string }>();
const { text } = useStoreLanguage();
const active = computed(() => steps.indexOf(props.current));
const labels = computed(() => ({
    cart: text('Carrello', 'Cart'),
    details: text('I tuoi dati', 'Your details'),
    methods: text('Consegna e pagamento', 'Shipping and payment'),
    done: text('Ordine inviato', 'Order placed'),
}));
</script>

<template>
    <ol class="grid grid-cols-4" :aria-label="text('Fasi dell’acquisto', 'Checkout steps')">
        <li
            v-for="(step, index) in steps"
            :key="step"
            :aria-current="index === active ? 'step' : undefined"
            class="relative grid justify-items-center gap-1.5 px-1 text-center text-xs sm:text-sm"
        >
            <span
                v-if="index"
                aria-hidden="true"
                class="absolute top-4 right-[calc(50%+1.5rem)] left-[calc(-50%+1.5rem)] h-0.5 -translate-y-1/2"
                :class="index <= active ? 'bg-brand-600' : 'bg-zinc-200'"
            />
            <span
                class="grid size-8 place-items-center rounded-full text-sm font-semibold ring-1 ring-inset"
                :class="
                    index < active
                        ? 'bg-brand-600 text-white ring-brand-600'
                        : index === active
                          ? 'bg-brand-50 text-brand-800 ring-2 ring-brand-600'
                          : 'bg-white text-zinc-500 ring-zinc-300'
                "
            >
                <Icon v-if="index < active" name="check" size="sm" />
                <template v-else>{{ index + 1 }}</template>
            </span>
            <Link
                v-if="step === 'cart' && cartHref && index < active"
                :href="cartHref"
                class="font-medium text-brand-800 hover:underline"
                >{{ labels[step] }}</Link
            >
            <span v-else :class="index === active ? 'font-semibold text-zinc-900' : 'text-zinc-600'">{{
                labels[step]
            }}</span>
        </li>
    </ol>
</template>
