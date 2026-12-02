<script setup lang="ts">
import { Form, Head } from '@inertiajs/vue3';

import Button from '../../components/Button.vue';
import FormInput from '../../components/FormInput.vue';
import AdminAuthLayout from '../../layouts/AdminAuthLayout.vue';

defineProps<{ email?: string; token?: string }>();
</script>

<template>
    <Head title="Reimposta password" />

    <AdminAuthLayout
        v-if="email && token"
        title="Reimposta password"
        description="Scegli una nuova password per il tuo account amministratore."
        :return-link="{ label: 'Torna all’accesso', href: '/admin/login' }"
    >
        <Form
            action="/admin/reset-password"
            method="post"
            :reset-on-error="['password', 'password_confirmation']"
            class="flex flex-col gap-5"
            v-slot="{ errors, processing }"
        >
            <input name="token" type="hidden" :value="token" />
            <FormInput
                id="email"
                label="Email"
                name="email"
                type="email"
                autocomplete="username"
                :value="email"
                readonly
            />
            <p v-if="errors.token || errors.email" role="alert" class="text-sm text-red-700">
                {{ errors.token || errors.email }}
            </p>

            <FormInput
                id="password"
                label="Nuova password"
                name="password"
                type="password"
                autocomplete="new-password"
                hint="Usa almeno 12 caratteri."
                :error="errors.password"
                minlength="12"
                required
            />
            <FormInput
                id="password_confirmation"
                label="Conferma nuova password"
                name="password_confirmation"
                type="password"
                autocomplete="new-password"
                required
            />

            <Button type="submit" :disabled="processing">
                {{ processing ? 'Salvataggio in corso…' : 'Salva nuova password' }}
            </Button>
        </Form>
    </AdminAuthLayout>

    <AdminAuthLayout
        v-else
        title="Link di recupero non valido"
        description="Il link potrebbe essere scaduto o già utilizzato."
        :return-link="{ label: 'Richiedi un nuovo link', href: '/admin/forgot-password' }"
    />
</template>
