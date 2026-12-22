<script setup lang="ts">
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/shop.json';

import { computed } from 'vue';
import Icon from '../Icon.vue';
import { useStoreLanguage } from '../../composables/storeLanguage';
import type { Order } from '../../types/orders';
import { progress } from './customerStatus';

const tr = useInterfaceLanguage(messagesIT);
const props = defineProps<{ order: Order; produced: boolean }>();
const { text } = useStoreLanguage();
const steps = computed(() => progress(props.order, props.produced));
</script>
<template>
    <ol
        v-if="steps.length"
        :aria-label="tr('Order progress')"
        class="grid rounded-xl border border-zinc-200 bg-white p-5 shadow-xs sm:grid-flow-col sm:auto-cols-fr"
    >
        <li
            v-for="(step, i) in steps"
            :key="step.label[1]"
            :aria-current="step.reached && !steps[i + 1]?.reached ? 'step' : undefined"
            class="relative flex items-center gap-3 pb-5 text-sm font-medium last:pb-0 sm:flex-col sm:pb-0 sm:text-center"
            :class="step.reached ? 'text-brand-800' : 'text-zinc-500'"
        >
            <span
                v-if="i + 1 < steps.length"
                aria-hidden="true"
                class="absolute top-8 bottom-0 left-4 w-0.5 sm:top-4 sm:left-1/2 sm:h-0.5 sm:w-full"
                :class="steps[i + 1]?.reached ? 'bg-brand-600' : 'bg-zinc-200'"
            />
            <span
                class="relative grid size-8 shrink-0 place-items-center rounded-full ring-4 ring-white"
                :class="step.reached ? 'bg-brand-600 text-white' : 'bg-zinc-100'"
                ><Icon v-if="step.reached" name="check" /><template v-else>{{ i + 1 }}</template></span
            >
            <span
                >{{ text(step.label[0]!, step.label[1]!)
                }}<span v-if="step.reached" class="sr-only"> {{ tr('stage reached') }}</span></span
            >
        </li>
    </ol>
</template>
