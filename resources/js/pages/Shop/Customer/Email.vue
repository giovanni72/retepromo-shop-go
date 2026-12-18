<script setup lang="ts">
import Alert from '../../../components/Alert.vue';
import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import AccountPage from '../../../components/customer/AccountPage.vue';
import FormInput from '../../../components/FormInput.vue';
import AuthForm from '../../../components/AuthForm.vue';
import { useStoreLanguage } from '../../../composables/storeLanguage';

const { path, text } = useStoreLanguage();
defineProps<{ csrfToken: string; email: string; oldEmail: string; revision: number }>();
</script>

<template>
    <AccountPage
        section="email"
        :title="text('Cambia indirizzo email', 'Change email address')"
        :description="
            text(
                'Dopo il cambio dovrai accedere con il nuovo indirizzo e confermarlo.',
                'After the change, sign in with the new address and verify it.',
            )
        "
        :csrf-token="csrfToken"
    >
        <Card class="w-full max-w-2xl">
            <p class="text-sm text-zinc-700">
                {{ text('Indirizzo attuale', 'Current email address') }}
                <strong class="block break-words">{{ email }}</strong>
            </p>
            <AuthForm
                :action="path('/account/email')"
                :csrf-token="csrfToken"
                :reset-on-error="['current_password']"
                class="grid gap-4"
                v-slot="{ errors, processing }"
            >
                <input type="hidden" name="revision" :value="revision" />
                <Alert v-if="errors.revision" tone="error">{{ errors.revision }}</Alert>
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
    </AccountPage>
</template>
