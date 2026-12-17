<script setup lang="ts">
import FormField from './FormField.vue';

defineOptions({ inheritAttrs: false });
defineProps<{
    id: string;
    label: string;
    error?: string;
    hint?: string;
    hideLabel?: boolean;
    suffix?: string;
}>();
</script>

<template>
    <FormField v-bind="{ id, label, error, hint, hideLabel }">
        <template #action><slot name="action" /></template>
        <template #default="{ describedBy }">
            <div v-if="suffix" class="relative">
                <input
                    v-bind="$attrs"
                    :id="id"
                    :aria-invalid="error ? true : undefined"
                    :aria-describedby="describedBy"
                    class="form-field pr-12! read-only:bg-zinc-50"
                />
                <span
                    aria-hidden="true"
                    class="pointer-events-none absolute inset-y-0 right-0 flex items-center pr-3 text-sm text-zinc-500"
                >
                    {{ suffix }}
                </span>
            </div>
            <input
                v-else
                v-bind="$attrs"
                :id="id"
                :aria-invalid="error ? true : undefined"
                :aria-describedby="describedBy"
                class="form-field read-only:bg-zinc-50"
            />
        </template>
    </FormField>
</template>
