<script setup lang="ts">
import { Form, Head, Link } from '@inertiajs/vue3';

import AuthCard from '../../../components/AuthCard.vue';
import Button from '../../../components/Button.vue';
import FormInput from '../../../components/FormInput.vue';
import PasswordFields from '../../../components/PasswordFields.vue';
</script>

<template>
    <Head title="Crea un account" />

    <AuthCard title="Crea un account">
        <Form
            action="/register"
            method="post"
            :reset-on-error="['password', 'password_confirmation']"
            class="flex flex-col gap-5"
            v-slot="{ errors, processing }"
        >
            <div class="grid gap-4 sm:grid-cols-2">
                <FormInput
                    id="first_name"
                    label="Nome"
                    name="first_name"
                    autocomplete="given-name"
                    maxlength="100"
                    :error="errors.first_name"
                    required
                    autofocus
                />
                <FormInput
                    id="last_name"
                    label="Cognome"
                    name="last_name"
                    autocomplete="family-name"
                    maxlength="100"
                    :error="errors.last_name"
                    required
                />
            </div>
            <FormInput
                id="email"
                label="Email"
                name="email"
                type="email"
                autocomplete="username"
                autocapitalize="none"
                maxlength="254"
                :error="errors.email"
                required
            />
            <FormInput
                id="phone"
                label="Telefono (facoltativo)"
                name="phone"
                type="tel"
                autocomplete="tel"
                maxlength="32"
                :error="errors.phone"
            />
            <PasswordFields :error="errors.password" />

            <Button type="submit" :disabled="processing" :aria-busy="processing">
                {{ processing ? 'Creazione in corso…' : 'Crea account' }}
            </Button>
        </Form>

        <Link href="/login" class="w-fit text-sm font-medium text-brand-800 hover:underline"
            >Hai già un account? Accedi</Link
        >
    </AuthCard>
</template>
