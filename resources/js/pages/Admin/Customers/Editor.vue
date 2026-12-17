<script setup lang="ts">
import { emailError, passwordError } from '../../../composables/formValidation';
import FormCheckbox from '../../../components/FormCheckbox.vue';
import { Head, Link, setLayoutProps, useForm } from '@inertiajs/vue3';
import { computed, onMounted, ref, watch } from 'vue';

import Badge from '../../../components/Badge.vue';
import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import FormSelect from '../../../components/FormSelect.vue';
import Tabs from '../../../components/Tabs.vue';
import CatalogPager from '../../../components/catalog/CatalogPager.vue';
import ModelInput from '../../../components/catalog/ModelInput.vue';
import CustomerFields from '../../../components/customer/CustomerFields.vue';
import StatusLabel from '../../../components/orders/StatusLabel.vue';
import { useAdminPermissions } from '../../../composables/adminPermissions';
import { useRegionalDate } from '../../../composables/regionalDate';
import { minorMoney, type Page } from '../../../types/catalog';
import type {
    CustomerField,
    CustomerFieldModes,
    CustomerFieldSettings,
    CustomerType,
} from '../../../types/customer-fields';
import { orderStatus, type Order } from '../../../types/orders';

const props = defineProps<{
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
        Pick<Order, 'id' | 'reference' | 'status' | 'currency' | 'gross_cents' | 'created_at' | 'display_status'>
    >;
    initialTab?: string;
}>();

