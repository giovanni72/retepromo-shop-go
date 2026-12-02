<script setup lang="ts">
import { Form, Head, Link } from '@inertiajs/vue3';

import Button from '../../components/Button.vue';
import FormInput from '../../components/FormInput.vue';
import AdminAuthLayout from '../../layouts/AdminAuthLayout.vue';
</script>

<template>
    <Head title="Accesso amministrazione" />

    <AdminAuthLayout
        title="Accedi al pannello"
        description="Usa il tuo account amministratore."
        :return-link="{ label: 'Torna al sito', href: '/', icon: 'home' }"
    >
        <Form
            action="/admin/login"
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
                    <Link href="/admin/forgot-password" class="text-sm font-medium text-brand-800 hover:underline">
                        Password dimenticata?
                    </Link>
                </template>
            </FormInput>

            <Button type="submit" icon="login" :disabled="processing" :aria-busy="processing">
                {{ processing ? 'Accesso in corso…' : 'Accedi' }}
            </Button>
        </Form>
    </AdminAuthLayout>
</template>
