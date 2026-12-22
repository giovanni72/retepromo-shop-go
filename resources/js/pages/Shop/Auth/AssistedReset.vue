<script setup lang="ts">
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import messagesIT from '../../../../translations/ui/shop.json';

import { Head, Link } from '@inertiajs/vue3';

import AuthCard from '../../../components/AuthCard.vue';
import AuthForm from '../../../components/AuthForm.vue';
import Button from '../../../components/Button.vue';
import FormInput from '../../../components/FormInput.vue';
import { useStoreLanguage } from '../../../composables/storeLanguage';

const tr = useInterfaceLanguage(messagesIT);
defineProps<{ csrfToken: string; codeLength: number }>();
const { path } = useStoreLanguage();
</script>

<template>
    <Head :title="tr('Recovery with a code')" />
    <AuthCard
        icon="settings"
        :title="tr('Recovery with a code')"
        :description="tr('Use the one-time code provided by the store. It is valid for 30 minutes.')"
    >
        <AuthForm
            :action="path('/account/reset')"
            :csrf-token="csrfToken"
            :reset-on-error="['token', 'password', 'password_confirmation']"
            class="flex flex-col gap-5"
            v-slot="{ errors, processing }"
        >
            <FormInput
                id="customer-reset-code"
                name="token"
                :label="tr('Recovery code')"
                type="password"
                autocomplete="off"
                autocapitalize="none"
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
            <Button type="submit" class="min-h-11 w-full" :disabled="processing" :aria-busy="processing">
                {{ tr('Save new password') }}
            </Button>
        </AuthForm>
        <template #links>
            <Link :href="path('/forgot-password')" class="hover:underline">
                {{ tr('Back to email recovery') }}
            </Link>
        </template>
    </AuthCard>
</template>
