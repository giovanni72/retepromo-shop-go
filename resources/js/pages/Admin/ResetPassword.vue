<script setup lang="ts">
import Alert from '../../components/Alert.vue';
import { Head } from '@inertiajs/vue3';

import AuthForm from '../../components/AuthForm.vue';
import Button from '../../components/Button.vue';
import FormInput from '../../components/FormInput.vue';
import { useAdminLanguage } from '../../composables/adminLanguage';
import AdminAuthLayout from '../../layouts/AdminAuthLayout.vue';

defineProps<{ email?: string; token?: string; csrfToken: string }>();

const { t } = useAdminLanguage();
</script>

<template>
    <Head :title="t('Reimposta password', 'Reset password')" />

    <AdminAuthLayout
        v-if="email && token"
        access-target="reset"
        :csrf-token="csrfToken"
        :reset-access="{ email, token }"
        :title="t('Reimposta password', 'Reset password')"
        :description="
            t(
                'Scegli una nuova password per il tuo account amministratore.',
                'Choose a new password for your administrator account.',
            )
        "
        :return-link="{ label: t('Torna all’accesso', 'Back to sign-in'), href: '/admin/login' }"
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
                label="Email"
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
                :label="t('Nuova password', 'New password')"
                name="password"
                type="password"
                autocomplete="new-password"
                :hint="t('Usa almeno 12 caratteri.', 'Use at least 12 characters.')"
                :error="errors.password"
                minlength="12"
                required
            />
            <FormInput
                id="password_confirmation"
                :label="t('Conferma nuova password', 'Confirm new password')"
                name="password_confirmation"
                type="password"
                autocomplete="new-password"
                required
            />

            <Button type="submit" :disabled="processing">
                {{
                    processing ? t('Salvataggio in corso…', 'Saving…') : t('Salva nuova password', 'Save new password')
                }}
            </Button>
        </AuthForm>
    </AdminAuthLayout>

    <AdminAuthLayout
        v-else
        access-target="forgot"
        :csrf-token="csrfToken"
        :title="t('Link di recupero non valido', 'Invalid reset link')"
        :description="
            t('Il link potrebbe essere scaduto o già utilizzato.', 'The link may have expired or already been used.')
        "
        :return-link="{ label: t('Richiedi un nuovo link', 'Request a new link'), href: '/admin/forgot-password' }"
    />
</template>
