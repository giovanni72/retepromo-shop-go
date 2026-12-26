<script setup lang="ts">
import returnTexts from '../../../../translations/ui/returns.json';

import { useRegionalFormat } from '../../../composables/regionalFormat';
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import messagesIT from '../../../../translations/ui/adminCustomers.json';

import Alert from '../../../components/Alert.vue';
import { emailError, passwordError } from '../../../composables/formValidation';
import FormCheckbox from '../../../components/FormCheckbox.vue';
import { Head, Link, useForm } from '@inertiajs/vue3';
import { computed, onMounted, ref, watch } from 'vue';

import Badge from '../../../components/Badge.vue';
import Button from '../../../components/Button.vue';
import ButtonLink from '../../../components/ButtonLink.vue';
import Card from '../../../components/Card.vue';
import FormSelect from '../../../components/FormSelect.vue';
import CustomerAccess from '../../../components/customer/CustomerAccess.vue';
import PageHeader from '../../../components/PageHeader.vue';
import Tabs from '../../../components/Tabs.vue';
import CatalogPager from '../../../components/catalog/CatalogPager.vue';
import ModelInput from '../../../components/catalog/ModelInput.vue';
import CustomerFields from '../../../components/customer/CustomerFields.vue';
import StatusLabel from '../../../components/orders/StatusLabel.vue';
import { statusName } from '../../../components/orders/statusOptions';
import { useAdminPermissions } from '../../../composables/adminPermissions';
import { useRegionalDate } from '../../../composables/regionalDate';
import { type Page } from '../../../types/catalog';
import type {
    CustomerField,
    CustomerFieldModes,
    CustomerFieldSettings,
    CustomerType,
} from '../../../types/customer-fields';
import { englishOrderStatus, orderStatus, type Order } from '../../../types/orders';
const formats = useRegionalFormat();

const tr = useInterfaceLanguage(messagesIT);
import { caseNumber, kinds, stages, type ReturnCase } from '@/types/returns';
const rt = useInterfaceLanguage(returnTexts);
const props = defineProps<{
    returnCases?: ReturnCase[];
    customer: {
        id: number;
        customer_type: CustomerType;
        email: string;
        email_verified_at: string | null;
        created_at: string;
    };
    values: Record<string, string>;
    active: boolean;
    pendingConfirmation?: boolean;
    emailVerificationExempt: boolean;
    revision: number;
    groupID: number;
    groups: { id: number; name_it: string }[];
    accountFields: CustomerField[];
    accountModes: Record<CustomerType, CustomerFieldModes>;
    addresses?: { id: number; label: string; isDefault: boolean }[];
    addressLimit?: number;
    billing?: { revision: number | null; invoiceRequested: boolean };
    billingValues?: Record<string, string>;
    billingFields?: CustomerFieldSettings;
    orders?: Page<
        Pick<Order, 'id' | 'reference' | 'status' | 'currency' | 'gross_cents' | 'created_at' | 'display_status'> & {
            pickup_order: boolean;
        }
    >;
    initialTab?: string;
}>();

const allowed = useAdminPermissions();
const regionalDate = useRegionalDate();
const canWrite = () => allowed(editing.value ? 'customers.write' : 'customers.create');
const path = '/admin/catalog/customers';
const editing = computed(() => props.customer.id > 0);
const customerPath = computed(() => `${path}/${props.customer.id}`);
const title = computed(() => (editing.value ? tr('Customer record') : tr('New customer')));
const tab = ref(props.initialTab ?? 'profile');
const enhanced = ref(false);
onMounted(() => {
    enhanced.value = true;
});
watch(
    () => props.initialTab,
    (initialTab) => {
        if (initialTab) tab.value = initialTab;
    },
);
const tabs = computed(() => [
    { id: 'profile', label: tr('Details') },
    ...(editing.value
        ? [
              { id: 'addresses', label: tr('Addresses'), count: props.addresses?.length },
              { id: 'billing', label: tr('Billing') },
              ...(props.returnCases
                  ? [{ id: 'returns', label: rt('After-sales'), count: props.returnCases.length }]
                  : []),
              ...(props.orders ? [{ id: 'orders', label: tr('Orders') }] : []),
              ...(allowed('customers.recovery') ? [{ id: 'access', label: tr('Access') }] : []),
          ]
        : []),
]);

