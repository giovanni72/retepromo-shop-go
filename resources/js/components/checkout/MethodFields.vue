<script setup lang="ts">
import FormCheckbox from '../FormCheckbox.vue';
import { Link } from '@inertiajs/vue3';
import { computed } from 'vue';

import FormTextarea from '../FormTextarea.vue';
import FormMultiSelect from '../FormMultiSelect.vue';
import FormSelect from '../FormSelect.vue';
import ModelInput from '../catalog/ModelInput.vue';
import { freeShippingKind, shippingKinds } from '../../types/cart';
import type { Choice } from '../../types/catalog';
import { countryOptions, methodKinds, type MethodDraft } from '../../types/checkout-methods';
import type { OrderStatus } from '../../types/orders';

import { useAdminPermissions } from '../../composables/adminPermissions';
const can = useAdminPermissions();
const props = defineProps<{
    managedPayments?: boolean;
    fixedKind?: boolean;
    provider?: string | null;
    paymentProviders: Record<string, boolean>;
    countries: string[];
    taxClasses: Choice[];
    orderStatuses: OrderStatus[];
    errors: Record<string, string | undefined>;
}>();
const form = defineModel<MethodDraft>({ required: true });
const shipping = computed(() => shippingKinds.includes(form.value.kind));
const freeShipping = computed(() => form.value.kind === freeShippingKind);
const fixedCost = computed(() => (form.value.price_mode === 'inclusive' ? 'Costo IVA inclusa' : 'Costo IVA esclusa'));
const editableKinds = computed(() =>
    props.provider ? [{ value: 'online_checkout', label: 'Pagamento online' }] : methodKinds,
);
const destinations = computed(() => countryOptions(props.countries));
const classes = computed(() => [
    { value: '', label: 'Classe predefinita' },
    ...props.taxClasses.filter((item) => item.active).map(({ id, name }) => ({ value: String(id), label: name })),
]);
</script>

