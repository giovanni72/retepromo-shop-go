<script setup lang="ts">
import FormInput from './FormInput.vue';
import { useStoreLanguage } from '../composables/storeLanguage';

withDefaults(defineProps<{ label?: string; error?: string }>(), { label: 'Password' });
const { text } = useStoreLanguage();
</script>

<template>
    <FormInput
        id="password"
        :label="label"
        name="password"
        type="password"
        autocomplete="new-password"
        :hint="text('Usa almeno 12 caratteri.', 'Use at least 12 characters.')"
        :error="error"
        minlength="12"
        required
    />
    <FormInput
        id="password_confirmation"
        :label="text('Conferma password', 'Confirm password')"
        name="password_confirmation"
        type="password"
        autocomplete="new-password"
        required
    />
</template>
