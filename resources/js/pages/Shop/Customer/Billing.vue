<script setup lang="ts">
import { Head, Link, useForm } from '@inertiajs/vue3';

import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import CustomerFields from '../../../components/customer/CustomerFields.vue';
import type { CustomerFieldSettings, CustomerType } from '../../../types/customer-fields';

const props = defineProps<{
    billing: { revision: number | null; invoiceRequested: boolean };
    values: Record<string, string>;
    customerType: CustomerType;
    fieldSettings: CustomerFieldSettings;
}>();

const form = useForm({
    revision: props.billing.revision,
    invoice_requested: props.customerType === 'business' || props.billing.invoiceRequested,
    values: { ...props.values },
});
</script>

<template>
    <Head title="Dati di fatturazione" />
    <div class="flex w-full max-w-2xl flex-col gap-4">
        <Link href="/account" class="w-fit text-sm font-medium text-brand-800 hover:underline"
            >Torna al mio account</Link
        >
        <h1 class="text-3xl font-semibold tracking-tight text-zinc-900">Dati di fatturazione</h1>
        <Card>
            <form class="flex flex-col gap-4" @submit.prevent="form.put('/account/billing')">
                <p v-if="form.errors.revision" role="alert" class="text-sm text-red-700">{{ form.errors.revision }}</p>
                <CustomerFields v-model="form.values" v-bind="fieldSettings" :errors="form.errors" />
                <label v-if="customerType === 'private'" class="flex w-fit items-center gap-2 text-sm text-zinc-900">
                    <input v-model="form.invoice_requested" type="checkbox" class="size-4 accent-brand-800" />
                    Richiedi la fattura per impostazione predefinita
                </label>
                <Button type="submit" class="self-start" :disabled="form.processing">Salva dati di fatturazione</Button>
            </form>
        </Card>
    </div>
</template>
