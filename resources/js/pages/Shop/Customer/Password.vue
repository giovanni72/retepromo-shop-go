<script setup lang="ts">
import { Head, Link } from '@inertiajs/vue3';

import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import FormInput from '../../../components/FormInput.vue';
import PasswordFields from '../../../components/PasswordFields.vue';
import AuthForm from '../../../components/AuthForm.vue';
import { useStoreLanguage } from '../../../composables/storeLanguage';

const { path, text } = useStoreLanguage();
defineProps<{ csrfToken: string }>();
</script>

<template>
    <Head :title="text('Cambia password', 'Change password')" />
    <div class="flex w-full max-w-2xl flex-col gap-4">
        <Link :href="path('/account')" class="w-fit text-sm font-medium text-brand-800 hover:underline">{{
            text('Torna al mio account', 'Back to my account')
        }}</Link>
        <h1 class="text-3xl font-semibold tracking-tight text-zinc-900">
            {{ text('Cambia password', 'Change password') }}
        </h1>
        <Card>
            <p class="text-sm text-zinc-600">
                {{
                    text(
                        'Dopo il cambio dovrai accedere di nuovo su tutti i dispositivi.',
                        'After the change, you’ll need to sign in again on all your devices.',
                    )
                }}
            </p>
            <AuthForm
                :action="path('/account/password')"
                :csrf-token="csrfToken"
                :reset-on-error="['current_password', 'password', 'password_confirmation']"
                class="grid gap-4"
                v-slot="{ errors, processing }"
            >
                <FormInput
                    id="current_password"
                    name="current_password"
                    :label="text('Password attuale', 'Current password')"
                    type="password"
                    autocomplete="current-password"
                    maxlength="1024"
                    required
                    :error="errors.current_password"
                />
                <PasswordFields :label="text('Nuova password', 'New password')" :error="errors.password" />
                <Button type="submit" class="justify-self-start" :disabled="processing">
                    {{ text('Salva nuova password', 'Save new password') }}
                </Button>
            </AuthForm>
        </Card>
    </div>
</template>
