<script setup lang="ts">
import { computed, onMounted, shallowRef, watch } from 'vue';
import { useStoreLanguage } from '../../composables/storeLanguage';
import FormInput from '../FormInput.vue';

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
const { text } = useStoreLanguage();
const limited = shallowRef(false);
const quantityError = shallowRef('');
const quantityRules = computed(() => {
    const rules = [];
    if (props.cart && props.maximum != null)
        rules.push(text(`Disponibili ${props.maximum}`, `Available ${props.maximum}`));
    if (props.minimumQuantity > 1)
        rules.push(text(`Minimo ${props.minimumQuantity} pezzi`, `Minimum ${props.minimumQuantity} pieces`));
    if (props.packs > 1) rules.push(text(`Confezioni da ${props.packs} pezzi`, `Packs of ${props.packs}`));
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
        quantityError.value = text(`Inserisci al massimo ${field.max} pezzi.`, `Enter at most ${field.max} pieces.`);
    } else if (props.packs > 1) {
        quantityError.value = text(
            `Inserisci almeno ${props.firstQuantity} pezzi, in multipli di ${props.packs}.`,
            `Enter at least ${props.firstQuantity} pieces in multiples of ${props.packs}.`,
        );
    } else {
        quantityError.value = text(
            `Inserisci un numero intero di almeno ${props.firstQuantity}.`,
            `Enter a whole number of at least ${props.firstQuantity}.`,
        );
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
        :label="text('Quantità', 'Quantity')"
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
        {{ text('Limite raggiunto', 'Limit reached') }} · {{ maximum }}
    </p>
</template>
