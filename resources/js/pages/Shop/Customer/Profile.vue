<script setup lang="ts">
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import messagesIT from '../../../../translations/ui/shop.json';

import { Link, useForm, usePage } from '@inertiajs/vue3';
import { computed, onMounted, ref } from 'vue';

import Alert from '../../../components/Alert.vue';
import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import AccountPage from '../../../components/customer/AccountPage.vue';
import SegmentedControl from '../../../components/SegmentedControl.vue';
import CustomerFields from '../../../components/customer/CustomerFields.vue';
import { type CustomerField, type CustomerFieldChoices, type CustomerType } from '../../../types/customer-fields';
import { useRegistry, useStoreLanguage } from '../../../composables/storeLanguage';

const tr = useInterfaceLanguage(messagesIT);
const { path, enabled } = useStoreLanguage();
const { languageNames } = useRegistry();

const props = defineProps<{
    preferredLocale: string;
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
const preferred = ref(enabled.value.includes(props.preferredLocale) ? props.preferredLocale : '');
const editable = computed(() => props.fields.filter((field) => field.name !== 'email'));
const enhanced = ref(false);
const form = useForm<Record<string, string | number | null>>({});
const page = usePage();
const errors = computed(() => ({ ...page.props.errors, ...form.errors }));
onMounted(() => (enhanced.value = true));

function save(event: SubmitEvent) {
    if (event.submitter?.hasAttribute('formaction')) return;
    event.preventDefault();
    const data: Record<string, string | number | null> = {
        preferred_locale: preferred.value,
        customer_type: kind.value,
        revision: revisionAtLoad,
    };
    for (const { name } of editable.value) {
        if (props.choices[kind.value][name] !== 'hidden' && Object.hasOwn(values.value, name)) {
            data[name] = values.value[name] ?? '';
        }
    }
    form.transform(() => data).put(path('/account/profile'));
}
</script>

<template>
    <AccountPage section="profile" :title="tr('Profile details')" :csrf-token="csrfToken">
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
                <label class="grid gap-1 text-sm"
                    >{{ tr('Preferred language')
                    }}<select name="preferred_locale" class="rounded border p-2" v-model="preferred">
                        <option value="">{{ tr('Automatic') }}</option>
                        <option v-for="code in enabled" :value="code" :key="code">{{ languageNames[code] }}</option>
                    </select></label
                >
                <Alert v-if="errors.preferred_locale" tone="error">{{ errors.preferred_locale }}</Alert>
                <Alert v-if="errors.revision" tone="error">{{ errors.revision }}</Alert>
                <div class="grid gap-1.5">
                    <SegmentedControl
                        name="customer_type"
                        :label="tr('Customer type')"
                        :model-value="kind"
                        :options="[
                            { value: 'private', label: tr('Individual') },
                            { value: 'business', label: tr('Business') },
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
                        {{ tr('Email', 'Email') }}
                        <strong class="font-semibold text-zinc-900">{{ profile.email }}</strong>
                    </p>
                    <Link
                        v-if="!$page.props.assistance"
                        :href="path('/account/email')"
                        class="font-medium text-brand-800 hover:underline"
                        >{{ tr('Change email') }}</Link
                    >
                </div>
                <Button type="submit" class="self-start" :disabled="form.processing">{{ tr('Save profile') }}</Button>
                <Button
                    v-if="!enhanced"
                    type="submit"
                    variant="secondary"
                    class="self-start"
                    :formaction="path('/account/profile/fields')"
                    formnovalidate
                    >{{ tr('Update fields') }}</Button
                >
            </form>
        </Card>
    </AccountPage>
</template>
