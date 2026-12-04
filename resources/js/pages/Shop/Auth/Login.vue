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
    <Head :title="text('Accedi', 'Sign in')" />

    <AuthCard :title="text('Accedi al tuo account', 'Sign in to your account')">
        <p v-if="page.props.status" role="status" class="text-sm text-zinc-700">{{ page.props.status }}</p>
        <AuthForm
            :action="path('/login')"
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
                autofocus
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
                    <Link :href="path('/forgot-password')" class="text-sm font-medium text-brand-800 hover:underline">
                        {{ text('Password dimenticata?', 'Forgot your password?') }}
                    </Link>
                </template>
            </FormInput>
            <Button type="submit" icon="login" :disabled="processing" :aria-busy="processing">
                {{ processing ? text('Accesso in corso…', 'Signing in…') : text('Accedi', 'Sign in') }}
            </Button>
        </AuthForm>

        <Link :href="path('/register')" class="w-fit text-sm font-medium text-brand-800 hover:underline">{{
            text('Crea un account', 'Create an account')
        }}</Link>
        <Link :href="path('/register/confirmation')" class="w-fit text-sm font-medium text-brand-800 hover:underline">
            {{ text('Richiedi il link di attivazione', 'Request an activation link') }}
        </Link>
    </AuthCard>
</template>
