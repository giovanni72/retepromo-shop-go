<script setup lang="ts">
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import messagesIT from '../../../../translations/ui/shop.json';

import { useForm, usePage } from '@inertiajs/vue3';
import { computed, onMounted, ref } from 'vue';

import Alert from '../../../components/Alert.vue';
import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import AccountPage from '../../../components/customer/AccountPage.vue';
import FormCheckbox from '../../../components/FormCheckbox.vue';
import CustomerFields from '../../../components/customer/CustomerFields.vue';
import type { CustomerFieldSettings, CustomerType } from '../../../types/customer-fields';
import { useStoreLanguage } from '../../../composables/storeLanguage';

const tr = useInterfaceLanguage(messagesIT);
const { path } = useStoreLanguage();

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
    <AccountPage
        section="billing"
        :title="tr('Billing details')"
        :description="tr('We’ll fill them in for you at checkout.')"
        :csrf-token="csrfToken"
    >
        <Card class="w-full max-w-2xl">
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
                <Alert v-if="errors.revision" tone="error">{{ errors.revision }}</Alert>
                <CustomerFields v-model="form.values" v-bind="fieldSettings" name-scope="values" :errors="errors" />
                <label
                    v-if="customerType === 'private'"
                    class="flex cursor-pointer items-center gap-2.5 rounded-lg border border-zinc-200 px-4 py-3 text-sm font-medium text-zinc-900"
                >
                    <FormCheckbox v-model="form.invoice_requested" name="invoice_requested" value="true" />
                    {{ tr('Always request an invoice') }}
                </label>
                <Button type="submit" class="self-start" :disabled="form.processing">{{
                    tr('Save billing details')
                }}</Button>
            </form>
        </Card>
    </AccountPage>
</template>
