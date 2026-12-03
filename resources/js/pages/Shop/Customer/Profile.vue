<script setup lang="ts">
import type { FormDataConvertible } from '@inertiajs/core';
import { Form, Head, Link } from '@inertiajs/vue3';
import { computed, ref } from 'vue';

import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import FormInput from '../../../components/FormInput.vue';
import FormSelect from '../../../components/FormSelect.vue';
import CustomerFields from '../../../components/customer/CustomerFields.vue';
import {
    customerTypes,
    type CustomerField,
    type CustomerFieldChoices,
    type CustomerType,
} from '../../../types/customer-fields';

const props = defineProps<{
    customerType: CustomerType;
    revision: number;
    profile: Record<string, string>;
    fields: CustomerField[];
    choices: CustomerFieldChoices;
}>();
const revisionAtLoad = props.revision;
const kind = ref(props.customerType);
const values = ref({ ...props.profile });
const editable = computed(() => props.fields.filter((field) => field.name !== 'email'));

function profilePayload(data: Record<string, FormDataConvertible>) {
    // A newly visible, untouched field may already have a value stored on the server.
    for (const { name } of editable.value) {
        if (data[name] === '' && !Object.hasOwn(values.value, name)) delete data[name];
    }
    return { ...data, revision: revisionAtLoad };
}
</script>

<template>
    <Head title="Dati del profilo" />
    <div class="flex w-full max-w-2xl flex-col gap-4">
        <Link href="/account" class="w-fit text-sm font-medium text-brand-800 hover:underline"
            >Torna al mio account</Link
        >
        <h1 class="text-3xl font-semibold tracking-tight text-zinc-900">Dati del profilo</h1>
        <Card>
            <Form
                action="/account/profile"
                method="put"
                :transform="profilePayload"
                class="flex flex-col gap-4"
                v-slot="{ errors, processing }"
            >
                <p v-if="errors.revision" role="alert" class="text-sm text-red-700">{{ errors.revision }}</p>
                <FormSelect
                    id="customer_type"
                    name="customer_type"
                    label="Tipo di cliente"
                    :model-value="kind"
                    :options="customerTypes"
                    :error="errors.customer_type"
                    required
                    @update:model-value="kind = $event === 'business' ? 'business' : 'private'"
                />
                <CustomerFields v-model="values" :fields="editable" :modes="choices[kind]" :errors="errors" />
                <FormInput id="email" label="Email" type="email" :value="profile.email" readonly />
                <Button type="submit" class="self-start" :disabled="processing">Salva profilo</Button>
            </Form>
        </Card>
    </div>
</template>
