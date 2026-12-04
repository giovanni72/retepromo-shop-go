<script setup lang="ts">
import { Head, Link } from '@inertiajs/vue3';

import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import FormInput from '../../../components/FormInput.vue';
import AuthForm from '../../../components/AuthForm.vue';
import { useStoreLanguage } from '../../../composables/storeLanguage';

const { path, text } = useStoreLanguage();
defineProps<{ csrfToken: string; email: string; oldEmail: string; revision: number }>();
</script>

<template>
    <Head :title="text('Cambia indirizzo email', 'Change email address')" />
    <div class="flex w-full max-w-2xl flex-col gap-4">
        <Link :href="path('/account')" class="w-fit text-sm font-medium text-brand-800 hover:underline">{{
            text('Torna al mio account', 'Back to my account')
        }}</Link>
        <h1 class="text-3xl font-semibold tracking-tight text-zinc-900">
            {{ text('Cambia indirizzo email', 'Change email address') }}
        </h1>
        <Card>
            <p class="text-sm text-zinc-700">
                {{ text('Indirizzo attuale', 'Current email address') }}
                <strong class="block break-words">{{ email }}</strong>
            </p>
            <p class="text-sm text-zinc-600">
                {{
                    text(
                        'Dopo il cambio dovrai accedere con il nuovo indirizzo e confermarlo.',
                        'After the change, sign in with the new address and verify it.',
                    )
                }}
            </p>
            <AuthForm
                :action="path('/account/email')"
                :csrf-token="csrfToken"
                :reset-on-error="['current_password']"
                class="grid gap-4"
                v-slot="{ errors, processing }"
            >
                <input type="hidden" name="revision" :value="revision" />
                <p v-if="errors.revision" role="alert" class="text-sm text-red-700">{{ errors.revision }}</p>
                <FormInput
                    id="email"
                    name="email"
                    :label="text('Nuovo indirizzo email', 'New email address')"
                    type="email"
                    autocomplete="email"
                    autocapitalize="none"
                    maxlength="254"
                    :value="oldEmail"
                    :error="errors.email"
                    required
                />
                <FormInput
                    id="current_password"
                    name="current_password"
                    :label="text('Password attuale', 'Current password')"
                    type="password"
                    autocomplete="current-password"
                    maxlength="1024"
                    :error="errors.current_password"
                    required
                />
                <Button type="submit" class="justify-self-start" :disabled="processing">
                    {{ text('Salva nuovo indirizzo', 'Save new email address') }}
                </Button>
            </AuthForm>
        </Card>
    </div>
</template>
