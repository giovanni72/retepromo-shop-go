<script setup lang="ts" generic="T extends string | number">
import FormField from './FormField.vue';

defineOptions({ inheritAttrs: false });
defineProps<{
    id: string;
    label: string;
    options: { value: T; label: string; disabled?: boolean }[];
    hint?: string;
    error?: string;
}>();
const model = defineModel<T[]>({ required: true });
</script>

<template>
    <FormField v-bind="{ id, label, error, hint }" v-slot="{ describedBy }">
        <select
            v-bind="$attrs"
            :id="id"
            v-model="model"
            multiple
            class="form-field h-auto min-h-28 py-2"
            :aria-invalid="error ? true : undefined"
            :aria-describedby="describedBy"
        >
            <option
                v-for="item in options"
                :key="item.value"
                :value="item.value"
                :disabled="item.disabled"
                :selected="model.includes(item.value)"
            >
                {{ item.label }}
            </option>
        </select>
    </FormField>
</template>
