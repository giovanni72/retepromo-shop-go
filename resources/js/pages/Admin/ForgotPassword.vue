<script setup lang="ts">
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';

import { Head, Link } from '@inertiajs/vue3';

import AuthForm from '../../components/AuthForm.vue';
import Button from '../../components/Button.vue';
import FormInput from '../../components/FormInput.vue';
import AdminAuthLayout from '../../layouts/AdminAuthLayout.vue';

const tr = useInterfaceLanguage(messagesIT);
defineProps<{ csrfToken: string; oldEmail: string }>();
</script>

<template>
    <Head :title="tr('Forgot password')" />

    <AdminAuthLayout
        access-target="forgot"
        :csrf-token="csrfToken"
        :title="tr('Forgot password')"
        :description="tr('Enter the email address for your administrator account.')"
        :return-link="{ label: tr('Back to sign-in'), href: '/admin/login' }"
    >
        <AuthForm
            action="/admin/forgot-password"
            :csrf-token="csrfToken"
            class="flex flex-col gap-5"
            v-slot="{ errors, processing }"
        >
            <FormInput
                id="email"
                :label="tr('Email', 'Email')"
                name="email"
                :value="oldEmail"
                type="email"
                autocomplete="username"
                autocapitalize="none"
                :error="errors.email"
                required
            />

            <Button type="submit" icon="envelope" :disabled="processing">
                {{ processing ? tr('Sending request…') : tr('Send reset link') }}
            </Button>
        </AuthForm>
        <Link href="/admin/reset" class="w-fit text-sm font-medium text-mare-800 hover:underline">
            {{ tr('Use a recovery code') }}
        </Link>
    </AdminAuthLayout>
</template>
