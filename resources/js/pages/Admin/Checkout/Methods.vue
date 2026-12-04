<script setup lang="ts">
import { useAdminPermissions } from '../../../composables/adminPermissions';
import { Head, Link, setLayoutProps, useForm, usePage } from '@inertiajs/vue3';
import { computed, ref, watch } from 'vue';

import Badge from '../../../components/Badge.vue';
import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import FormField from '../../../components/FormField.vue';
import MethodFields from '../../../components/checkout/MethodFields.vue';
import { freeShippingKind, shippingKinds } from '../../../types/cart';
import type { Choice } from '../../../types/catalog';
import {
    countryOptions,
    methodKinds as kinds,
    methodSnapshot,
    type CheckoutMethod as Method,
    type MethodRevisions,
    type MethodSettings,
} from '../../../types/checkout-methods';
import type { OrderStatus } from '../../../types/orders';

const props = defineProps<{
    methods: Method[];
    classes: Choice[];
    countries: string[];
    settings: MethodSettings;
    methodRevisions: MethodRevisions;
    checkoutSettings: {
        guest_enabled: boolean;
    };
    enabledCountries: string[];
    orderStatuses: OrderStatus[];
    paymentProviders: Record<string, boolean>;
}>();
setLayoutProps({ title: 'Spedizioni e pagamenti' });
const path = '/admin/catalog/checkout-methods';
function configurationSnapshot() {
    return {
        guest_enabled: props.checkoutSettings.guest_enabled,
        countries: [...props.enabledCountries],
        fiscal_revision: props.settings.revision,
    };
}
const config = useForm(configurationSnapshot());
function resetConfiguration() {
    config.defaults(configurationSnapshot()).reset();
}
watch(
    () => props.settings.revision,
    () => {
        if (!config.isDirty && !config.processing) resetConfiguration();
    },
);
const editing = ref<number>();
const provider = computed(() => props.methods.find((item) => item.id === editing.value)?.provider_id);
const form = useForm(methodSnapshot(props.settings, props.methodRevisions));
const removal = useForm({ ...props.methodRevisions });
const destinations = countryOptions(props.countries);
const shipping = computed(() => shippingKinds.includes(form.kind));
const freeShipping = computed(() => form.kind === freeShippingKind);

function edit(method?: Method) {
    editing.value = method?.id;
    form.clearErrors();
    form.defaults(methodSnapshot(props.settings, props.methodRevisions, method)).reset();
}
watch(
    [
        () => props.methodRevisions.shipping_revision,
        () => props.methodRevisions.payment_revision,
        () => props.settings.currency,
        () => props.settings.price_mode,
    ],
    () => {
        if (!form.processing && !form.isDirty) edit(props.methods.find((item) => item.id === editing.value));
    },
);
function save() {
    const options = { preserveScroll: true, onSuccess: () => edit() };
    form.transform((data) => ({
        ...data,
        ...(freeShipping.value ? { fee_kind: 'fixed', fee: '0,00', threshold: '0,00', tax_class_id: null } : {}),
        delivery_days: shipping.value ? data.delivery_days : null,
        initial_status_id: shipping.value ? null : data.initial_status_id,
    }));
    if (editing.value) form.put(path + '/' + editing.value, options);
    else form.post(path, options);
}
function remove(method: Method) {
    if (!window.confirm(`Eliminare il metodo «${method.name}»?`)) return;
    Object.assign(removal, props.methodRevisions);
    removal.delete(path + '/' + method.id, {
        preserveScroll: true,
        onSuccess: () => {
            if (editing.value === method.id) edit();
        },
    });
}
const allowed = useAdminPermissions();
const canWrite = () => allowed('settings.write');
const page = usePage();
</script>

