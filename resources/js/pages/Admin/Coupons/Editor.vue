<script setup lang="ts">
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import messagesIT from '../../../../translations/ui/adminPanel.json';

import { couponCodeError, discountError } from '../../../composables/formValidation';
import FormCheckbox from '../../../components/FormCheckbox.vue';
import { Head } from '@inertiajs/vue3';
import Badge from '../../../components/Badge.vue';
import FormActionBar from '../../../components/FormActionBar.vue';
import PageNotices from '../../../components/PageNotices.vue';
import PageHeader from '../../../components/PageHeader.vue';

import { ref, computed } from 'vue';

import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import FormInput from '../../../components/FormInput.vue';
import FormSelect from '../../../components/FormSelect.vue';

const tr = useInterfaceLanguage(messagesIT);
const props = defineProps<{
    coupon: { id: number; code: string; uses: number; usage_limit: number | null };
    form: {
        code: string;
        kind: string;
        value: string;
        currency: string;
        expires_on: string;
        usage_limit: number | null;
        active: boolean;
        revision: number | null;
    };
    currency: string;
    action: string;
    backPath: string;
    csrfToken: string;
    canWrite: boolean;
    notice?: string | null;
    issues?: Record<string, string[]>;
}>();
const title = props.coupon.id ? tr('Coupon', 'Coupon') + ' ' + props.coupon.code : tr('New coupon');
const kinds = [
    { value: 'percent', label: tr('Percent') },
    { value: 'fixed', label: tr('Fixed amount') },
];
const kind = ref(props.form.kind);
const error = (key: string) => props.issues?.[key]?.[0];
const code = ref<string>();
const amount = ref<string>();
const valueError = computed(() =>
    amount.value === undefined && kind.value === props.form.kind
        ? error('value')
        : discountError(amount.value ?? props.form.value, kind.value, tr),
);
const stale = error('revision') || error('currency');
</script>

<template>
    <Head :title="title" />
    <PageHeader :title="title" :back-href="backPath" :back-label="tr('Coupon', 'Coupon')">
        <template v-if="coupon.id" #badges>
            <Badge :variant="form.active ? 'cielo' : 'sabbia'" dot>{{
                form.active ? tr('Active') : tr('Inactive')
            }}</Badge>
        </template>
        <template #description>{{ tr('Code, discount value, validity and limit of use.') }}</template>
    </PageHeader>
    <PageNotices
        :notice="notice"
        :stale="stale"
        :reload-href="action"
        :error="
            issues
                ? tr('Controlla i campi evidenziati e riprova.', 'Check the highlighted fields and try again.')
                : null
        "
        :read-only="
            canWrite
                ? null
                : tr('Puoi consultare il coupon ma non modificarlo.', 'You can view this coupon but not edit it.')
        "
    />
    <form method="post" :action="action" class="grid gap-6">
        <Card :title="tr('Coupon Data')" :description="tr('How and when the coupon applies to the cart.')" icon="tag">
            <p v-if="coupon.id" class="text-sm text-zinc-600">
                {{ tr('Uses') }} {{ coupon.uses
                }}<span v-if="coupon.usage_limit !== null"> / {{ coupon.usage_limit }}</span>
            </p>
            <input v-if="coupon.id" type="hidden" name="_method" value="PUT" />
            <input type="hidden" name="_token" :value="csrfToken" />
            <input type="hidden" name="revision" :value="form.revision" />
            <input type="hidden" name="currency" :value="form.currency" />
            <fieldset :disabled="!canWrite || !!stale" class="grid gap-4 sm:grid-cols-2">
                <FormInput
                    id="coupon-code"
                    name="code"
                    :label="tr('Code')"
                    maxlength="40"
                    :value="code ?? form.code"
                    @input="code = ($event.target as HTMLInputElement).value"
                    :error="code === undefined ? error('code') : couponCodeError(code, tr)"
                    required
                />
                <FormSelect
                    id="coupon-kind"
                    v-model="kind"
                    name="kind"
                    :label="tr('Type of discount')"
                    :options="kinds"
                    :error="error('kind')"
                />
                <FormInput
                    id="coupon-value"
                    name="value"
                    :label="tr('Discount value')"
                    inputmode="decimal"
                    :hint="
                        tr('Percentuale o importo in', 'Percentage or amount in') +
                        ' ' +
                        currency +
                        ', ' +
                        tr('secondo il tipo selezionato.', 'depending on the selected type.')
                    "
                    :value="amount ?? form.value"
                    @input="amount = ($event.target as HTMLInputElement).value"
                    :error="valueError"
                    required
                />
                <FormInput
                    id="coupon-expiry"
                    name="expires_on"
                    :label="tr('Deadline')"
                    type="date"
                    :value="form.expires_on"
                    :error="error('expires_on')"
                    :hint="tr('The last day the coupon is valid, in the time zone of the store.')"
                />
                <FormInput
                    id="coupon-limit"
                    name="usage_limit"
                    :label="tr('Limit of use')"
                    type="number"
                    min="1"
                    max="1000000000"
                    :value="form.usage_limit ?? ''"
                    :error="error('usage_limit')"
                    :hint="tr('Leaves blank to allow unlimited use.')"
                />
                <label class="flex items-center gap-2 text-sm sm:col-span-2">
                    <FormCheckbox name="active" value="true" :checked="form.active" />
                    {{ tr('Active') }}
                </label>
            </fieldset>
        </Card>
        <FormActionBar
            v-if="canWrite"
            :message="
                stale
                    ? tr('Riapri la scheda per salvare.', 'Reopen the form to save.')
                    : tr('Salva per applicare le modifiche al coupon.', 'Save to apply the changes to the coupon.')
            "
            :cancel-href="backPath"
        >
            <Button type="submit" icon="check" :disabled="!!stale">{{ tr('Save coupon') }}</Button>
        </FormActionBar>
    </form>
</template>
