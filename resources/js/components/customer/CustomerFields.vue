<script setup lang="ts">
import { computed } from 'vue';

import FormField from '../FormField.vue';
import FormInput from '../FormInput.vue';
import FormSelect from '../FormSelect.vue';
import type { CustomerFieldModes, CustomerField } from '../../types/customer-fields';

const props = defineProps<{
    fields: CustomerField[];
    modes: CustomerFieldModes;
    errors: Record<string, string | undefined>;
    countries?: string[];
    requiredCountries?: Record<string, string[]>;
}>();
const values = defineModel<Record<string, string>>({ required: true });

const visibleFields = computed(() => props.fields.filter((field) => props.modes[field.name] !== 'hidden'));
const countryOptions = computed(() => {
    const names = new Intl.DisplayNames(['it'], { type: 'region' });
    const options = (props.countries ?? [])
        .map((code) => ({ value: code, label: names.of(code) ?? code }))
        .sort((a, b) => a.label.localeCompare(b.label, 'it'));
    return [{ value: '', label: 'Seleziona un paese' }, ...options];
});

function required(name: string) {
    const country = values.value.billing_country ?? values.value.shipping_country ?? '';
    return props.modes[name] === 'required' && (props.requiredCountries?.[name]?.includes(country) ?? true);
}

function label(field: CustomerField) {
    return required(field.name) ? field.label : `${field.label} (facoltativo)`;
}

function setValue(name: string, value: string) {
    values.value = { ...values.value, [name]: value };
}
</script>

<template>
    <div v-if="visibleFields.length" class="grid gap-4 sm:grid-cols-2">
        <div
            v-for="field in visibleFields"
            :key="field.name"
            :class="field.name === 'email' || field.name === 'delivery_notes' ? 'sm:col-span-2' : undefined"
        >
            <FormSelect
                v-if="field.name.endsWith('_country')"
                :id="field.name"
                :name="field.name"
                :label="label(field)"
                :options="countryOptions"
                :model-value="values[field.name]"
                :autocomplete="field.autocomplete"
                :required="required(field.name)"
                :error="errors[field.name]"
                @update:model-value="setValue(field.name, $event ?? '')"
            />
            <FormField
                v-else-if="field.name === 'delivery_notes'"
                :id="field.name"
                :label="label(field)"
                :error="errors[field.name]"
                v-slot="{ describedBy }"
            >
                <textarea
                    :id="field.name"
                    :name="field.name"
                    :value="values[field.name]"
                    :maxlength="field.maxLength"
                    :required="required(field.name)"
                    :aria-invalid="errors[field.name] ? true : undefined"
                    :aria-describedby="describedBy"
                    rows="3"
                    class="form-field"
                    @input="setValue(field.name, ($event.target as HTMLTextAreaElement).value)"
                />
            </FormField>
            <FormInput
                v-else
                :id="field.name"
                :name="field.name"
                :label="label(field)"
                :type="
                    field.name === 'email' || field.name === 'pec'
                        ? 'email'
                        : field.name.endsWith('phone')
                          ? 'tel'
                          : 'text'
                "
                :value="values[field.name]"
                :autocomplete="field.autocomplete"
                :maxlength="field.maxLength"
                :required="required(field.name)"
                :error="errors[field.name]"
                @input="setValue(field.name, ($event.target as HTMLInputElement).value)"
            />
        </div>
    </div>
</template>
