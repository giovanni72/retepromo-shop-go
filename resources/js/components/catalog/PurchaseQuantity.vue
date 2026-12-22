<script setup lang="ts">
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/shop.json';

import { computed, onMounted, shallowRef, watch } from 'vue';
import FormInput from '../FormInput.vue';

const tr = useInterfaceLanguage(messagesIT);
const props = defineProps<{
    id: string;
    minimumQuantity: number;
    firstQuantity: number;
    packs: number;
    maximum?: number;
    cart?: boolean;
    error?: string;
}>();
const quantity = defineModel<number | null>({ required: true });
const emit = defineEmits<{ change: [] }>();

const limited = shallowRef(false);
const quantityError = shallowRef('');
const quantityRules = computed(() => {
    const rules = [];
    if (props.cart && props.maximum != null) rules.push(tr('Available :value0', { value0: props.maximum }));
    if (props.minimumQuantity > 1) rules.push(tr('Minimum :value0 pieces', { value0: props.minimumQuantity }));
    if (props.packs > 1) rules.push(tr('Packs of :value0', { value0: props.packs }));
    return rules.join(' · ');
});

function updateQuantity(event: Event) {
    const field = event.target as HTMLInputElement;
    quantityError.value = '';
    const limit = props.maximum;
    limited.value = limit != null && field.valueAsNumber > limit;
    if (limited.value) field.value = String(limit);
    quantity.value = Number.isFinite(field.valueAsNumber) ? field.valueAsNumber : null;
}

function showQuantityError(event: Event) {
    const field = event.target as HTMLInputElement;
    if (field.validity.rangeOverflow) {
        quantityError.value = tr('Enter at most :value0 pieces.', { value0: field.max });
    } else if (props.packs > 1) {
        quantityError.value = tr('Enter at least :value0 pieces in multiples of :value1.', {
            value0: props.firstQuantity,
            value1: props.packs,
        });
    } else {
        quantityError.value = tr('Enter a whole number of at least :value0.', { value0: props.firstQuantity });
    }
    field.focus();
}

function refreshLimit() {
    limited.value = false;
    quantityError.value = '';
    if (!props.cart && props.maximum && quantity.value != null && quantity.value > props.maximum) {
        quantity.value = props.maximum;
        limited.value = true;
    }
}
onMounted(refreshLimit);
watch(() => props.maximum, refreshLimit);
</script>
<template>
    <FormInput
        :id="id"
        name="quantity"
        :value="quantity ?? ''"
        @input="updateQuantity"
        :label="tr('Quantity')"
        type="number"
        :min="firstQuantity"
        :step="packs"
        :max="maximum ?? 999999"
        :disabled="maximum === 0"
        class="w-28"
        :error="quantityError || error"
        @invalid.prevent="showQuantityError"
        @change="emit('change')"
        required
    />
    <slot />
    <p v-if="quantityRules" class="basis-full text-sm text-zinc-600">{{ quantityRules }}</p>
    <p v-if="limited && quantity === maximum" role="status" class="basis-full text-sm font-medium text-amber-800">
        {{ tr('Limit reached') }} · {{ maximum }}
    </p>
</template>
