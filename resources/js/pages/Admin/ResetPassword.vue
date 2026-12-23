<script setup lang="ts">
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';

import Alert from '../../components/Alert.vue';
import { Head } from '@inertiajs/vue3';

import AuthForm from '../../components/AuthForm.vue';
import Button from '../../components/Button.vue';
import FormInput from '../../components/FormInput.vue';
import AdminAuthLayout from '../../layouts/AdminAuthLayout.vue';

const tr = useInterfaceLanguage(messagesIT);
defineProps<{ email?: string; token?: string; csrfToken: string }>();
</script>

<template>
    <Head :title="tr('Reset password')" />

    <AdminAuthLayout
        v-if="email && token"
        access-target="reset"
        :csrf-token="csrfToken"
        :reset-access="{ email, token }"
        :title="tr('Reset password')"
        :description="tr('Choose a new password for your administrator account.')"
        :return-link="{ label: tr('Back to sign-in'), href: '/admin/login' }"
    >
        <AuthForm
            action="/admin/reset-password"
            :csrf-token="csrfToken"
            :reset-on-error="['password', 'password_confirmation']"
            class="flex flex-col gap-5"
            v-slot="{ errors, processing }"
        >
            <input name="token" type="hidden" :value="token" />
            <FormInput
                id="email"
                :label="tr('Email', 'Email')"
                name="email"
                type="email"
                autocomplete="username"
                :value="email"
                readonly
            />
            <Alert v-if="errors.token || errors.email" tone="error">
                {{ errors.token || errors.email }}
            </Alert>

            <FormInput
                id="password"
                :label="tr('New password')"
                name="password"
                type="password"
                autocomplete="new-password"
                :hint="tr('Use at least 12 characters.')"
                :error="errors.password"
                minlength="12"
                required
            />
            <FormInput
                id="password_confirmation"
                :label="tr('Confirm new password')"
                name="password_confirmation"
                type="password"
                autocomplete="new-password"
                required
            />

            <Button type="submit" :disabled="processing">
                {{ processing ? tr('Saving…') : tr('Save new password') }}
            </Button>
        </AuthForm>
    </AdminAuthLayout>

    <AdminAuthLayout
        v-else
        access-target="forgot"
        :csrf-token="csrfToken"
        :title="tr('Invalid reset link')"
        :description="tr('The link may have expired or already been used.')"
        :return-link="{ label: tr('Request a new link'), href: '/admin/forgot-password' }"
    />
</template>
