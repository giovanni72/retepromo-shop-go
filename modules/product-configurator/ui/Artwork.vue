<script setup lang="ts">
import FormSelect from '@/components/FormSelect.vue';
import Card from '@/components/Card.vue';

defineProps<{
    required: boolean;
    quantityLayout?: string;
    allowGeneral: boolean;
    stale: boolean;
    layoutError?: string;
    artworkError?: string;
}>();
const emit = defineEmits<{
    artworkChange: [value: boolean];
    layoutChange: [value: string];
}>();
</script>
<template>
    <Card title="Personalizzazioni">
        <div v-if="quantityLayout" class="grid gap-3 border-b border-zinc-200 pb-4">
            <FormSelect
                id="quantity-layout"
                label="Inserimento quantità nel configuratore"
                :model-value="quantityLayout"
                @update:model-value="(value) => value && emit('layoutChange', value)"
                :options="[
                    { value: 'swatches', label: 'Quadrati colore' },
                    { value: 'table', label: 'Tabella colori e taglie' },
                ]"
                hint="Su mobile si usano sempre i quadrati colore."
                :error="layoutError"
                :disabled="!allowGeneral || stale"
            />
        </div>
        <FormSelect
            id="artwork-required"
            label="File grafico obbligatorio per ogni posizione che accetta allegati"
            :model-value="String(required)"
            @update:model-value="(value) => emit('artworkChange', value === 'true')"
            :options="[
                { value: 'true', label: 'Sì' },
                { value: 'false', label: 'No' },
            ]"
            :error="artworkError"
            :disabled="!allowGeneral || stale"
        />
    </Card>
</template>