<template>
    <input v-if="fixedKind" type="hidden" name="kind" :value="form.kind" />
    <FormSelect
        id="method-kind"
        name="kind"
        v-model="form.kind"
        label="Tipo"
        :options="editableKinds"
        :disabled="fixedKind || !!provider"
        :error="errors.kind"
    />
    <p v-if="provider === 'payment-paypal' && form.currency === 'RON'" class="text-sm text-red-700">
        PayPal non è disponibile per la valuta RON.
    </p>
    <p v-else-if="provider && !paymentProviders[provider]" class="text-sm text-zinc-600">
        Configura le credenziali di
        {{ provider === 'stripe' ? 'Stripe' : provider === 'payment-paypal' ? 'PayPal' : provider }} sul server per
        attivare il metodo.
    </p>
    <ModelInput
        id="method-name"
        name="name"
        v-model="form.name"
        label="Nome"
        maxlength="100"
        :error="errors.name"
        required
    />
    <ModelInput
        id="method-name-en"
        name="name_en"
        v-model="form.name_en"
        label="Nome in inglese"
        maxlength="100"
        :error="errors.name_en"
    />
    <div v-if="!shipping" class="grid gap-1">
        <FormSelect
            id="method-initial-status"
            name="initial_status_id"
            label="Stato iniziale dell’ordine"
            :model-value="String(form.initial_status_id ?? '')"
            :options="[
                {
                    value: '',
                    label:
                        'Automatico · ' +
                        (orderStatuses.find((s) => s.is_default)?.name_it ||
                            orderStatuses.find(
                                (s) => s.role === (form.kind === 'cash_on_delivery' ? 'preparing' : 'awaiting'),
                            )?.name_it ||
                            'Stato predefinito'),
                },
                ...orderStatuses.map((status) => ({ value: String(status.id), label: status.name_it })),
            ]"
            :error="errors.initial_status_id"
            @update:model-value="form.initial_status_id = Number($event) || null"
        />
        <Link
            v-if="can('statuses.read')"
            href="/admin/settings/order-statuses"
            class="w-fit text-sm font-medium text-brand-800 hover:underline"
        >
            Gestisci stati ordine
        </Link>
    </div>
    <fieldset v-if="form.kind === 'bank_transfer'" class="grid gap-3">
        <legend class="pb-2 text-sm font-semibold">Coordinate per il bonifico</legend>
        <p class="text-sm text-zinc-600">Per attivare il bonifico, inserisci il beneficiario e un IBAN valido.</p>
        <ModelInput
            id="method-bank-beneficiary"
            name="bank_beneficiary"
            v-model="form.bank_beneficiary"
            label="Beneficiario"
            maxlength="160"
            :error="errors.bank_beneficiary"
        />
        <ModelInput
            id="method-bank-iban"
            name="bank_iban"
            v-model="form.bank_iban"
            label="IBAN"
            maxlength="44"
            :error="errors.bank_iban"
        />
        <ModelInput
            id="method-bank-bic"
            name="bank_bic"
            v-model="form.bank_bic"
            label="BIC/SWIFT"
            maxlength="14"
            hint="Inseriscilo per i bonifici internazionali."
            :error="errors.bank_bic"
        />
    </fieldset>
    <FormTextarea
        id="method-instructions"
        label="Istruzioni"
        :error="errors.instructions"
        name="instructions"
        v-model="form.instructions"
        rows="3"
        maxlength="2000"
    />
    <FormTextarea
        id="method-instructions-en"
        label="Istruzioni in inglese"
        :error="errors.instructions_en"
        name="instructions_en"
        v-model="form.instructions_en"
        rows="3"
        maxlength="2000"
    />
    <div class="grid gap-3 sm:grid-cols-2">
        <template v-if="provider === 'payment-paypal'">
            <input type="hidden" name="fee_kind" value="fixed" /><input type="hidden" name="fee" value="0" /><input
                type="hidden"
                name="threshold"
                value="0"
            />
            <p class="text-sm sm:col-span-2">PayPal non applica maggiorazioni al cliente in questo negozio.</p>
        </template>
        <template v-else-if="freeShipping">
            <input type="hidden" name="fee_kind" value="fixed" />
            <input type="hidden" name="fee" value="0" />
            <input type="hidden" name="threshold" value="0" />
            <p class="rounded-md bg-sabbia-200/30 p-3 text-sm text-zinc-700 sm:col-span-2">
                La spedizione è gratuita per i paesi serviti, a qualsiasi importo d’ordine.
            </p>
        </template>
        <template v-else>
            <FormSelect
                id="method-fee-kind"
                name="fee_kind"
                v-model="form.fee_kind"
                label="Calcolo del costo"
                :options="[
                    { value: 'fixed', label: 'Importo fisso' },
                    { value: 'percent', label: 'Percentuale' },
                ]"
            />
            <ModelInput
                id="method-fee"
                name="fee"
                v-model="form.fee"
                :label="
                    fixedKind
                        ? 'Costo o percentuale'
                        : form.fee_kind === 'percent'
                          ? 'Percentuale (%)'
                          : `${fixedCost} (${form.currency})`
                "
                :hint="
                    fixedKind
                        ? `${fixedCost} in ${form.currency} per un importo fisso. Per una percentuale, inserisci solo il numero.`
                        : undefined
                "
                :error="errors.fee || errors.currency"
                inputmode="decimal"
                required
            />
            <ModelInput
                id="method-threshold"
                name="threshold"
                v-model="form.threshold"
                :label="
                    shipping
                        ? `Consegna gratuita da (${form.currency})`
                        : `Minimo con consegna IVA inclusa (${form.currency})`
                "
                :error="errors.threshold"
                inputmode="decimal"
                required
            />
            <FormSelect
                id="method-class"
                name="tax_class_id"
                label="Classe IVA"
                :model-value="String(form.tax_class_id ?? '')"
                :options="classes"
                :error="errors.tax_class_id"
                @update:model-value="form.tax_class_id = Number($event) || null"
            />
        </template>
        <ModelInput
            v-if="shipping"
            id="method-days"
            name="delivery_days"
            v-model="form.delivery_days"
            label="Giorni di consegna"
            type="number"
            min="0"
            max="365"
            :error="errors.delivery_days"
        />
        <ModelInput
            id="method-sort"
            name="sort_order"
            v-model="form.sort_order"
            label="Ordinamento"
            type="number"
            min="0"
            max="999999"
            :error="errors.sort_order"
        />
    </div>
    <FormMultiSelect
        id="method-destinations"
        label="Paesi serviti"
        :hint="
            shipping ? 'Seleziona almeno un paese per attivare il metodo.' : 'Lascia vuoto per tutti i paesi serviti.'
        "
        :error="errors.countries"
        v-model="form.countries"
        :options="destinations"
        name="countries[]"
        size="5"
    />
    <div class="grid gap-1">
        <template v-if="managedPayments && provider">
            <input type="hidden" name="active" :value="String(form.active)" />
            <p class="text-sm">
                {{ form.active ? 'Attivo' : 'Disattivato' }} · Il proprietario può cambiare lo stato in
                <Link class="underline" href="/admin/settings/payments">Pagamenti</Link>.
            </p>
        </template>
        <label v-else class="flex items-center gap-2 text-sm">
            <FormCheckbox
                v-model="form.active"
                name="active"
                value="true"
                :aria-describedby="errors.active ? 'method-active-error' : undefined"
                :aria-invalid="errors.active ? true : undefined"
            />
            Attivo
        </label>
        <p v-if="errors.active" id="method-active-error" class="text-sm text-red-700">{{ errors.active }}</p>
    </div>
</template>
