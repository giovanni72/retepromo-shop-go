<script setup lang="ts">
import { Form, Head } from '@inertiajs/vue3';

import Button from '../../components/Button.vue';
import FormInput from '../../components/FormInput.vue';
import AdminAuthLayout from '../../layouts/AdminAuthLayout.vue';
</script>

<template>
    <Head title="Recupera password" />

    <AdminAuthLayout
        title="Recupera password"
        description="Inserisci l’indirizzo email del tuo account amministratore."
        :return-link="{ label: 'Torna all’accesso', href: '/admin/login' }"
    >
        <Form action="/admin/forgot-password" method="post" class="flex flex-col gap-5" v-slot="{ errors, processing }">
            <FormInput
                id="email"
                label="Email"
                name="email"
                type="email"
                autocomplete="username"
                autocapitalize="none"
                :error="errors.email"
                required
            />

            <Button type="submit" icon="envelope" :disabled="processing">
                {{ processing ? 'Richiesta in corso…' : 'Invia link di recupero' }}
            </Button>
        </Form>
    </AdminAuthLayout>
</template>
