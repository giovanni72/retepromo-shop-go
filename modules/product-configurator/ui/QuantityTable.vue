<script setup lang="ts">
import { computed, useId } from 'vue';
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
    packs: number;
    firstQuantity: number;
    pieces: number;
    locale: 'it' | 'en';
}>();
const quantities = defineModel<Record<number, number | string>>({ required: true });
const emit = defineEmits<{
    preview: [event: PointerEvent | FocusEvent, id: number];
    hide: [];
    activate: [id: number];
}>();
const uid = useId();
const t = (it: string, en: string) => (props.locale === 'en' ? en : it);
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
                {{ t('Quantità per colore e taglia', 'Quantities by colour and size') }}
            </caption>
            <thead>
                <tr>
                    <th scope="col" class="z-20! px-2">
                        {{ t('Stai selezionando', 'Selecting') }}
                        <span class="block"
                            >{{ pieces }} {{ pieces === 1 ? t('articolo', 'item') : t('articoli', 'items') }}</span
                        >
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
                        <template v-if="variant">
                            <input
                                v-model.number="quantities[variant.id]"
                                type="number"
                                inputmode="numeric"
                                min="0"
                                max="999999"
                                :step="packs"
                                :disabled="!variant.available"
                                :aria-label="t('Quantità', 'Quantity') + ' ' + color.name + ' / ' + size.name"
                                :aria-describedby="count != null ? uid + '-stock-' + variant.id : undefined"
                                :placeholder="count == null ? '0' : String(count)"
                                @focus="emit('activate', color.id)"
                            />
                            <span
                                v-if="count != null"
                                :id="uid + '-stock-' + variant.id"
                                :class="{ 'sr-only': !variant.available && count === 0 }"
                                class="stock text-[0.6875rem] leading-tight font-medium text-slate-600"
                            >
                                <span v-if="!variant.available && count > 0">
                                    <span class="sr-only">{{ count }} {{ t('in magazzino', 'in stock') }}</span>
                                    Min. {{ firstQuantity }}
                                </span>
                                <span v-else>{{ t('Mag.', 'Stock') }} {{ count }}</span>
                            </span>
                        </template>
                        <span v-else class="text-xl text-slate-400" :aria-label="t('Variante assente', 'No variant')"
                            >–</span
                        >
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
input {
    width: 4rem;
    min-width: 0;
    appearance: textfield;
    outline: none;
    text-align: center;
    font-size: 1.125rem;
    font-weight: 600;
    height: 2rem;
    color: #0a557d;
}
input::-webkit-inner-spin-button,
input::-webkit-outer-spin-button {
    appearance: none;
}
input::placeholder {
    color: #a4afbd;
}
.stock {
    display: block;
    overflow-wrap: anywhere;
}
input:enabled:placeholder-shown:not(:focus) + .stock {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip-path: inset(50%);
}
input:focus::placeholder {
    color: transparent;
}
</style>
