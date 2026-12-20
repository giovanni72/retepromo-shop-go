<script setup lang="ts">
import { Head, Link, usePage } from '@inertiajs/vue3';

import Alert from '../../../components/Alert.vue';
import AuthCard from '../../../components/AuthCard.vue';
import AuthForm from '../../../components/AuthForm.vue';
import Button from '../../../components/Button.vue';
import { useStoreLanguage } from '../../../composables/storeLanguage';

const { path, text } = useStoreLanguage();

const page = usePage();
defineProps<{ email: string; csrfToken: string }>();
</script>

<template>
    <Head :title="text('Conferma email', 'Verify email')" />

    <AuthCard icon="envelope" :title="text('Conferma il tuo indirizzo email', 'Verify your email address')">
        <p class="text-sm text-zinc-600">
            {{
                text(
                    'Per accedere al tuo account, apri il link inviato a',
                    'To access your account, open the link sent to',
                )
            }}
            <strong>{{ email }}</strong>.
        </p>
        <Alert v-if="page.props.status" role="status">{{ page.props.status }}</Alert>
        <AuthForm :action="path('/verify-email')" :csrf-token="csrfToken" v-slot="{ processing }">
            <Button type="submit" icon="envelope" class="min-h-11 w-full" :disabled="processing">
                {{ processing ? text('Invio in corso…', 'Sending…') : text('Invia un nuovo link', 'Send a new link') }}
            </Button>
        </AuthForm>
        <template #links>
            <Link v-if="!$page.props.assistance" :href="path('/account/email')" class="hover:underline">
                {{ text('Cambia email', 'Change email') }}
            </Link>
            <AuthForm :action="path('/logout')" :csrf-token="csrfToken" v-slot="{ processing }">
                <button type="submit" class="cursor-pointer hover:underline" :disabled="processing">
                    {{ text('Esci', 'Sign out') }}
                </button>
            </AuthForm>
        </template>
    </AuthCard>
</template>
