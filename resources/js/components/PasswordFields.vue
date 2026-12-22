<script setup lang="ts">
import { useInterfaceLanguage } from '../composables/interfaceLanguage';
import messagesIT from '../../translations/ui/shop.json';

import FormInput from './FormInput.vue';

const tr = useInterfaceLanguage(messagesIT);
withDefaults(defineProps<{ label?: string; error?: string }>(), { label: 'Password' });
</script>

<template>
    <FormInput
        id="password"
        :label="label"
        name="password"
        type="password"
        autocomplete="new-password"
        :hint="tr('Use at least 12 characters.')"
        :error="error"
        minlength="12"
        required
    />
    <FormInput
        id="password_confirmation"
        :label="tr('Confirm password')"
        name="password_confirmation"
        type="password"
        autocomplete="new-password"
        required
    />
</template>
