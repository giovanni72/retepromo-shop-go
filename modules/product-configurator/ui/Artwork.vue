<script setup lang="ts">
import { useInterfaceLanguage } from '../../../resources/js/composables/interfaceLanguage';
import messagesIT from '../../../resources/translations/ui/configurator.json';

import FormSelect from '@/components/FormSelect.vue';
import FormSwitch from '@/components/FormSwitch.vue';
import Card from '@/components/Card.vue';

const tr = useInterfaceLanguage(messagesIT, 'configurator');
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
    <Card :title="tr('Customizations')">
        <div v-if="quantityLayout" class="grid gap-3 border-b border-zinc-200 pb-4">
            <FormSelect
                id="quantity-layout"
                :label="tr('Inserting quantity into the configurator')"
                :model-value="quantityLayout"
                @update:model-value="(value) => value && emit('layoutChange', value)"
                :options="[
                    { value: 'swatches', label: 'Quadrati colore' },
                    { value: 'table', label: 'Tabella colori e taglie' },
                ]"
                :hint="tr('The square color is always used on furniture.')"
                :error="layoutError"
                :disabled="!allowGeneral || stale"
            />
        </div>
        <FormSelect
            id="artwork-required"
            :label="tr('Required graphic file for each location that accepts attachments')"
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
                :label="tr('Order mockup management')"
                :model-value="mockupEnabled"
                :disabled="!allowGeneral || stale"
                aria-describedby="mockup-help"
                @update:model-value="emit('mockupChange', $event)"
            />
            <p id="mockup-help" class="text-sm text-zinc-600">
                {{
                    tr(
                        'Enable graphic proposals, send to the customer and requests for revision. If you disable the management, the links are suspended and the history remains available to reactivate.',
                    )
                }}
            </p>
        </div>
    </Card>
</template>
