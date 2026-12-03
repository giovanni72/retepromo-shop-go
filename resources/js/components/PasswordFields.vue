<script setup lang="ts">
import FormInput from './FormInput.vue';

withDefaults(defineProps<{ label?: string; error?: string }>(), { label: 'Password' });
</script>

<template>
    <FormInput
        id="password"
        :label="label"
        name="password"
        type="password"
        autocomplete="new-password"
        hint="Usa almeno 12 caratteri."
        :error="error"
        minlength="12"
        required
    />
    <FormInput
        id="password_confirmation"
        label="Conferma password"
        name="password_confirmation"
        type="password"
        autocomplete="new-password"
        required
    />
</template>
