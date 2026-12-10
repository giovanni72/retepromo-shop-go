<script setup lang="ts">
import FormField from './FormField.vue';
import Icon from './Icon.vue';

defineOptions({ inheritAttrs: false });
defineProps<{
    id: string;
    label: string;
    options: { value: string; label: string; disabled?: boolean }[];
    error?: string;
    hint?: string;
}>();
const value = defineModel<string>();
</script>

<template>
    <FormField v-bind="{ id, label, error, hint }" v-slot="{ describedBy }">
        <div class="group relative">
            <select
                v-bind="$attrs"
                :id="id"
                v-model="value"
                :aria-invalid="error ? true : undefined"
                :aria-describedby="describedBy"
                class="form-field appearance-none pr-10 enabled:cursor-pointer"
            >
                <option v-for="option in options" :key="option.value" :value="option.value" :disabled="option.disabled">
                    {{ option.label }}
                </option>
            </select>
            <span
                class="pointer-events-none absolute inset-y-0 right-3 grid place-items-center text-zinc-400 transition-colors group-has-focus:text-mare-600 group-has-disabled:opacity-50"
            >
                <Icon name="chevron-down" size="md" />
            </span>
        </div>
    </FormField>
</template>
