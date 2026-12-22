<script setup lang="ts">
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import messagesIT from '../../../../translations/ui/shop.json';

import { Head, Link } from '@inertiajs/vue3';

import Alert from '../../../components/Alert.vue';
import AuthCard from '../../../components/AuthCard.vue';
import AuthForm from '../../../components/AuthForm.vue';
import Button from '../../../components/Button.vue';
import { useStoreLanguage } from '../../../composables/storeLanguage';

const tr = useInterfaceLanguage(messagesIT);
const { path } = useStoreLanguage();

defineProps<{ valid: boolean; token?: string; csrfToken: string }>();
</script>

<template>
    <Head :title="tr('Activate your account')" />
    <AuthCard icon="check" :title="tr('Activate your account')">
        <template v-if="valid">
            <p class="text-sm text-zinc-600">
                {{ tr('Confirm activation to sign in with your email and password.') }}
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
                    tr('Activate account')
                }}</Button>
            </AuthForm>
        </template>
        <p v-else class="text-sm text-zinc-600">
            {{ tr('The link has expired or is no longer valid.') }}
        </p>
        <template #links>
            <Link :href="path('/register/confirmation')" class="hover:underline">
                {{ tr('Request a new link') }}
            </Link>
        </template>
    </AuthCard>
</template>