const profileValues = () => ({
    customer_type: props.customer.customer_type as string,
    group_id: props.groupID,
    active: props.active,
    revision: props.revision,
    password: '',
    password_confirmation: '',
    values: { ...props.values },
});
const billingValues = () => ({
    revision: props.billing?.revision ?? null,
    invoice_requested: props.billing?.invoiceRequested ?? false,
    values: { ...props.billingValues },
});
const form = useForm(profileValues());
const billingForm = useForm(billingValues());
const billingRemoval = useForm({ revision: props.billing?.revision ?? null });
const revokeForm = useForm({ revision: props.revision, confirm: false });
watch(
    () => props.revision,
    () => {
        localErrors.value = {};
        form.defaults(profileValues());
        form.reset();
        revokeForm.revision = props.revision;
        revokeForm.confirm = false;
    },
);
watch(
    () => props.billing?.revision,
    () => {
        billingForm.defaults(billingValues());
        billingForm.reset();
        billingRemoval.revision = props.billing?.revision ?? null;
    },
);

const localErrors = ref<{ email?: string; password?: string }>({});
function checkProfile(event: Event) {
    const input = event.target;
    if (!(input instanceof HTMLInputElement)) return;
    if (input.id === 'email') {
        localErrors.value.email = emailError(input.value);
    } else if (input.id === 'customer-password' || input.id === 'customer-password-confirmation') {
        const confirmation =
            form.password_confirmation || (input.id === 'customer-password-confirmation' ? '' : undefined);
        localErrors.value.password = passwordError(form.password, confirmation);
    }
}
const formErrors = computed<Record<string, string | undefined>>(() => ({ ...form.errors, ...localErrors.value }));
const billingErrors = computed<Record<string, string | undefined>>(() => billingForm.errors);
const groups = props.groups.map(({ id, name_it }) => ({ value: String(id), label: name_it }));
const types = [
    { value: 'private', label: tr('Individual') },
    { value: 'business', label: tr('Business') },
];

function saveProfile() {
    localErrors.value = {};
    if (!canWrite()) return;
    if (editing.value) {
        form.put(customerPath.value, { preserveScroll: true });
    } else {
        form.post(path, { onFinish: () => form.reset('password', 'password_confirmation') });
    }
}

function deleteBilling() {
    if (window.confirm(tr('Remove customer billing data?'))) {
        billingRemoval.delete(customerPath.value + '/billing', { preserveScroll: true });
    }
}
</script>

