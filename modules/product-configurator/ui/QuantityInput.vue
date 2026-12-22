<script setup lang="ts">
import { usePage } from '@inertiajs/vue3';
import { translator } from '@/composables/translator';
import messages from '../../../resources/translations/ui/configurator.json';
import { computed, ref, useId } from 'vue';

defineOptions({ inheritAttrs: false });
const props = defineProps<{
    stock?: number;
    inCart?: number;
    available: boolean;
    firstQuantity: number;
    packs: number;
    locale: import('@/composables/storeLanguage').StoreLocale;
    table?: boolean;
}>();
const quantity = defineModel<number | string>();
const uid = useId();
const page = usePage();
const t = translator(
    () => props.locale,
    messages,
    () => page.props.phrases?.configurator,
    () => page.props.languageFallback,
).text;
const maximum = computed(() => {
    if (props.stock == null) return 999999;
    const remaining = Math.min(999999, props.stock) - (props.inCart ?? 0);
    return remaining < props.firstQuantity ? 0 : remaining - (remaining % props.packs);
});
const disabled = computed(() => !props.available || maximum.value === 0);
const limitedAt = ref<number>();
const limited = computed(() => limitedAt.value === maximum.value && quantity.value === maximum.value);

function update(event: Event) {
    const input = event.target as HTMLInputElement;
    const exceeded = props.stock != null && input.valueAsNumber > maximum.value;
    limitedAt.value = exceeded ? maximum.value : undefined;
    if (exceeded) input.value = String(maximum.value);
    quantity.value = input.value === '' ? '' : input.valueAsNumber;
}
</script>

<template>
    <input
        v-bind="$attrs"
        type="number"
        inputmode="numeric"
        min="0"
        :max="maximum"
        :step="packs"
        :disabled="disabled"
        :value="quantity"
        :aria-describedby="stock != null ? uid : undefined"
        :placeholder="table ? String(stock ?? 0) : available || stock ? t('Quantity') : t('Sold out')"
        :class="table ? 'cell' : 'form-field text-center tabular-nums'"
        @input="update"
    />
    <span
        v-if="stock != null"
        :id="uid"
        :class="[
            table ? 'stock text-[0.6875rem] leading-tight font-medium' : 'font-medium tabular-nums',
            limited ? 'text-amber-800' : table || disabled ? 'text-zinc-600' : 'text-emerald-700',
            { 'sr-only': table && !available && stock === 0, remaining: !!inCart },
        ]"
    >
        <span v-if="limited" role="status">{{ t('Limit reached') }} · {{ maximum }}</span>
        <span v-else-if="inCart">{{ t('Can add') }} {{ maximum }}</span>
        <template v-else>
            <span :class="{ 'sr-only': table && !available }"
                >{{ table ? t('Stock') : t('In stock') }} {{ stock }}</span
            >
            <span v-if="!available && stock > 0" class="block"
                >{{ table ? 'Min.' : t('Minimum') }} {{ firstQuantity }}</span
            >
        </template>
    </span>
</template>

<style scoped>
.cell {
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
.cell::-webkit-inner-spin-button,
.cell::-webkit-outer-spin-button {
    appearance: none;
}
.cell::placeholder {
    color: #a4afbd;
}
.stock {
    display: block;
    overflow-wrap: anywhere;
}
.cell:enabled:placeholder-shown:not(:focus) + .stock:not(.remaining) {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip-path: inset(50%);
}
.cell:focus::placeholder {
    color: transparent;
}
</style>
