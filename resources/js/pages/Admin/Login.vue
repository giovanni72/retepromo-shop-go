<script setup lang="ts">
import { Head, Link } from '@inertiajs/vue3';

import AuthForm from '../../components/AuthForm.vue';
import Button from '../../components/Button.vue';
import FormInput from '../../components/FormInput.vue';
import { useAdminLanguage } from '../../composables/adminLanguage';
import AdminAuthLayout from '../../layouts/AdminAuthLayout.vue';

defineProps<{ csrfToken: string; oldEmail: string }>();
const { t } = useAdminLanguage();
</script>

<template>
    <Head :title="t('Accesso amministrazione', 'Admin sign-in')" />

    <AdminAuthLayout
        access-target="login"
        :csrf-token="csrfToken"
        :title="t('Accedi al pannello', 'Sign in to the admin panel')"
        :description="t('Usa il tuo account amministratore.', 'Use your administrator account.')"
        :return-link="{ label: t('Torna al sito', 'Back to the store'), href: '/', icon: 'home' }"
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
                label="Email"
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
                label="Password"
                name="password"
                type="password"
                autocomplete="current-password"
                :error="errors.password"
                required
            >
                <template #action>
                    <Link href="/admin/forgot-password" class="text-sm font-medium text-brand-800 hover:underline">
                        {{ t('Password dimenticata?', 'Forgot your password?') }}
                    </Link>
                </template>
            </FormInput>

            <Button type="submit" icon="login" :disabled="processing" :aria-busy="processing">
                {{ processing ? t('Accesso in corso…', 'Signing in…') : t('Accedi', 'Sign in') }}
            </Button>
        </AuthForm>
    </AdminAuthLayout>
</template>
