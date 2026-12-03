<script setup lang="ts">
import { Form, Head, Link } from '@inertiajs/vue3';

import AuthCard from '../../../components/AuthCard.vue';
import Button from '../../../components/Button.vue';
import FormInput from '../../../components/FormInput.vue';
</script>

<template>
    <Head title="Recupera password" />

    <AuthCard title="Recupera password" description="Inserisci l’indirizzo email del tuo account.">
        <Form action="/forgot-password" method="post" class="flex flex-col gap-5" v-slot="{ errors, processing }">
            <FormInput
                id="email"
                label="Email"
                name="email"
                type="email"
                autocomplete="username"
                autocapitalize="none"
                :error="errors.email"
                required
                autofocus
            />
            <Button type="submit" icon="envelope" :disabled="processing">
                {{ processing ? 'Richiesta in corso…' : 'Invia link di recupero' }}
            </Button>
        </Form>

        <Link href="/login" class="w-fit text-sm font-medium text-brand-800 hover:underline">Torna all’accesso</Link>
    </AuthCard>
</template>