<template>
    <Head :title="title" />
    <PageHeader
        :title="editing ? customer.email : title"
        :back-href="path"
        :back-label="tr('Clienti', 'Customers')"
        :description="editing ? undefined : tr('Anagrams, group and access of the new customer.')"
    >
        <template v-if="editing" #badges>
            <Badge :variant="active ? 'cielo' : 'sabbia'" dot>
                {{ active ? tr('Active') : pendingConfirmation ? tr('Waiting for activation') : tr('Inactive') }}
            </Badge>
            <Badge variant="secondary">
                {{
                    customer.email_verified_at
                        ? tr('Email verified')
                        : emailVerificationExempt
                          ? tr('Immediate access')
                          : tr('Email to check')
                }}
            </Badge>
        </template>
        <template v-if="editing && active && allowed('customers.recovery', 'customers.impersonate')" #actions>
            <CustomerAccess :id="customer.id" />
            <ButtonLink
                v-if="allowed('customers.recovery')"
                :href="customerPath + '/recovery'"
                variant="secondary"
                icon="refresh"
                >{{ tr('Assisted recovery') }}</ButtonLink
            >
        </template>
    </PageHeader>
    <Link
        v-if="orders && !enhanced"
        :href="initialTab === 'orders' ? customerPath : customerPath + '?tab=orders'"
        class="w-fit text-sm font-medium text-mare-800 hover:underline"
        >{{ initialTab === 'orders' ? tr('Back to the chart') : tr('Historical orders') }}</Link
    >
    <Tabs v-model="tab" :label="tr('Customer Sections')" :items="tabs">
        <template #panel-profile>
            <Card :title="tr('Analyst customer')" icon="users">
                <form @submit.prevent="saveProfile" @input="checkProfile">
                    <fieldset :disabled="!canWrite()" class="grid gap-4">
                        <div class="grid gap-4 sm:grid-cols-2">
                            <FormSelect
                                id="customer-type"
                                v-model="form.customer_type"
                                :options="types"
                                :label="tr('Customer type')"
                                :error="form.errors.customer_type"
                            />
                            <FormSelect
                                id="customer-group"
                                :model-value="String(form.group_id)"
                                :options="groups"
                                :label="tr('Customer Group')"
                                :error="form.errors.group_id"
                                @update:model-value="form.group_id = Number($event)"
                            />
                        </div>
                        <CustomerFields
                            v-model="form.values"
                            :fields="accountFields"
                            :modes="accountModes[form.customer_type as CustomerType]"
                            :errors="formErrors"
                        />
                        <div v-if="!editing" class="grid gap-4 sm:grid-cols-2">
                            <ModelInput
                                id="customer-password"
                                v-model="form.password"
                                type="password"
                                :label="tr('Initial password')"
                                :error="formErrors.password"
                                autocomplete="new-password"
                                minlength="12"
                                required
                            />
                            <ModelInput
                                id="customer-password-confirmation"
                                v-model="form.password_confirmation"
                                type="password"
                                :label="tr('Confirm password')"
                                autocomplete="new-password"
                                minlength="12"
                                required
                            />
                        </div>
                        <label class="flex items-center gap-2 text-sm"
                            ><FormCheckbox v-model="form.active" /> {{ tr('Active account') }}</label
                        >
                        <Alert v-if="form.errors.revision" tone="error">
                            {{ form.errors.revision }}
                        </Alert>
                        <Button v-if="canWrite()" type="submit" class="justify-self-start" :disabled="form.processing">
                            {{ editing ? tr('Save analyst') : tr('Create a customer') }}
                        </Button>
                    </fieldset>
                </form>
            </Card>
        </template>
        <template #panel-addresses>
            <Card :title="tr('Address book')" icon="users">
                <template v-if="canWrite() && (addresses?.length ?? 0) < (addressLimit ?? 0)" #actions>
                    <ButtonLink :href="customerPath + '/addresses/new'" size="sm" icon="plus">{{
                        tr('New address')
                    }}</ButtonLink>
                </template>
                <p v-if="!addresses?.length" class="text-sm text-zinc-600">{{ tr('No address saved.') }}</p>
                <ul v-else class="divide-y divide-zinc-100">
                    <li
                        v-for="address in addresses"
                        :key="address.id"
                        class="flex flex-wrap items-center gap-2 py-3 text-sm"
                    >
                        <Link
                            :href="`${customerPath}/addresses/${address.id}`"
                            class="font-semibold text-mare-800 hover:underline"
                            >{{ address.label }}</Link
                        >
                        <Badge v-if="address.isDefault" variant="sabbia">{{ tr('Default') }}</Badge>
                    </li>
                </ul>
            </Card>
        </template>
        <template #panel-billing>
            <Card :title="tr('Billing details')" icon="card">
                <p v-if="!canWrite() && billing?.revision == null" class="text-sm text-zinc-600">
                    {{ tr('No billing data saved.') }}
                </p>
                <form
                    v-else-if="billingFields"
                    @submit.prevent="canWrite() && billingForm.put(customerPath + '/billing', { preserveScroll: true })"
                >
                    <fieldset :disabled="!canWrite()" class="grid gap-4">
                        <CustomerFields v-model="billingForm.values" v-bind="billingFields" :errors="billingErrors" />
                        <label v-if="customer.customer_type === 'private'" class="flex items-center gap-2 text-sm">
                            <FormCheckbox v-model="billingForm.invoice_requested" />
                            {{ tr('Invoice required by default') }}
                        </label>
                        <Alert v-if="billingForm.errors.revision || billingRemoval.errors.revision" tone="error">
                            {{ billingForm.errors.revision || billingRemoval.errors.revision }}
                        </Alert>
                        <div v-if="canWrite()" class="flex flex-wrap gap-3">
                            <Button type="submit" :disabled="billingForm.processing || billingRemoval.processing">{{
                                tr('Save Invoicing')
                            }}</Button>
                            <Button
                                v-if="billing?.revision != null"
                                variant="secondary"
                                :disabled="billingForm.processing || billingRemoval.processing"
                                @click="deleteBilling"
                            >
                                {{ tr('Remove Data') }}
                            </Button>
                        </div>
                    </fieldset>
                </form>
            </Card>
        </template>
        <template #panel-returns>
            <Card :title="rt('Returns and support')" icon="package">
                <p v-if="!returnCases?.length" class="text-sm text-zinc-600">{{ rt('No recorded cases.') }}</p>
                <Link
                    v-for="c in returnCases"
                    :key="c.id"
                    :href="'/admin/returns/' + c.id"
                    class="flex flex-wrap justify-between gap-2 border-b border-zinc-200 py-3 text-sm text-mare-800"
                    ><b>{{ caseNumber(c.id) }} · {{ rt(kinds[c.kind]!) }}</b
                    ><span>{{ rt(stages[c.stage]!) }}</span></Link
                >
            </Card>
        </template>
        <template #panel-orders>
            <Card v-if="orders" :title="tr('Historical orders')" icon="list">
                <p v-if="!orders.data.length" class="text-sm text-zinc-600">{{ tr('No order registered.') }}</p>
                <ul v-else class="divide-y divide-zinc-100">
                    <li
                        v-for="order in orders.data"
                        :key="order.id"
                        class="flex flex-wrap justify-between gap-3 py-3 text-sm"
                    >
                        <div>
                            <Link
                                :href="'/admin/orders/' + order.id"
                                class="font-semibold text-mare-800 hover:underline"
                                >{{ order.reference }}</Link
                            >
                            <p class="text-xs text-zinc-600">{{ regionalDate(order.created_at) }}</p>
                        </div>
                        <div class="flex flex-wrap items-center gap-2">
                            <StatusLabel
                                :name="
                                    order.display_status
                                        ? statusName(order.display_status, order.pickup_order)
                                        : tr(orderStatus[order.status], englishOrderStatus[order.status])
                                "
                                :color="order.display_status?.color"
                            />
                            <span class="font-semibold tabular-nums">{{
                                formats.money(order.gross_cents, order.currency)
                            }}</span>
                        </div>
                    </li>
                </ul>
                <CatalogPager
                    page-key="orders_page"
                    :page="orders"
                    :label="tr('Historical page orders')"
                    preserve-state
                />
            </Card>
        </template>
        <template #panel-access>
            <Card :title="tr('Customer Sessions')" icon="users">
                <form
                    class="grid gap-3"
                    @submit.prevent="
                        revokeForm.post(customerPath + '/access', {
                            preserveScroll: true,
                        })
                    "
                >
                    <p class="text-sm text-zinc-600">
                        {{ tr('The customer will have to access the already connected devices again.') }}
                    </p>
                    <label class="flex items-center gap-2 text-sm">
                        <FormCheckbox v-model="revokeForm.confirm" /> {{ tr('Confirm the revocation') }}
                    </label>
                    <Alert v-if="revokeForm.errors.confirm || revokeForm.errors.revision" tone="error">
                        {{ revokeForm.errors.confirm || revokeForm.errors.revision }}
                    </Alert>
                    <Button
                        type="submit"
                        variant="danger"
                        class="justify-self-start"
                        :disabled="!revokeForm.confirm || revokeForm.processing"
                        >{{ tr('Revoca sessions') }}</Button
                    >
                </form>
            </Card>
        </template>
    </Tabs>
</template>
