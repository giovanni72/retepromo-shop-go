<script setup lang="ts">
import { Head, Link, usePage } from '@inertiajs/vue3';
import { computed } from 'vue';

import Alert from '../../../components/Alert.vue';
import AuthCard from '../../../components/AuthCard.vue';
import AuthForm from '../../../components/AuthForm.vue';
import Button from '../../../components/Button.vue';
import ButtonLink from '../../../components/ButtonLink.vue';
import Icon from '../../../components/Icon.vue';
import type { IconName } from '../../../components/icons';
import FormInput from '../../../components/FormInput.vue';
import { useStoreLanguage } from '../../../composables/storeLanguage';

const { path, text } = useStoreLanguage();

const page = usePage();
defineProps<{ csrfToken: string; oldEmail: string }>();
const benefits = computed<{ icon: IconName; label: string }[]>(() => [
    { icon: 'box', label: text('Segui lo stato dei tuoi ordini', 'Track your orders') },
    { icon: 'home', label: text('Salva gli indirizzi di consegna', 'Save your shipping addresses') },
    { icon: 'document', label: text('Ritrova i dati di fatturazione già pronti', 'Keep your billing details ready') },
]);
</script>

<template>
    <Head :title="text('Accedi', 'Sign in')" />

    <AuthCard
        icon="login"
        :title="text('Accedi al tuo account', 'Sign in to your account')"
        :description="text('Entra con la tua email e password.', 'Use your email and password.')"
    >
        <Alert v-if="page.props.status" role="status">{{ page.props.status }}</Alert>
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
            <Button type="submit" icon="login" class="min-h-11 w-full" :disabled="processing" :aria-busy="processing">
                {{ processing ? text('Accesso in corso…', 'Signing in…') : text('Accedi', 'Sign in') }}
            </Button>
        </AuthForm>

        <template #links>
            <Link :href="path('/register/confirmation')" class="hover:underline">
                {{ text('Non hai ricevuto l’email di attivazione?', 'Didn’t get the activation email?') }}
            </Link>
        </template>
        <template #aside>
            <section class="grid gap-5 rounded-xl border border-brand-600/15 bg-brand-50/60 p-5 sm:p-7">
                <div class="grid gap-1">
                    <h2 class="text-xl font-semibold tracking-tight text-zinc-900">
                        {{ text('Sei un nuovo cliente?', 'New customer?') }}
                    </h2>
                    <p class="text-sm text-zinc-600">
                        {{
                            text(
                                'Crea un account e trovi tutto in un posto.',
                                'Create an account to keep it all in one place.',
                            )
                        }}
                    </p>
                </div>
                <ul class="grid gap-3 text-sm">
                    <li v-for="benefit in benefits" :key="benefit.icon" class="flex items-center gap-3 text-zinc-800">
                        <span
                            class="grid size-8 shrink-0 place-items-center rounded-lg bg-white text-brand-800 ring-1 ring-brand-600/15"
                        >
                            <Icon :name="benefit.icon" size="md" />
                        </span>
                        {{ benefit.label }}
                    </li>
                </ul>
                <ButtonLink :href="path('/register')" variant="secondary" class="min-h-11 w-full">{{
                    text('Crea un account', 'Create an account')
                }}</ButtonLink>
            </section>
        </template>
    </AuthCard>
</template>
