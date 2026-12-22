<script setup lang="ts">
import { usePage } from '@inertiajs/vue3';
import { translator } from '@/composables/translator';
import messages from '../../../resources/translations/ui/configurator.json';
import { computed } from 'vue';
import QuantityInput from './QuantityInput.vue';
import ColorSwatch from '@/components/catalog/ColorSwatch.vue';
import { compareValues } from '@/components/catalog/sizes';
import type { OptionValue } from '@/types/catalog';
import type { QuoteAxis, QuoteVariant } from './productQuote';

const props = defineProps<{
    colors: OptionValue[];
    colorAxis: QuoteAxis;
    sizeAxis: QuoteAxis;
    variants: QuoteVariant[];
    stock?: Record<number, number>;
    inCart?: Record<number, number>;
    packs: number;
    firstQuantity: number;
    pieces: number;
    locale: import('@/composables/storeLanguage').StoreLocale;
}>();
const quantities = defineModel<Record<number, number | string>>({ required: true });
const emit = defineEmits<{
    preview: [event: PointerEvent | FocusEvent, id: number];
    hide: [];
    activate: [id: number];
}>();

const page = usePage();
const t = translator(
    () => props.locale,
    messages,
    () => page.props.phrases?.configurator,
    () => page.props.languageFallback,
).text;
const sizes = computed(() => [...(props.sizeAxis.values ?? [])].sort((a, b) => compareValues(a, b, props.locale)));
const rows = computed(() => {
    const byColor = new Map<number, Map<number, QuoteVariant>>();
    for (const variant of props.variants) {
        const color = variant.value_ids[props.colorAxis.position - 1];
        const size = variant.value_ids[props.sizeAxis.position - 1];
        if (!byColor.has(color)) byColor.set(color, new Map());
        byColor.get(color)!.set(size, variant);
    }
    return props.colors.map((color) => ({
        color,
        cells: sizes.value.map((size) => {
            const variant = byColor.get(color.id)?.get(size.id);
            return { size, variant, stock: variant && props.stock?.[variant.id] };
        }),
    }));
});
</script>

<template>
    <div class="quantity-grid min-w-0 overflow-auto rounded-xl border border-[#cbdfee]">
        <table class="w-full border-separate border-spacing-0 text-center text-sm text-[#112e50] tabular-nums">
            <caption class="sr-only">
                {{ t('Quantities by colour and size') }}
            </caption>
            <thead>
                <tr>
                    <th scope="col" class="z-20! px-2">
                        {{ t('Selecting') }}
                        <span class="block">{{ pieces }} {{ pieces === 1 ? t('item') : t('items') }}</span>
                    </th>
                    <th v-for="size in sizes" :key="size.id" scope="col" class="px-2">{{ size.name }}</th>
                </tr>
            </thead>
            <tbody>
                <tr v-for="{ color, cells } in rows" :key="color.id">
                    <th scope="row" class="px-3 text-left">
                        <span
                            class="flex items-center gap-2.5 py-2 wrap-anywhere"
                            :tabindex="colorAxis.colorPhotos?.[color.id] ? 0 : undefined"
                            @pointerenter="emit('preview', $event, color.id)"
                            @pointerleave="emit('hide')"
                            @focus="emit('preview', $event, color.id)"
                            @blur="emit('hide')"
                        >
                            <ColorSwatch v-if="color.swatch" :swatch="color.swatch" class="size-6! rounded-md!" />
                            {{ color.name }}
                        </span>
                    </th>
                    <td
                        v-for="{ size, variant, stock: count } in cells"
                        :key="size.id"
                        :class="
                            !variant?.available
                                ? 'bg-[#f1f4f8]'
                                : Number(quantities[variant.id]) > 0
                                  ? 'bg-emerald-50'
                                  : 'bg-white'
                        "
                    >
                        <QuantityInput
                            v-if="variant"
                            table
                            v-model="quantities[variant.id]"
                            :stock="count"
                            :in-cart="inCart?.[variant.id]"
                            :available="variant.available"
                            :first-quantity="firstQuantity"
                            :packs="packs"
                            :locale="locale"
                            :aria-label="t('Quantity') + ' ' + color.name + ' / ' + size.name"
                            @focus="emit('activate', color.id)"
                        />
                        <span v-else class="text-xl text-slate-400" :aria-label="t('No variant')">–</span>
                    </td>
                </tr>
            </tbody>
        </table>
    </div>
</template>

<style scoped>
.quantity-grid {
    max-height: min(60vh, 36rem);
    scrollbar-color: #166ba3 #edf4fa;
    scrollbar-width: thin;
    scroll-padding: 3.25rem 0 0 10rem;
}
th,
td {
    border-right: 1px solid #d5e5f2;
    border-bottom: 1px solid #d5e5f2;
    min-width: 4.25rem;
}
th {
    position: sticky;
    z-index: 1;
}
th:first-child {
    left: 0;
    width: 10rem;
    min-width: 10rem;
}
thead th {
    top: 0;
    height: 3.25rem;
    background: #eaf3fb;
    z-index: 2;
}
tbody th {
    background: #f3f8fc;
}
td {
    height: 3.5rem;
}
td:focus-within {
    box-shadow: inset 0 0 0 2px #1473ae;
    background: #eff8ff;
}
</style>
