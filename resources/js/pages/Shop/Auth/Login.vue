<script setup lang="ts">
import { Form, Head, Link } from '@inertiajs/vue3';

import AuthCard from '../../../components/AuthCard.vue';
import Button from '../../../components/Button.vue';
import FormInput from '../../../components/FormInput.vue';
</script>

<template>
    <Head title="Accedi" />

    <AuthCard title="Accedi al tuo account">
        <Form
            action="/login"
            method="post"
            :reset-on-error="['password']"
            class="flex flex-col gap-5"
            v-slot="{ errors, processing }"
        >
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
            <FormInput
                id="password"
                label="Password"
                name="password"
                type="password"
                autocomplete="current-password"
                :error="errors.password"
                required
            >
                <template #action>
                    <Link href="/forgot-password" class="text-sm font-medium text-brand-800 hover:underline">
                        Password dimenticata?
                    </Link>
                </template>
            </FormInput>
            <Button type="submit" icon="login" :disabled="processing" :aria-busy="processing">
                {{ processing ? 'Accesso in corso…' : 'Accedi' }}
            </Button>
        </Form>

        <Link href="/register" class="w-fit text-sm font-medium text-brand-800 hover:underline">Crea un account</Link>
    </AuthCard>
</template>
