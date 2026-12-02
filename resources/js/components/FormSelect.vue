<script setup lang="ts">
import FormField from './FormField.vue';
import Icon from './Icon.vue';

defineOptions({ inheritAttrs: false });
defineProps<{
    id: string;
    label: string;
    options: { value: string; label: string }[];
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
                class="form-field appearance-none pr-12 enabled:cursor-pointer"
            >
                <option v-for="option in options" :key="option.value" :value="option.value">
                    {{ option.label }}
                </option>
            </select>
            <span
                class="pointer-events-none absolute inset-y-2 right-2 grid w-8 place-items-center rounded-md border border-sabbia-700/30 bg-linear-to-b from-sabbia-200 to-sabbia-300 text-sabbia-900 shadow-[0_2px_0_var(--color-sabbia-700)] transition group-has-focus:border-mare-600/40 group-has-focus:from-cielo-200 group-has-focus:to-cielo-300 group-has-focus:text-cielo-900 group-has-focus:shadow-[0_2px_0_var(--color-cielo-700)] group-has-disabled:opacity-50"
            >
                <Icon name="chevron-down" size="md" />
            </span>
        </div>
    </FormField>
</template>
