<script setup lang="ts">
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import messagesIT from '../../../../translations/ui/adminPanel.json';

import Alert from '../../../components/Alert.vue';
import FormCheckbox from '../../../components/FormCheckbox.vue';
import { Head } from '@inertiajs/vue3';
import PageNotices from '../../../components/PageNotices.vue';
import PageHeader from '../../../components/PageHeader.vue';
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

const tr = useInterfaceLanguage(messagesIT);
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
    managedPayments?: boolean;
    canWrite: boolean;
    issues: Record<string, string[]> | null;
    notice: string | null;
}>();
const title =
    props.method.name || methodKinds.find((kind) => kind.value === props.method.kind)?.label || tr('Metodo', 'Method');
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
    <PageHeader
        :title="title"
        :back-href="path"
        :back-label="family === 'shipping' ? tr('Spedizioni', 'Shipping methods') : tr('Pagamenti', 'Payments')"
    />
    <PageNotices
        :notice="notice"
        :stale="stale"
        :reload-href="editorPath"
        :reload-label="tr('Riapri il metodo', 'Reopen the method')"
        :error="
            issues && Object.keys(issues).some((field) => field !== 'confirm')
                ? tr('Controlla i campi evidenziati e riprova.', 'Check the highlighted fields and try again.')
                : null
        "
    />
    <div class="grid grid-cols-1 gap-6">
        <Card :title="title" icon="card">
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
                        :managed-payments="managedPayments"
                        :provider="method.provider_id"
                        :payment-providers="providerAvailability"
                        :countries="countries"
                        :tax-classes="classes"
                        :order-statuses="orderStatuses"
                        :errors="errors"
                    />
                </fieldset>
                <Button v-if="canWrite" class="justify-self-start" type="submit" :disabled="!!stale">{{
                    tr('Save method')
                }}</Button>
            </form>
        </Card>
        <Card v-if="method.id && !method.provider_id && canWrite" :title="tr('Removal')" icon="trash" tone="danger">
            <form method="post" :action="editorPath" class="grid gap-3">
                <input type="hidden" name="_method" value="DELETE" />
                <input type="hidden" name="_token" :value="csrfToken" />
                <input type="hidden" name="shipping_revision" :value="form.shipping_revision" />
                <input type="hidden" name="payment_revision" :value="form.payment_revision" />
                <label class="flex items-center gap-2 text-sm">
                    <FormCheckbox name="confirm" value="true" required />
                    {{ tr('I confirm the elimination of the method') }}
                </label>
                <Alert v-if="errors.confirm" tone="error">{{ errors.confirm }}</Alert>
                <Button class="justify-self-start" type="submit" variant="danger" :disabled="!!stale">{{
                    tr('Delete method')
                }}</Button>
            </form>
        </Card>
    </div>
</template>
