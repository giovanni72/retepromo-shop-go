<script setup lang="ts">
import FormSelect from '@/components/FormSelect.vue';
import FormSwitch from '@/components/FormSwitch.vue';
import Card from '@/components/Card.vue';

defineProps<{
    required: boolean;
    mockupEnabled?: boolean;
    quantityLayout?: string;
    allowGeneral: boolean;
    stale: boolean;
    layoutError?: string;
    artworkError?: string;
}>();
const emit = defineEmits<{
    mockupChange: [value: boolean];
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
        <div v-if="mockupEnabled !== undefined" class="border-t border-zinc-200 pt-3">
            <FormSwitch
                id="mockup-enabled"
                label="Gestione mockup degli ordini"
                :model-value="mockupEnabled"
                :disabled="!allowGeneral || stale"
                aria-describedby="mockup-help"
                @update:model-value="emit('mockupChange', $event)"
            />
            <p id="mockup-help" class="text-sm text-zinc-600">
                Abilita le proposte grafiche, l’invio al cliente e le richieste di revisione. Se disattivi la gestione,
                i link vengono sospesi e lo storico resta disponibile alla riattivazione.
            </p>
        </div>
    </Card>
</template>
