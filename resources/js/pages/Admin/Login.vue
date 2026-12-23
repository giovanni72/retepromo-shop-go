<script setup lang="ts">
import { Head, Link } from '@inertiajs/vue3';

import AuthForm from '../../components/AuthForm.vue';
import Button from '../../components/Button.vue';
import FormInput from '../../components/FormInput.vue';
import loginMessages from '../../../translations/login.json';
import { useAdminLanguage } from '../../composables/adminLanguage';
import AdminAuthLayout from '../../layouts/AdminAuthLayout.vue';
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
const tr = useInterfaceLanguage({});

defineProps<{ csrfToken: string; oldEmail: string }>();
const { t } = useAdminLanguage(loginMessages);
</script>

<template>
    <Head :title="t('Admin sign-in')" />

    <AdminAuthLayout
        access-target="login"
        :csrf-token="csrfToken"
        :title="t('Sign in to the admin panel')"
        :description="t('Use your administrator account.')"
        :return-link="{ label: t('Back to the store'), href: '/', icon: 'home' }"
    >
        <AuthForm
            action="/admin/login"
            :csrf-token="csrfToken"
            :reset-on-error="['password']"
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

            <FormInput
                id="password"
                :label="tr('Password', 'Password')"
                name="password"
                type="password"
                autocomplete="current-password"
                :error="errors.password"
                required
            >
                <template #action>
                    <Link href="/admin/forgot-password" class="text-sm font-medium text-mare-800 hover:underline">
                        {{ t('Forgot your password?') }}
                    </Link>
                </template>
            </FormInput>

            <Button type="submit" icon="login" :disabled="processing" :aria-busy="processing">
                {{ processing ? t('Signing in…') : t('Sign in') }}
            </Button>
        </AuthForm>
    </AdminAuthLayout>
</template>
