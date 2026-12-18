<script setup lang="ts">
import { Head, Link } from '@inertiajs/vue3';

import Alert from '../../../components/Alert.vue';
import AuthCard from '../../../components/AuthCard.vue';
import AuthForm from '../../../components/AuthForm.vue';
import Button from '../../../components/Button.vue';
import FormInput from '../../../components/FormInput.vue';
import PasswordFields from '../../../components/PasswordFields.vue';
import { useStoreLanguage } from '../../../composables/storeLanguage';

const { path, text } = useStoreLanguage();

defineProps<{ email?: string; token?: string; csrfToken: string }>();
</script>

<template>
    <Head :title="text('Reimposta password', 'Reset password')" />

    <AuthCard v-if="email && token" icon="settings" :title="text('Reimposta password', 'Reset password')">
        <AuthForm
            :action="path('/reset-password')"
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
                :error="errors.email"
                readonly
            />
            <Alert v-if="errors.token" tone="error">{{ errors.token }}</Alert>
            <PasswordFields :label="text('Nuova password', 'New password')" :error="errors.password" />
            <Button type="submit" class="min-h-11 w-full" :disabled="processing">
                {{
                    processing
                        ? text('Salvataggio in corso…', 'Saving…')
                        : text('Salva nuova password', 'Save new password')
                }}
            </Button>
        </AuthForm>
    </AuthCard>

    <AuthCard
        icon="settings"
        v-else
        :title="text('Link di recupero non valido', 'Invalid password reset link')"
        :description="
            text(
                'Il link potrebbe essere scaduto o già utilizzato.',
                'This link may have expired or already been used.',
            )
        "
    >
        <template #links>
            <Link :href="path('/forgot-password')" class="hover:underline">
                {{ text('Richiedi un nuovo link', 'Request a new link') }}
            </Link>
        </template>
    </AuthCard>
</template>
