<script setup lang="ts">
import { Head } from '@inertiajs/vue3';

import AuthForm from '../../components/AuthForm.vue';
import Button from '../../components/Button.vue';
import FormInput from '../../components/FormInput.vue';
import { useAdminLanguage } from '../../composables/adminLanguage';
import AdminAuthLayout from '../../layouts/AdminAuthLayout.vue';

defineProps<{ csrfToken: string; codeLength: number }>();
const { t } = useAdminLanguage();
</script>

<template>
    <Head :title="t('Recupero con codice', 'Recovery with a code')" />
    <AdminAuthLayout
        access-target="assisted"
        :csrf-token="csrfToken"
        :title="t('Recupero con codice', 'Recovery with a code')"
        :description="
            t(
                'Usa il codice monouso fornito dal gestore del server. È valido per 30 minuti.',
                'Use the one-time code provided by the server operator. It is valid for 30 minutes.',
            )
        "
        :return-link="{
            label: t('Torna al recupero via email', 'Back to email recovery'),
            href: '/admin/forgot-password',
        }"
    >
        <AuthForm
            action="/admin/reset"
            :csrf-token="csrfToken"
            :reset-on-error="['token', 'password', 'password_confirmation']"
            class="flex flex-col gap-5"
            v-slot="{ errors, processing }"
        >
            <FormInput
                id="recovery-code"
                name="token"
                :label="t('Codice di recupero', 'Recovery code')"
                type="password"
                autocomplete="off"
                :spellcheck="false"
                :minlength="codeLength"
                :maxlength="codeLength"
                :error="errors.token"
                required
            />
            <FormInput
                id="password"
                name="password"
                :label="t('Nuova password', 'New password')"
                type="password"
                autocomplete="new-password"
                :hint="t('Usa almeno 12 caratteri.', 'Use at least 12 characters.')"
                :error="errors.password"
                minlength="12"
                required
            />
            <FormInput
                id="password_confirmation"
                name="password_confirmation"
                :label="t('Conferma nuova password', 'Confirm new password')"
                type="password"
                autocomplete="new-password"
                minlength="12"
                required
            />
            <Button type="submit" :disabled="processing" :aria-busy="processing">
                {{
                    processing ? t('Salvataggio in corso…', 'Saving…') : t('Salva nuova password', 'Save new password')
                }}
            </Button>
        </AuthForm>
    </AdminAuthLayout>
</template>
