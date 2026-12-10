<script setup lang="ts">
import { computed } from 'vue';
import FormField from './FormField.vue';

defineOptions({ inheritAttrs: false });
const props = defineProps<{
    id: string;
    label: string;
    error?: string;
    hint?: string;
    value?: string | null;
    modelValue?: string | null;
}>();
const emit = defineEmits<{ 'update:modelValue': [value: string] }>();
const text = computed({
    get: () => props.modelValue ?? props.value ?? '',
    set: (value: string) => emit('update:modelValue', value),
});
</script>
<template>
    <FormField v-bind="{ id, label, error, hint }" v-slot="{ describedBy }">
        <textarea
            v-bind="$attrs"
            :id="id"
            v-model="text"
            :aria-describedby="describedBy"
            :aria-invalid="error ? true : undefined"
            class="form-field"
        />
    </FormField>
</template>
