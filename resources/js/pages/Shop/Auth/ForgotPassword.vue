<script setup lang="ts">
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import messagesIT from '../../../../translations/ui/shop.json';

import { Head, Link, usePage } from '@inertiajs/vue3';

import Alert from '../../../components/Alert.vue';
import AuthCard from '../../../components/AuthCard.vue';
import AuthForm from '../../../components/AuthForm.vue';
import Button from '../../../components/Button.vue';
import FormInput from '../../../components/FormInput.vue';
import { useStoreLanguage } from '../../../composables/storeLanguage';

const tr = useInterfaceLanguage(messagesIT);
const { path } = useStoreLanguage();
const page = usePage();
defineProps<{ csrfToken: string; oldEmail: string }>();
</script>

<template>
    <Head :title="tr('Forgot password')" />

    <AuthCard
        icon="envelope"
        :title="tr('Forgot password')"
        :description="tr('Enter the email address for your account.')"
    >
        <Alert v-if="page.props.status" role="status">{{ page.props.status }}</Alert>
        <AuthForm
            :action="path('/forgot-password')"
            :csrf-token="csrfToken"
            class="flex flex-col gap-5"
            v-slot="{ errors, processing }"
        >
            <FormInput
                id="email"
                :label="tr('Email', 'Email')"
                name="email"
                :value="oldEmail"
                type="email"
                autocomplete="username"
                autocapitalize="none"
                :error="errors.email"
                required
                autofocus
            />
            <Button type="submit" icon="envelope" class="min-h-11 w-full" :disabled="processing">
                {{ processing ? tr('Sending…') : tr('Send password reset link') }}
            </Button>
        </AuthForm>

        <template #links>
            <Link :href="path('/account/reset')" class="hover:underline">
                {{ tr('Use a recovery code') }}
            </Link>
            <Link :href="path('/login')" class="hover:underline">
                {{ tr('Back to sign in') }}
            </Link>
        </template>
    </AuthCard>
</template>
