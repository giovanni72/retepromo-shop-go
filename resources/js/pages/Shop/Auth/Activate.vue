<script setup lang="ts">
import { Head, Link } from '@inertiajs/vue3';

import Alert from '../../../components/Alert.vue';
import AuthCard from '../../../components/AuthCard.vue';
import AuthForm from '../../../components/AuthForm.vue';
import Button from '../../../components/Button.vue';
import { useStoreLanguage } from '../../../composables/storeLanguage';

const { path, text } = useStoreLanguage();

defineProps<{ valid: boolean; token?: string; csrfToken: string }>();
</script>

<template>
    <Head :title="text('Attiva il tuo account', 'Activate your account')" />
    <AuthCard icon="check" :title="text('Attiva il tuo account', 'Activate your account')">
        <template v-if="valid">
            <p class="text-sm text-zinc-600">
                {{
                    text(
                        'Conferma l’attivazione. Potrai quindi accedere con email e password.',
                        'Confirm activation to sign in with your email and password.',
                    )
                }}
            </p>
            <AuthForm
                :action="path('/register/activation')"
                :csrf-token="csrfToken"
                class="grid gap-3"
                v-slot="{ errors, processing }"
            >
                <input type="hidden" name="token" :value="token" />
                <Alert v-if="errors.token" tone="error">{{ errors.token }}</Alert>
                <Button type="submit" class="min-h-11 w-full" :disabled="processing">{{
                    text('Attiva account', 'Activate account')
                }}</Button>
            </AuthForm>
        </template>
        <p v-else class="text-sm text-zinc-600">
            {{ text('Il link è scaduto o non è più valido.', 'The link has expired or is no longer valid.') }}
        </p>
        <template #links>
            <Link :href="path('/register/confirmation')" class="hover:underline">
                {{ text('Richiedi un nuovo link', 'Request a new link') }}
            </Link>
        </template>
    </AuthCard>
</template>
