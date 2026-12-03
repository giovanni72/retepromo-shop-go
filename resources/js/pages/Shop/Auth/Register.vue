<script setup lang="ts">
import { Form, Head, Link } from '@inertiajs/vue3';
import { ref } from 'vue';

import AuthCard from '../../../components/AuthCard.vue';
import Button from '../../../components/Button.vue';
import FormSelect from '../../../components/FormSelect.vue';
import PasswordFields from '../../../components/PasswordFields.vue';
import CustomerFields from '../../../components/customer/CustomerFields.vue';
import {
    customerTypes,
    type CustomerField,
    type CustomerFieldChoices,
    type CustomerType,
} from '../../../types/customer-fields';

defineProps<{ fields: CustomerField[]; choices: CustomerFieldChoices }>();

const customerType = ref<CustomerType>('private');
const values = ref<Record<string, string>>({});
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
            <FormSelect
                id="customer_type"
                name="customer_type"
                label="Tipo di cliente"
                :model-value="customerType"
                :options="customerTypes"
                :error="errors.customer_type"
                required
                @update:model-value="customerType = $event === 'business' ? 'business' : 'private'"
            />
            <CustomerFields v-model="values" :fields="fields" :modes="choices[customerType]" :errors="errors" />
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
