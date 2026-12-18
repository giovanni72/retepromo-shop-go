<script setup lang="ts">
import { Head, Link, usePage } from '@inertiajs/vue3';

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
    <Head :title="text('Attivazione account', 'Account activation')" />
    <AuthCard icon="envelope" :title="text('Conferma il tuo indirizzo email', 'Verify your email address')">
        <p role="status" class="text-sm text-zinc-700">
            {{
                page.props.status ||
                text(
                    'Inserisci l’indirizzo usato per registrarti e richiedi un nuovo link.',
                    'Enter the email address you used to register to request a new link.',
                )
            }}
        </p>
        <AuthForm
            :action="path('/register/confirmation')"
            :csrf-token="csrfToken"
            class="grid gap-4"
            v-slot="{ errors, processing }"
        >
            <FormInput
                id="activation-email"
                name="email"
                :value="oldEmail"
                type="email"
                label="Email"
                autocomplete="email"
                maxlength="254"
                required
                :error="errors.email"
            />
            <Button type="submit" class="min-h-11 w-full" :disabled="processing">{{
                text('Richiedi un nuovo link', 'Request a new link')
            }}</Button>
        </AuthForm>
        <template #links>
            <Link :href="path('/login')" class="hover:underline">{{
                text('Torna all’accesso', 'Back to sign in')
            }}</Link>
        </template>
    </AuthCard>
</template>