const allowed = useAdminPermissions();
const regionalDate = useRegionalDate();
const canWrite = () => allowed('customers.write');
const path = '/admin/catalog/customers';
const editing = computed(() => props.customer.id > 0);
const customerPath = computed(() => `${path}/${props.customer.id}`);
const title = computed(() => (editing.value ? 'Scheda cliente' : 'Nuovo cliente'));
setLayoutProps({ title: title.value });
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
    { id: 'profile', label: 'Anagrafica' },
    ...(editing.value
        ? [
              { id: 'addresses', label: 'Indirizzi', count: props.addresses?.length },
              { id: 'billing', label: 'Fatturazione' },
              ...(props.orders ? [{ id: 'orders', label: 'Ordini' }] : []),
              ...(canWrite() ? [{ id: 'access', label: 'Accesso' }] : []),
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
    { value: 'private', label: 'Privato' },
    { value: 'business', label: 'Azienda' },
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
    if (window.confirm('Rimuovere i dati di fatturazione del cliente?')) {
        billingRemoval.delete(customerPath.value + '/billing', { preserveScroll: true });
    }
}
</script>

<template>
    <Head :title="title" />
    <Link :href="path" class="w-fit text-sm font-medium text-brand-800 hover:underline">Torna ai clienti</Link>
    <div v-if="editing" class="flex flex-wrap items-center justify-between gap-2">
        <h2 class="text-xl font-semibold text-zinc-900">{{ customer.email }}</h2>
        <div class="flex flex-wrap gap-2">
            <Link
                v-if="canWrite() && active"
                :href="customerPath + '/recovery'"
                class="self-center text-sm font-medium text-brand-800 hover:underline"
            >
                Recupero assistito
            </Link>
            <Badge :variant="active ? 'primary' : 'sabbia'">
                {{ active ? 'Attivo' : pendingConfirmation ? 'In attesa di attivazione' : 'Disattivato' }}
            </Badge>
            <Badge variant="sabbia">
                {{
                    customer.email_verified_at
                        ? 'Email verificata'
                        : emailVerificationExempt
                          ? 'Accesso immediato'
                          : 'Email da verificare'
                }}
            </Badge>
        </div>
    </div>
    <Link
        v-if="orders && !enhanced"
        :href="initialTab === 'orders' ? customerPath : customerPath + '?tab=orders'"
        class="w-fit text-sm font-medium text-brand-800 hover:underline"
        >{{ initialTab === 'orders' ? 'Torna all’anagrafica' : 'Storico ordini' }}</Link
    >
    <Tabs v-model="tab" label="Sezioni cliente" :items="tabs">
        <template #panel-profile>
            <Card title="Anagrafica cliente">
                <form @submit.prevent="saveProfile" @input="checkProfile">
                    <fieldset :disabled="!canWrite()" class="grid gap-4">
                        <div class="grid gap-4 sm:grid-cols-2">
                            <FormSelect
                                id="customer-type"
                                v-model="form.customer_type"
                                :options="types"
                                label="Tipo di cliente"
                                :error="form.errors.customer_type"
                            />
                            <FormSelect
                                id="customer-group"
                                :model-value="String(form.group_id)"
                                :options="groups"
                                label="Gruppo cliente"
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
                                label="Password iniziale"
                                :error="formErrors.password"
                                autocomplete="new-password"
                                minlength="12"
                                required
                            />
                            <ModelInput
                                id="customer-password-confirmation"
                                v-model="form.password_confirmation"
                                type="password"
                                label="Conferma password"
                                autocomplete="new-password"
                                minlength="12"
                                required
                            />
                        </div>
                        <label class="flex items-center gap-2 text-sm"
                            ><FormCheckbox v-model="form.active" /> Account attivo</label
                        >
                        <p v-if="form.errors.revision" role="alert" class="text-sm text-red-700">
                            {{ form.errors.revision }}
                        </p>
                        <Button v-if="canWrite()" type="submit" class="justify-self-start" :disabled="form.processing">
                            {{ editing ? 'Salva anagrafica' : 'Crea cliente' }}
                        </Button>
                    </fieldset>
                </form>
            </Card>
        </template>
        <template #panel-addresses>
            <Card title="Rubrica indirizzi">
                <template v-if="canWrite() && (addresses?.length ?? 0) < (addressLimit ?? 0)" #actions>
                    <Link
                        :href="customerPath + '/addresses/new'"
                        class="text-sm font-semibold text-brand-800 hover:underline"
                        >Nuovo indirizzo</Link
                    >
                </template>
                <p v-if="!addresses?.length" class="text-sm text-zinc-600">Nessun indirizzo salvato.</p>
                <ul v-else class="divide-y divide-zinc-100">
                    <li
                        v-for="address in addresses"
                        :key="address.id"
                        class="flex flex-wrap items-center gap-2 py-3 text-sm"
                    >
                        <Link
                            :href="`${customerPath}/addresses/${address.id}`"
                            class="font-semibold text-brand-800 hover:underline"
                            >{{ address.label }}</Link
                        >
                        <Badge v-if="address.isDefault" variant="sabbia">Predefinito</Badge>
                    </li>
                </ul>
            </Card>
        </template>
        <template #panel-billing>
            <Card title="Dati di fatturazione">
                <p v-if="!canWrite() && billing?.revision == null" class="text-sm text-zinc-600">
                    Nessun dato di fatturazione salvato.
                </p>
                <form
                    v-else-if="billingFields"
                    @submit.prevent="canWrite() && billingForm.put(customerPath + '/billing', { preserveScroll: true })"
                >
                    <fieldset :disabled="!canWrite()" class="grid gap-4">
                        <CustomerFields v-model="billingForm.values" v-bind="billingFields" :errors="billingErrors" />
                        <label v-if="customer.customer_type === 'private'" class="flex items-center gap-2 text-sm">
                            <FormCheckbox v-model="billingForm.invoice_requested" />
                            Fattura richiesta per impostazione predefinita
                        </label>
                        <p
                            v-if="billingForm.errors.revision || billingRemoval.errors.revision"
                            role="alert"
                            class="text-sm text-red-700"
                        >
                            {{ billingForm.errors.revision || billingRemoval.errors.revision }}
                        </p>
                        <div v-if="canWrite()" class="flex flex-wrap gap-3">
                            <Button type="submit" :disabled="billingForm.processing || billingRemoval.processing"
                                >Salva fatturazione</Button
                            >
                            <Button
                                v-if="billing?.revision != null"
                                variant="sabbia"
                                :disabled="billingForm.processing || billingRemoval.processing"
                                @click="deleteBilling"
                            >
                                Rimuovi dati
                            </Button>
                        </div>
                    </fieldset>
                </form>
            </Card>
        </template>
        <template #panel-orders>
            <Card v-if="orders" title="Storico ordini">
                <p v-if="!orders.data.length" class="text-sm text-zinc-600">Nessun ordine registrato.</p>
                <ul v-else class="divide-y divide-zinc-100">
                    <li
                        v-for="order in orders.data"
                        :key="order.id"
                        class="flex flex-wrap justify-between gap-3 py-3 text-sm"
                    >
                        <div>
                            <Link
                                :href="'/admin/orders/' + order.id"
                                class="font-semibold text-brand-800 hover:underline"
                                >{{ order.reference }}</Link
                            >
                            <p class="text-xs text-zinc-600">{{ regionalDate(order.created_at) }}</p>
                        </div>
                        <div class="flex flex-wrap items-center gap-2">
                            <StatusLabel
                                :name="order.display_status?.name_it ?? orderStatus[order.status]"
                                :color="order.display_status?.color"
                            />
                            <span class="font-semibold tabular-nums">{{
                                minorMoney(order.gross_cents, order.currency)
                            }}</span>
                        </div>
                    </li>
                </ul>
                <CatalogPager page-key="orders_page" :page="orders" label="Pagine storico ordini" preserve-state />
            </Card>
        </template>
        <template #panel-access>
            <Card title="Sessioni cliente">
                <form
                    class="grid gap-3"
                    @submit.prevent="
                        revokeForm.post(customerPath + '/access', {
                            preserveScroll: true,
                        })
                    "
                >
                    <p class="text-sm text-zinc-600">
                        Il cliente dovrà accedere di nuovo sui dispositivi già collegati.
                    </p>
                    <label class="flex items-center gap-2 text-sm">
                        <FormCheckbox v-model="revokeForm.confirm" /> Conferma la revoca
                    </label>
                    <p
                        v-if="revokeForm.errors.confirm || revokeForm.errors.revision"
                        role="alert"
                        class="text-sm text-red-700"
                    >
                        {{ revokeForm.errors.confirm || revokeForm.errors.revision }}
                    </p>
                    <Button
                        type="submit"
                        variant="sabbia"
                        class="justify-self-start"
                        :disabled="!revokeForm.confirm || revokeForm.processing"
                        >Revoca sessioni</Button
                    >
                </form>
            </Card>
        </template>
    </Tabs>
</template>
