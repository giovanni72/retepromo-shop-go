<script setup lang="ts">
import PrivacyLink from '../../../components/PrivacyLink.vue';
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import messagesIT from '../../../../translations/ui/shop.json';

import { emailError, passwordError } from '../../../composables/formValidation';
import { Head, Link } from '@inertiajs/vue3';
import { computed, onMounted, ref } from 'vue';

import Alert from '../../../components/Alert.vue';
import AuthCard from '../../../components/AuthCard.vue';
import AuthForm from '../../../components/AuthForm.vue';
import Button from '../../../components/Button.vue';
import SegmentedControl from '../../../components/SegmentedControl.vue';
import PasswordFields from '../../../components/PasswordFields.vue';
import CustomerFields from '../../../components/customer/CustomerFields.vue';
import {
    customerTypes,
    type CustomerField,
    type CustomerFieldChoices,
    type CustomerType,
} from '../../../types/customer-fields';
import { useStoreLanguage } from '../../../composables/storeLanguage';

const tr = useInterfaceLanguage(messagesIT);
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
        label: option.value === 'business' ? text('Azienda', 'Business') : text('Privato', 'Individual'),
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
    <Head :title="tr('Create an account')" />

    <AuthCard icon="users" wide :title="tr('Create an account')">
        <Alert v-if="registrationMode === 'confirmation'">
            {{ tr('After registering, we’ll email you a link to activate your account before you sign in.') }}
        </Alert>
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
            <div class="grid gap-1.5">
                <SegmentedControl
                    name="customer_type"
                    :label="tr('Customer type')"
                    :model-value="customerType"
                    :options="options"
                    @update:model-value="customerType = $event === 'business' ? 'business' : 'private'"
                />
                <p v-if="errors.customer_type" role="alert" class="text-sm text-red-700">{{ errors.customer_type }}</p>
            </div>
            <CustomerFields
                v-model="values"
                :fields="fields"
                :modes="choices[customerType]"
                :errors="{ ...errors, ...localErrors }"
            />
            <div class="grid items-start gap-4 sm:grid-cols-2">
                <PasswordFields :error="'password' in localErrors ? localErrors.password : errors.password" />
            </div>
            <Alert v-if="errors.registration" tone="error">{{ errors.registration }}</Alert>

            <PrivacyLink />
            <Button type="submit" class="min-h-11 w-full" :disabled="processing" :aria-busy="processing">
                {{ processing ? tr('Creating account…') : tr('Create account') }}
            </Button>
            <Button
                v-if="!enhanced"
                type="submit"
                variant="secondary"
                :formaction="path('/register/fields')"
                formnovalidate
                @click.prevent
                >{{ tr('Update fields') }}</Button
            >
        </AuthForm>
        <template #links>
            <Link :href="path('/login')" class="hover:underline">{{ tr('Already have an account? Sign in') }}</Link>
        </template>
    </AuthCard>
</template>
