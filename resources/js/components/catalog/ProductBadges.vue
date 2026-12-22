<script setup lang="ts">
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/shop.json';

const tr = useInterfaceLanguage(messagesIT);

defineProps<{ saleBp?: number; range?: boolean; bestSeller: boolean; promo: boolean; detail?: boolean }>();
const star = 'm12 1 3.4 7 7.6 1.1-5.5 5.4 1.3 7.5-6.8-3.6L5.2 22l1.3-7.5L1 9.1 8.6 8z';
</script>

<template>
    <div
        v-if="bestSeller || promo || saleBp"
        class="pointer-events-none absolute flex flex-wrap items-start gap-1 font-bold text-white"
        :class="detail ? 'inset-x-4 top-4' : 'inset-x-[10px] top-[10px]'"
    >
        <span
            v-if="bestSeller"
            class="inline-flex items-center gap-1 rounded-full bg-[#1d2e4e] tracking-[0.02em]"
            :class="detail ? 'px-3 py-[5px] text-xs' : 'px-[9px] py-[3px] text-[10.5px]'"
        >
            <svg aria-hidden="true" viewBox="0 0 24 24" class="size-[1em] fill-[#ffd45c]">
                <path :d="star" />
            </svg>
            Best seller
        </span>
        <span
            v-if="promo || saleBp"
            class="ml-auto inline-flex items-center gap-1 rounded-full bg-[#cc5053]"
            :class="detail ? 'px-3 py-[6px] text-sm' : 'px-[9px] py-1 text-[11.5px]'"
        >
            <svg aria-hidden="true" viewBox="0 0 24 24" class="size-[1em] fill-[#ffd45c]">
                <path :d="star" />
            </svg>
            <template v-if="saleBp"
                >{{ range ? tr('Up to ') : '' }}−{{ (saleBp / 100).toLocaleString(tr('en-US')) }}%</template
            ><template v-else>Promo</template>
        </span>
    </div>
</template>
