<script setup lang="ts">
import { emailError, passwordError } from '../../../composables/formValidation';
import { Head, Link } from '@inertiajs/vue3';
import { computed, onMounted, ref } from 'vue';

import AuthCard from '../../../components/AuthCard.vue';
import AuthForm from '../../../components/AuthForm.vue';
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
import { useStoreLanguage } from '../../../composables/storeLanguage';

const { path, text } = useStoreLanguage();

const props = defineProps<{
    fields: CustomerField[];
    choices: CustomerFieldChoices;
    registrationMode: 'session' | 'immediate' | 'confirmation';
    csrfToken: string;
    initialType: CustomerType;
    initialValues: Record<string, string>;
}>();

const customerType = ref(props.initialType);
const values = ref({ ...props.initialValues });
const localErrors = ref<{ email?: string; password?: string }>({});
const enhanced = ref(false);
onMounted(() => (enhanced.value = true));
const options = computed(() =>
    customerTypes.map((option) => ({
        ...option,
        label: text(option.label, option.value === 'business' ? 'Business' : 'Individual'),
    })),
);

function validateCredentials(event: Event) {
    const input = event.target;
    if (!(input instanceof HTMLInputElement) || !input.form) return;

    if (input.name === 'email') {
        localErrors.value.email = emailError(input.value, text);
    } else if (input.name === 'password' || input.name === 'password_confirmation') {
        const fields = input.form.elements;
        const password = (fields.namedItem('password') as HTMLInputElement).value;
        const confirmation = (fields.namedItem('password_confirmation') as HTMLInputElement).value;
        localErrors.value.password = passwordError(
            password,
            confirmation || (input.name === 'password_confirmation' ? '' : undefined),
            text,
        );
    }
}
</script>

<template>
    <Head :title="text('Crea un account', 'Create an account')" />

    <AuthCard :title="text('Crea un account', 'Create an account')">
        <p v-if="registrationMode === 'confirmation'" class="text-sm text-zinc-600">
            {{
                text(
                    'Dopo la registrazione riceverai un link per attivare l’account prima di accedere.',
                    'After registering, we’ll email you a link to activate your account before you sign in.',
                )
            }}
        </p>
        <AuthForm
            :action="path('/register')"
            :csrf-token="csrfToken"
            :reset-on-error="['password', 'password_confirmation']"
            class="flex flex-col gap-5"
            @input="validateCredentials"
            @change="validateCredentials"
            @before="localErrors = {}"
            v-slot="{ errors, processing }"
        >
            <FormSelect
                id="customer_type"
                name="customer_type"
                :label="text('Tipo di cliente', 'Customer type')"
                :model-value="customerType"
                :options="options"
                :error="errors.customer_type"
                required
                @update:model-value="customerType = $event === 'business' ? 'business' : 'private'"
            />
            <CustomerFields
                v-model="values"
                :fields="fields"
                :modes="choices[customerType]"
                :errors="{ ...errors, ...localErrors }"
            />
            <PasswordFields :error="'password' in localErrors ? localErrors.password : errors.password" />
            <p v-if="errors.registration" role="alert" class="text-sm text-red-700">{{ errors.registration }}</p>

            <Button type="submit" :disabled="processing" :aria-busy="processing">
                {{
                    processing
                        ? text('Creazione in corso…', 'Creating account…')
                        : text('Crea account', 'Create account')
                }}
            </Button>
            <Button
                v-if="!enhanced"
                type="submit"
                variant="sabbia"
                :formaction="path('/register/fields')"
                formnovalidate
                @click.prevent
                >{{ text('Aggiorna campi', 'Update fields') }}</Button
            >
        </AuthForm>

        <Link :href="path('/login')" class="w-fit text-sm font-medium text-brand-800 hover:underline">{{
            text('Hai già un account? Accedi', 'Already have an account? Sign in')
        }}</Link>
    </AuthCard>
</template>
