<script setup lang="ts">
import { Form, Head, Link } from '@inertiajs/vue3';

import AuthCard from '../../../components/AuthCard.vue';
import Button from '../../../components/Button.vue';
import FormInput from '../../../components/FormInput.vue';
import PasswordFields from '../../../components/PasswordFields.vue';

defineProps<{ email?: string; token?: string }>();
</script>

<template>
    <Head title="Reimposta password" />

    <AuthCard v-if="email && token" title="Reimposta password">
        <Form
            action="/reset-password"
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
                :error="errors.email"
                readonly
            />
            <p v-if="errors.token" role="alert" class="text-sm text-red-700">{{ errors.token }}</p>
            <PasswordFields label="Nuova password" :error="errors.password" />
            <Button type="submit" :disabled="processing">
                {{ processing ? 'Salvataggio in corso…' : 'Salva nuova password' }}
            </Button>
        </Form>
    </AuthCard>

    <AuthCard
        v-else
        title="Link di recupero non valido"
        description="Il link potrebbe essere scaduto o già utilizzato."
    >
        <Link href="/forgot-password" class="w-fit text-sm font-medium text-brand-800 hover:underline">
            Richiedi un nuovo link
        </Link>
    </AuthCard>
</template>
