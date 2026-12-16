<script setup lang="ts">
import FormCheckbox from '../../../components/FormCheckbox.vue';
import { Head, Link, setLayoutProps } from '@inertiajs/vue3';
import { computed, reactive } from 'vue';

import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import MethodFields from '../../../components/checkout/MethodFields.vue';
import type { Choice } from '../../../types/catalog';
import {
    methodKinds,
    methodSnapshot,
    type CheckoutMethod,
    type MethodDraft,
    type MethodRevisions,
    type MethodSettings,
} from '../../../types/checkout-methods';
import type { OrderStatus } from '../../../types/orders';

const props = defineProps<{
    family: 'shipping' | 'payments';
    path: string;
    editorPath: string;
    method: CheckoutMethod;
    draft: Partial<MethodDraft> | null;
    classes: Choice[];
    countries: string[];
    settings: MethodSettings;
    methodRevisions: MethodRevisions;
    orderStatuses: OrderStatus[];
    providerAvailability: Record<string, boolean>;
    csrfToken: string;
    canWrite: boolean;
    issues: Record<string, string[]> | null;
    notice: string | null;
}>();
const title = props.method.name || methodKinds.find((kind) => kind.value === props.method.kind)?.label || 'Metodo';
setLayoutProps({ title });
const form = reactive<MethodDraft>({
    ...methodSnapshot(props.settings, props.methodRevisions, props.method),
    ...props.draft,
    kind: props.method.kind,
    name_en: props.draft ? (props.draft.name_en ?? '') : props.method.name_en,
    instructions_en: props.draft ? (props.draft.instructions_en ?? '') : props.method.instructions_en,
    bank_beneficiary: props.draft ? (props.draft.bank_beneficiary ?? '') : props.method.bank_beneficiary,
    bank_iban: props.draft ? (props.draft.bank_iban ?? '') : props.method.bank_iban,
    bank_bic: props.draft ? (props.draft.bank_bic ?? '') : props.method.bank_bic,
    countries: props.draft ? (props.draft.countries ?? []) : [...(props.method.countries ?? [])],
});
const errors = computed(() =>
    Object.fromEntries(Object.entries(props.issues ?? {}).map(([key, messages]) => [key, messages[0]])),
);
const stale = computed(() => errors.value.method_revision || errors.value.currency);
</script>

<template>
    <Head :title="title" />
    <Link :href="path" class="w-fit text-sm font-semibold text-brand-800 hover:underline">
        {{ family === 'shipping' ? 'Torna alle spedizioni' : 'Torna ai pagamenti' }}
    </Link>
    <p
        v-if="notice"
        role="status"
        class="rounded-lg border border-emerald-200 bg-emerald-50 px-4 py-3 text-emerald-900"
    >
        {{ notice }}
    </p>
    <div
        v-if="stale"
        role="alert"
        class="grid gap-2 rounded-lg border border-red-200 bg-red-50 p-3 text-sm text-red-900"
    >
        <p>{{ stale }}</p>
        <a :href="editorPath" class="w-fit font-semibold underline">Riapri il metodo</a>
    </div>
    <p
        v-else-if="issues && Object.keys(issues).some((field) => field !== 'confirm')"
        role="alert"
        class="text-sm text-red-700"
    >
        Controlla i campi evidenziati e riprova.
    </p>
    <div class="grid grid-cols-1 gap-6">
        <Card :title="title">
            <form method="post" :action="editorPath" class="grid gap-4">
                <input v-if="method.id" type="hidden" name="_method" value="PUT" />
                <input type="hidden" name="_token" :value="csrfToken" />
                <input type="hidden" name="shipping_revision" :value="form.shipping_revision" />
                <input type="hidden" name="payment_revision" :value="form.payment_revision" />
                <input type="hidden" name="currency" :value="form.currency" />
                <input type="hidden" name="price_mode" :value="form.price_mode" />
                <fieldset :disabled="!canWrite || !!stale" class="grid gap-4">
                    <MethodFields
                        :model-value="form"
                        fixed-kind
                        :provider="method.provider_id"
                        :payment-providers="providerAvailability"
                        :countries="countries"
                        :tax-classes="classes"
                        :order-statuses="orderStatuses"
                        :errors="errors"
                    />
                </fieldset>
                <Button v-if="canWrite" class="justify-self-start" type="submit" :disabled="!!stale"
                    >Salva metodo</Button
                >
            </form>
        </Card>
        <Card v-if="method.id && !method.provider_id && canWrite" title="Eliminazione">
            <form method="post" :action="editorPath" class="grid gap-3">
                <input type="hidden" name="_method" value="DELETE" />
                <input type="hidden" name="_token" :value="csrfToken" />
                <input type="hidden" name="shipping_revision" :value="form.shipping_revision" />
                <input type="hidden" name="payment_revision" :value="form.payment_revision" />
                <label class="flex items-center gap-2 text-sm">
                    <FormCheckbox name="confirm" value="true" required /> Confermo l’eliminazione del metodo
                </label>
                <p v-if="errors.confirm" role="alert" class="text-sm text-red-700">{{ errors.confirm }}</p>
                <Button class="justify-self-start" type="submit" variant="sabbia" :disabled="!!stale"
                    >Elimina metodo</Button
                >
            </form>
        </Card>
    </div>
</template>
