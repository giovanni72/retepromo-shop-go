<script setup lang="ts">
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';

import { useShopInvitation } from '../../composables/shopInvitation';
import { Head } from '@inertiajs/vue3';

import AuthForm from '../../components/AuthForm.vue';
import Button from '../../components/Button.vue';
import FormInput from '../../components/FormInput.vue';
import AdminAuthLayout from '../../layouts/AdminAuthLayout.vue';

const tr = useInterfaceLanguage(messagesIT);
defineProps<{ csrfToken: string; codeLength: number }>();
const invitation = useShopInvitation(/^[a-f0-9]{64}$/);
</script>

<template>
    <Head :title="invitation ? tr('Set your password') : tr('Recovery with a code')" />
    <AdminAuthLayout
        access-target="assisted"
        :csrf-token="csrfToken"
        :title="invitation ? tr('Set your password') : tr('Recovery with a code')"
        :description="
            invitation
                ? tr('Choose a password to access your store.')
                : tr('Use the one-time code provided by the server operator. It is valid for 30 minutes.')
        "
        :return-link="{
            label: tr('Back to email recovery'),
            href: '/admin/forgot-password',
        }"
    >
        <AuthForm
            action="/admin/reset"
            :csrf-token="csrfToken"
            :reset-on-error="
                invitation ? ['password', 'password_confirmation'] : ['token', 'password', 'password_confirmation']
            "
            class="flex flex-col gap-5"
            v-slot="{ errors, processing }"
        >
            <template v-if="invitation">
                <input type="hidden" name="token" :value="invitation" />
                <p v-if="errors.token" role="alert" class="text-red-700">{{ errors.token }}</p>
            </template>
            <FormInput
                v-else
                id="recovery-code"
                name="token"
                :label="tr('Recovery code')"
                type="password"
                autocomplete="off"
                :spellcheck="false"
                :minlength="codeLength"
                :maxlength="codeLength"
                :error="errors.token"
                required
            />
            <FormInput
                id="password"
                name="password"
                :label="tr('New password')"
                type="password"
                autocomplete="new-password"
                :hint="tr('Use at least 12 characters.')"
                :error="errors.password"
                minlength="12"
                required
            />
            <FormInput
                id="password_confirmation"
                name="password_confirmation"
                :label="tr('Confirm new password')"
                type="password"
                autocomplete="new-password"
                minlength="12"
                required
            />
            <Button type="submit" :disabled="processing" :aria-busy="processing">
                {{ processing ? tr('Saving…') : tr('Save new password') }}
            </Button>
        </AuthForm>
    </AdminAuthLayout>
</template>
