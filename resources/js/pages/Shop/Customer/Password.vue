<script setup lang="ts">
import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import AccountPage from '../../../components/customer/AccountPage.vue';
import FormInput from '../../../components/FormInput.vue';
import PasswordFields from '../../../components/PasswordFields.vue';
import AuthForm from '../../../components/AuthForm.vue';
import { useStoreLanguage } from '../../../composables/storeLanguage';

const { path, text } = useStoreLanguage();
defineProps<{ csrfToken: string }>();
</script>

<template>
    <AccountPage
        section="password"
        :title="text('Cambia password', 'Change password')"
        :description="
            text(
                'Dopo il cambio dovrai accedere di nuovo su tutti i dispositivi.',
                'After the change, you’ll need to sign in again on all your devices.',
            )
        "
        :csrf-token="csrfToken"
    >
        <Card class="w-full max-w-2xl">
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
    </AccountPage>
</template>