<template>
    <Head title="Spedizioni e pagamenti" />
    <nav aria-label="Configurazione checkout" class="flex flex-wrap gap-4 text-sm font-semibold text-brand-800">
        <Link href="/admin/settings/shipping" class="hover:underline">Spedizioni</Link>
        <Link href="/admin/settings/payments" class="hover:underline">Pagamenti</Link>
        <Link href="/admin/settings/countries" class="hover:underline">Paesi abilitati</Link>
    </nav>
    <Link
        v-if="allowed('taxes.read')"
        href="/admin/catalog/taxes"
        class="w-fit text-sm font-medium text-brand-800 hover:underline"
        >Gestisci classi fiscali</Link
    >
    <Link href="/admin/settings/order-statuses" class="w-fit text-sm font-medium text-brand-800 hover:underline"
        >Gestisci stati ordine</Link
    >
    <Card title="Destinazioni e accesso al checkout">
        <form
            class="grid max-w-xl gap-3"
            @submit.prevent="config.put(path + '/settings', { preserveScroll: true, onSuccess: resetConfiguration })"
        >
            <FormField
                id="enabled-countries"
                label="Paesi abilitati agli ordini"
                :error="config.errors.countries"
                v-slot="{ describedBy }"
            >
                <select
                    id="enabled-countries"
                    v-model="config.countries"
                    class="form-field h-auto min-h-28 py-2"
                    multiple
                    size="5"
                    :aria-describedby="describedBy"
                >
                    <option v-for="item in destinations" :key="item.value" :value="item.value">{{ item.label }}</option>
                </select>
            </FormField>
            <label class="flex items-center gap-2 text-sm"
                ><input v-model="config.guest_enabled" type="checkbox" class="accent-brand-800" /> Consenti ordini senza
                account</label
            >
            <div v-if="config.errors.fiscal_revision" role="alert" class="text-sm text-red-700">
                <p>{{ config.errors.fiscal_revision }}</p>
                <Link :href="path" class="mt-1 inline-block font-semibold underline">Ricarica configurazione</Link>
            </div>
            <Link
                v-if="allowed('email.read')"
                href="/admin/settings/email"
                class="w-fit text-sm font-medium text-brand-800 hover:underline"
            >
                Configura le notifiche email
            </Link>
            <Button v-if="canWrite()" type="submit" class="justify-self-start" :disabled="config.processing"
                >Salva impostazioni</Button
            >
        </form>
    </Card>
    <div
        v-if="page.props.errors?.method_revision"
        role="alert"
        class="rounded-lg border border-red-200 bg-red-50 p-4 text-sm text-red-900"
    >
        <p>{{ page.props.errors.method_revision }}</p>
        <Link :href="path" class="mt-2 inline-block font-semibold underline">Ricarica metodi</Link>
    </div>
    <div class="grid items-start gap-4 lg:grid-cols-[minmax(0,1.1fr)_minmax(0,1fr)]">
        <Card title="Metodi di checkout">
            <p v-if="!methods.length" class="text-sm text-zinc-600">Nessun metodo configurato.</p>
            <ul v-else class="divide-y divide-zinc-100">
                <li
                    v-for="method in methods"
                    :key="method.id"
                    class="flex flex-wrap items-center justify-between gap-2 py-3 text-sm"
                >
                    <div class="min-w-0">
                        <p class="font-medium">
                            <Link
                                :href="`/admin/settings/${shippingKinds.includes(method.kind) ? 'shipping' : 'payments'}/${method.id}`"
                                class="text-brand-800 hover:underline"
                                >{{ method.name }}</Link
                            > <Badge v-if="!method.active" variant="sabbia">Disattivato</Badge>
                        </p>
                        <p>
                            {{
                                method.provider_id
                                    ? `Pagamento online · ${method.provider_id === 'stripe' ? 'Stripe' : method.provider_id}`
                                    : kinds.find((kind) => kind.value === method.kind)?.label
                            }}<span v-if="method.countries?.length"> · {{ method.countries.join(', ') }}</span>
                        </p>
                    </div>
                    <div class="flex gap-2">
                        <Button v-if="canWrite()" variant="sabbia" size="sm" @click="edit(method)">Modifica</Button>
                        <Button
                            v-if="canWrite() && !method.provider_id"
                            variant="sabbia"
                            size="sm"
                            :disabled="removal.processing"
                            @click="remove(method)"
                            >Elimina</Button
                        >
                    </div>
                </li>
            </ul>
        </Card>
        <Card :title="editing ? 'Modifica metodo' : 'Nuovo metodo'">
            <form class="grid gap-3" @submit.prevent="save">
                <MethodFields
                    :model-value="form"
                    :provider="provider"
                    :payment-providers="paymentProviders"
                    :countries="countries"
                    :tax-classes="classes"
                    :order-statuses="orderStatuses"
                    :errors="form.errors"
                />
                <div class="flex flex-wrap gap-2">
                    <Button v-if="canWrite()" type="submit" :disabled="form.processing">Salva metodo</Button>
                    <Button v-if="editing" variant="sabbia" @click="edit()">Annulla</Button>
                </div>
            </form>
        </Card>
    </div>
</template>
