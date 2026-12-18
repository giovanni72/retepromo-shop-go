<script setup lang="ts">
import { Head, Link } from '@inertiajs/vue3';

import AuthCard from '../../../components/AuthCard.vue';
import AuthForm from '../../../components/AuthForm.vue';
import Button from '../../../components/Button.vue';
import FormInput from '../../../components/FormInput.vue';
import { useStoreLanguage } from '../../../composables/storeLanguage';

defineProps<{ csrfToken: string; codeLength: number }>();
const { path, text } = useStoreLanguage();
</script>

<template>
    <Head :title="text('Recupero con codice', 'Recovery with a code')" />
    <AuthCard
        icon="settings"
        :title="text('Recupero con codice', 'Recovery with a code')"
        :description="
            text(
                'Usa il codice monouso che ti ha fornito il negozio. È valido per 30 minuti.',
                'Use the one-time code provided by the store. It is valid for 30 minutes.',
            )
        "
    >
        <AuthForm
            :action="path('/account/reset')"
            :csrf-token="csrfToken"
            :reset-on-error="['token', 'password', 'password_confirmation']"
            class="flex flex-col gap-5"
            v-slot="{ errors, processing }"
        >
            <FormInput
                id="customer-reset-code"
                name="token"
                :label="text('Codice di recupero', 'Recovery code')"
                type="password"
                autocomplete="off"
                autocapitalize="none"
                :spellcheck="false"
                :minlength="codeLength"
                :maxlength="codeLength"
                :error="errors.token"
                required
            />
            <FormInput
                id="password"
                name="password"
                :label="text('Nuova password', 'New password')"
                type="password"
                autocomplete="new-password"
                :hint="text('Usa almeno 12 caratteri.', 'Use at least 12 characters.')"
                :error="errors.password"
                minlength="12"
                required
            />
            <FormInput
                id="password_confirmation"
                name="password_confirmation"
                :label="text('Conferma nuova password', 'Confirm new password')"
                type="password"
                autocomplete="new-password"
                minlength="12"
                required
            />
            <Button type="submit" class="min-h-11 w-full" :disabled="processing" :aria-busy="processing">
                {{ text('Salva nuova password', 'Save new password') }}
            </Button>
        </AuthForm>
        <template #links>
            <Link :href="path('/forgot-password')" class="hover:underline">
                {{ text('Torna al recupero via email', 'Back to email recovery') }}
            </Link>
        </template>
    </AuthCard>
</template>
