<script setup lang="ts">
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import messagesIT from '../../../../translations/ui/shop.json';

import { Head, Link, usePage } from '@inertiajs/vue3';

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
    <Head :title="tr('Account activation')" />
    <AuthCard icon="envelope" :title="tr('Verify your email address')">
        <p role="status" class="text-sm text-zinc-700">
            {{ page.props.status || tr('Enter the email address you used to register to request a new link.') }}
        </p>
        <AuthForm
            :action="path('/register/confirmation')"
            :csrf-token="csrfToken"
            class="grid gap-4"
            v-slot="{ errors, processing }"
        >
            <FormInput
                id="activation-email"
                name="email"
                :value="oldEmail"
                type="email"
                :label="tr('Email', 'Email')"
                autocomplete="email"
                maxlength="254"
                required
                :error="errors.email"
            />
            <Button type="submit" class="min-h-11 w-full" :disabled="processing">{{ tr('Request a new link') }}</Button>
        </AuthForm>
        <template #links>
            <Link :href="path('/login')" class="hover:underline">{{ tr('Back to sign in') }}</Link>
        </template>
    </AuthCard>
</template>
