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
    <Head :title="t('Recupera password', 'Forgot password')" />

    <AdminAuthLayout
        access-target="forgot"
        :csrf-token="csrfToken"
        :title="t('Recupera password', 'Forgot password')"
        :description="
            t(
                'Inserisci l’indirizzo email del tuo account amministratore.',
                'Enter the email address for your administrator account.',
            )
        "
        :return-link="{ label: t('Torna all’accesso', 'Back to sign-in'), href: '/admin/login' }"
    >
        <AuthForm
            action="/admin/forgot-password"
            :csrf-token="csrfToken"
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

            <Button type="submit" icon="envelope" :disabled="processing">
                {{
                    processing
                        ? t('Richiesta in corso…', 'Sending request…')
                        : t('Invia link di recupero', 'Send reset link')
                }}
            </Button>
        </AuthForm>
        <Link href="/admin/reset" class="w-fit text-sm font-medium text-brand-800 hover:underline">
            {{ t('Usa un codice di recupero', 'Use a recovery code') }}
        </Link>
    </AdminAuthLayout>
</template>
