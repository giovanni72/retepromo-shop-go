<script setup lang="ts">
import { Link, useForm, usePage } from '@inertiajs/vue3';
import { computed, onMounted, ref } from 'vue';

import Alert from '../../../components/Alert.vue';
import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import AccountPage from '../../../components/customer/AccountPage.vue';
import SegmentedControl from '../../../components/SegmentedControl.vue';
import CustomerFields from '../../../components/customer/CustomerFields.vue';
import { type CustomerField, type CustomerFieldChoices, type CustomerType } from '../../../types/customer-fields';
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
    <AccountPage section="profile" :title="text('Dati del profilo', 'Profile details')" :csrf-token="csrfToken">
        <Card class="w-full max-w-2xl">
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
                <Alert v-if="errors.revision" tone="error">{{ errors.revision }}</Alert>
                <div class="grid gap-1.5">
                    <SegmentedControl
                        name="customer_type"
                        :label="text('Tipo di cliente', 'Customer type')"
                        :model-value="kind"
                        :options="[
                            { value: 'private', label: text('Privato', 'Individual') },
                            { value: 'business', label: text('Azienda', 'Business') },
                        ]"
                        @update:model-value="kind = $event === 'business' ? 'business' : 'private'"
                    />
                    <p v-if="errors.customer_type" role="alert" class="text-sm text-red-700">
                        {{ errors.customer_type }}
                    </p>
                </div>
                <CustomerFields v-model="values" :fields="editable" :modes="choices[kind]" :errors="errors" />
                <div class="flex flex-wrap items-center justify-between gap-3 rounded-lg bg-zinc-50 px-4 py-3 text-sm">
                    <p class="min-w-0 wrap-anywhere">
                        Email <strong class="font-semibold text-zinc-900">{{ profile.email }}</strong>
                    </p>
                    <Link
                        v-if="!$page.props.assistance"
                        :href="path('/account/email')"
                        class="font-medium text-brand-800 hover:underline"
                        >{{ text('Cambia email', 'Change email') }}</Link
                    >
                </div>
                <Button type="submit" class="self-start" :disabled="form.processing">{{
                    text('Salva profilo', 'Save profile')
                }}</Button>
                <Button
                    v-if="!enhanced"
                    type="submit"
                    variant="secondary"
                    class="self-start"
                    :formaction="path('/account/profile/fields')"
                    formnovalidate
                    >{{ text('Aggiorna campi', 'Update fields') }}</Button
                >
            </form>
        </Card>
    </AccountPage>
</template>
