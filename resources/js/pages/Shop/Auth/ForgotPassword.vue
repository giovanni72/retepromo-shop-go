<script setup lang="ts">
import { Head, Link, usePage } from '@inertiajs/vue3';

import Alert from '../../../components/Alert.vue';
import AuthCard from '../../../components/AuthCard.vue';
import AuthForm from '../../../components/AuthForm.vue';
import Button from '../../../components/Button.vue';
import FormInput from '../../../components/FormInput.vue';
import { useStoreLanguage } from '../../../composables/storeLanguage';

const { path, text } = useStoreLanguage();
const page = usePage();
defineProps<{ csrfToken: string; oldEmail: string }>();
</script>

<template>
    <Head :title="text('Recupera password', 'Forgot password')" />

    <AuthCard
        icon="envelope"
        :title="text('Recupera password', 'Forgot password')"
        :description="text('Inserisci l’indirizzo email del tuo account.', 'Enter the email address for your account.')"
    >
        <Alert v-if="page.props.status" role="status">{{ page.props.status }}</Alert>
        <AuthForm
            :action="path('/forgot-password')"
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
                autofocus
            />
            <Button type="submit" icon="envelope" class="min-h-11 w-full" :disabled="processing">
                {{
                    processing
                        ? text('Richiesta in corso…', 'Sending…')
                        : text('Invia link di recupero', 'Send password reset link')
                }}
            </Button>
        </AuthForm>

        <template #links>
            <Link :href="path('/account/reset')" class="hover:underline">
                {{ text('Usa un codice di recupero', 'Use a recovery code') }}
            </Link>
            <Link :href="path('/login')" class="hover:underline">
                {{ text('Torna all’accesso', 'Back to sign in') }}
            </Link>
        </template>
    </AuthCard>
</template>
