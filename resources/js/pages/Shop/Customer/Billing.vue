<script setup lang="ts">
import { Head, Link, useForm, usePage } from '@inertiajs/vue3';
import { computed, onMounted, ref } from 'vue';

import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import CustomerFields from '../../../components/customer/CustomerFields.vue';
import type { CustomerFieldSettings, CustomerType } from '../../../types/customer-fields';
import { useStoreLanguage } from '../../../composables/storeLanguage';

const { path, text } = useStoreLanguage();

const props = defineProps<{
    billing: { revision: number | null; invoiceRequested: boolean };
    values: Record<string, string>;
    customerType: CustomerType;
    fieldSettings: CustomerFieldSettings;
    csrfToken: string;
}>();

const form = useForm({
    revision: props.billing.revision,
    invoice_requested: props.customerType === 'business' || props.billing.invoiceRequested,
    values: { ...props.values },
});
const page = usePage();
const errors = computed(() => ({ ...page.props.errors, ...form.errors }));
const enhanced = ref(false);
onMounted(() => (enhanced.value = true));
</script>

<template>
    <Head :title="text('Dati di fatturazione', 'Billing details')" />
    <div class="flex w-full max-w-2xl flex-col gap-4">
        <Link :href="path('/account')" class="w-fit text-sm font-medium text-brand-800 hover:underline">{{
            text('Torna al mio account', 'Back to my account')
        }}</Link>
        <h1 class="text-3xl font-semibold tracking-tight text-zinc-900">
            {{ text('Dati di fatturazione', 'Billing details') }}
        </h1>
        <Card>
            <form
                class="flex flex-col gap-4"
                method="post"
                :action="path('/account/billing')"
                :novalidate="!enhanced"
                @submit.prevent="form.put(path('/account/billing'))"
            >
                <input type="hidden" name="_method" value="PUT" />
                <input type="hidden" name="_token" :value="csrfToken" />
                <input type="hidden" name="revision" :value="form.revision ?? ''" />
                <p v-if="errors.revision" role="alert" class="text-sm text-red-700">{{ errors.revision }}</p>
                <CustomerFields v-model="form.values" v-bind="fieldSettings" name-scope="values" :errors="errors" />
                <label v-if="customerType === 'private'" class="flex w-fit items-center gap-2 text-sm text-zinc-900">
                    <input
                        v-model="form.invoice_requested"
                        type="checkbox"
                        name="invoice_requested"
                        value="true"
                        class="size-4 accent-brand-800"
                    />
                    {{ text('Richiedi la fattura per impostazione predefinita', 'Request an invoice by default') }}
                </label>
                <Button type="submit" class="self-start" :disabled="form.processing">{{
                    text('Salva dati di fatturazione', 'Save billing details')
                }}</Button>
            </form>
        </Card>
    </div>
</template>
