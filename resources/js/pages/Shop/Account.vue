<script setup lang="ts">
import { Head, Link } from '@inertiajs/vue3';

import Button from '../../components/Button.vue';
import Card from '../../components/Card.vue';
import AuthForm from '../../components/AuthForm.vue';
import type { CustomerType } from '../../types/customer-fields';
import { useStoreLanguage } from '../../composables/storeLanguage';

const { path, text } = useStoreLanguage();

defineProps<{
    profile: { firstName: string; lastName: string; email: string; phone: string | null; type: CustomerType };
    csrfToken: string;
}>();
</script>

<template>
    <Head :title="text('Il mio account', 'My account')" />

    <h1 class="text-3xl font-semibold tracking-tight text-zinc-900">{{ text('Il mio account', 'My account') }}</h1>
    <div class="grid w-full max-w-4xl gap-4 md:grid-cols-2">
        <Card :title="text('I miei dati', 'My details')">
            <template #actions>
                <Link :href="path('/account/profile')" class="text-sm font-medium text-brand-800 hover:underline">{{
                    text('Modifica', 'Edit')
                }}</Link>
            </template>
            <dl class="grid gap-4 sm:grid-cols-2">
                <div v-if="profile.firstName || profile.lastName">
                    <dt class="text-sm text-zinc-600">{{ text('Nome e cognome', 'Full name') }}</dt>
                    <dd>{{ profile.firstName }} {{ profile.lastName }}</dd>
                </div>
                <div class="min-w-0">
                    <dt class="text-sm text-zinc-600">Email</dt>
                    <dd class="break-words">{{ profile.email }}</dd>
                </div>
                <div v-if="profile.phone">
                    <dt class="text-sm text-zinc-600">{{ text('Telefono', 'Phone') }}</dt>
                    <dd>{{ profile.phone }}</dd>
                </div>
                <div>
                    <dt class="text-sm text-zinc-600">{{ text('Tipo di cliente', 'Customer type') }}</dt>
                    <dd>
                        {{ profile.type === 'business' ? text('Azienda', 'Business') : text('Privato', 'Individual') }}
                    </dd>
                </div>
            </dl>
            <div class="flex flex-wrap items-center gap-4">
                <Link :href="path('/account/email')" class="text-sm font-medium text-brand-800 hover:underline">
                    {{ text('Cambia email', 'Change email') }}
                </Link>
                <Link :href="path('/account/password')" class="text-sm font-medium text-brand-800 hover:underline">
                    {{ text('Cambia password', 'Change password') }}
                </Link>
                <AuthForm :action="path('/logout')" :csrf-token="csrfToken" v-slot="{ processing }">
                    <Button type="submit" icon="logout" variant="cielo" :disabled="processing">{{
                        text('Esci', 'Sign out')
                    }}</Button>
                </AuthForm>
            </div>
        </Card>
        <div class="grid gap-4">
            <Card :title="text('Ordini', 'Orders')">
                <Link
                    :href="path('/account/orders')"
                    class="w-fit text-sm font-medium text-brand-800 hover:underline"
                    >{{ text('Vedi i miei ordini', 'View my orders') }}</Link
                >
            </Card>
            <Card :title="text('Indirizzi di spedizione', 'Shipping addresses')">
                <Link
                    :href="path('/account/addresses')"
                    class="w-fit text-sm font-medium text-brand-800 hover:underline"
                    >{{ text('Gestisci indirizzi', 'Manage addresses') }}</Link
                >
            </Card>
            <Card :title="text('Dati di fatturazione', 'Billing details')">
                <Link
                    :href="path('/account/billing')"
                    class="w-fit text-sm font-medium text-brand-800 hover:underline"
                    >{{ text('Gestisci fatturazione', 'Manage billing details') }}</Link
                >
            </Card>
        </div>
    </div>
</template>
