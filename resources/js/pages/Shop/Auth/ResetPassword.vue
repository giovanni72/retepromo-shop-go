<script setup lang="ts">
import { Head, Link } from '@inertiajs/vue3';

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

    <AuthCard v-if="email && token" :title="text('Reimposta password', 'Reset password')">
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
            <p v-if="errors.token" role="alert" class="text-sm text-red-700">{{ errors.token }}</p>
            <PasswordFields :label="text('Nuova password', 'New password')" :error="errors.password" />
            <Button type="submit" :disabled="processing">
                {{
                    processing
                        ? text('Salvataggio in corso…', 'Saving…')
                        : text('Salva nuova password', 'Save new password')
                }}
            </Button>
        </AuthForm>
    </AuthCard>

    <AuthCard
        v-else
        :title="text('Link di recupero non valido', 'Invalid password reset link')"
        :description="
            text(
                'Il link potrebbe essere scaduto o già utilizzato.',
                'This link may have expired or already been used.',
            )
        "
    >
        <Link :href="path('/forgot-password')" class="w-fit text-sm font-medium text-brand-800 hover:underline">
            {{ text('Richiedi un nuovo link', 'Request a new link') }}
        </Link>
    </AuthCard>
</template>
