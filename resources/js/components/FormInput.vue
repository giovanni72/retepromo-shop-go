<script setup lang="ts">
import FormField from './FormField.vue';

defineOptions({ inheritAttrs: false });
defineProps<{ id: string; label: string; error?: string; hint?: string }>();
</script>

<template>
    <FormField v-bind="{ id, label, error, hint }">
        <template #action><slot name="action" /></template>
        <template #default="{ describedBy }">
            <input
                v-bind="$attrs"
                :id="id"
                :aria-invalid="error ? true : undefined"
                :aria-describedby="describedBy"
                class="form-field read-only:bg-zinc-50"
            />
        </template>
    </FormField>
</template>
