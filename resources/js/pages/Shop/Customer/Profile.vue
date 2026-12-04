<script setup lang="ts">
import { Head, Link, useForm, usePage } from '@inertiajs/vue3';
import { computed, onMounted, ref } from 'vue';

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
import { useStoreLanguage } from '../../../composables/storeLanguage';

const { path, text } = useStoreLanguage();

const props = defineProps<{
    customerType: CustomerType;
    revision: number | null;
    profile: Record<string, string>;
    fields: CustomerField[];
    choices: CustomerFieldChoices;
    csrfToken: string;
}>();
const revisionAtLoad = props.revision;
const kind = ref(props.customerType);
const values = ref({ ...props.profile });
const editable = computed(() => props.fields.filter((field) => field.name !== 'email'));
const enhanced = ref(false);
const form = useForm<Record<string, string | number | null>>({});
const page = usePage();
const errors = computed(() => ({ ...page.props.errors, ...form.errors }));
onMounted(() => (enhanced.value = true));

function save(event: SubmitEvent) {
    if (event.submitter?.hasAttribute('formaction')) return;
    event.preventDefault();
    const data: Record<string, string | number | null> = { customer_type: kind.value, revision: revisionAtLoad };
    for (const { name } of editable.value) {
        if (props.choices[kind.value][name] !== 'hidden' && Object.hasOwn(values.value, name)) {
            data[name] = values.value[name] ?? '';
        }
    }
    form.transform(() => data).put(path('/account/profile'));
}
</script>

<template>
    <Head :title="text('Dati del profilo', 'Profile details')" />
    <div class="flex w-full max-w-2xl flex-col gap-4">
        <Link :href="path('/account')" class="w-fit text-sm font-medium text-brand-800 hover:underline">{{
            text('Torna al mio account', 'Back to my account')
        }}</Link>
        <h1 class="text-3xl font-semibold tracking-tight text-zinc-900">
            {{ text('Dati del profilo', 'Profile details') }}
        </h1>
        <Card>
            <form
                :action="path('/account/profile')"
                method="post"
                class="flex flex-col gap-4"
                :novalidate="!enhanced"
                @submit="save"
            >
                <input type="hidden" name="_method" value="PUT" />
                <input type="hidden" name="_token" :value="csrfToken" />
                <input type="hidden" name="revision" :value="revisionAtLoad ?? ''" />
                <p v-if="errors.revision" role="alert" class="text-sm text-red-700">{{ errors.revision }}</p>
                <FormSelect
                    id="customer_type"
                    name="customer_type"
                    :label="text('Tipo di cliente', 'Customer type')"
                    :model-value="kind"
                    :options="customerTypes"
                    :error="errors.customer_type"
                    required
                    @update:model-value="kind = $event === 'business' ? 'business' : 'private'"
                />
                <CustomerFields v-model="values" :fields="editable" :modes="choices[kind]" :errors="errors" />
                <FormInput id="email" label="Email" type="email" :value="profile.email" readonly />
                <Button type="submit" class="self-start" :disabled="form.processing">{{
                    text('Salva profilo', 'Save profile')
                }}</Button>
                <Button
                    v-if="!enhanced"
                    type="submit"
                    variant="sabbia"
                    class="self-start"
                    :formaction="path('/account/profile/fields')"
                    formnovalidate
                    >{{ text('Aggiorna campi', 'Update fields') }}</Button
                >
            </form>
        </Card>
    </div>
</template>
