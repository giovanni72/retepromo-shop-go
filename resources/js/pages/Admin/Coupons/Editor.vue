<script setup lang="ts">
import { couponCodeError, discountError } from '../../../composables/formValidation';
import FormCheckbox from '../../../components/FormCheckbox.vue';
import { Head, Link } from '@inertiajs/vue3';
import { ref, computed } from 'vue';

import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import FormInput from '../../../components/FormInput.vue';
import FormSelect from '../../../components/FormSelect.vue';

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
defineOptions({ layout: { title: 'Coupon' } });
const title = props.coupon.id ? 'Coupon ' + props.coupon.code : 'Nuovo coupon';
const kinds = [
    { value: 'percent', label: 'Percentuale' },
    { value: 'fixed', label: 'Importo fisso' },
];
const kind = ref(props.form.kind);
const error = (key: string) => props.issues?.[key]?.[0];
const code = ref<string>();
const amount = ref<string>();
const valueError = computed(() =>
    amount.value === undefined && kind.value === props.form.kind
        ? error('value')
        : discountError(amount.value ?? props.form.value, kind.value),
);
const stale = error('revision') || error('currency');
</script>

<template>
    <Head :title="title" />
    <Link :href="backPath" class="w-fit text-sm font-semibold text-brand-800 hover:underline">Torna ai coupon</Link>
    <p v-if="notice" role="status" class="rounded-lg border border-emerald-200 bg-emerald-50 p-3 text-emerald-900">
        {{ notice }}
    </p>
    <div
        v-if="stale"
        role="alert"
        class="grid gap-2 rounded-lg border border-red-200 bg-red-50 p-3 text-sm text-red-900"
    >
        <p>{{ stale }}</p>
        <Link :href="action" class="w-fit font-semibold underline">Riapri la scheda</Link>
    </div>
    <p v-else-if="issues" role="alert" class="text-sm text-red-700">Controlla i campi evidenziati e riprova.</p>
    <Card :title="title">
        <p v-if="coupon.id" class="text-sm text-zinc-600">
            Utilizzi {{ coupon.uses }}<span v-if="coupon.usage_limit !== null"> / {{ coupon.usage_limit }}</span>
        </p>
        <form method="post" :action="action" class="grid gap-4">
            <input v-if="coupon.id" type="hidden" name="_method" value="PUT" />
            <input type="hidden" name="_token" :value="csrfToken" />
            <input type="hidden" name="revision" :value="form.revision" />
            <input type="hidden" name="currency" :value="form.currency" />
            <fieldset :disabled="!canWrite || !!stale" class="grid gap-4 sm:grid-cols-2">
                <FormInput
                    id="coupon-code"
                    name="code"
                    label="Codice"
                    maxlength="40"
                    :value="code ?? form.code"
                    @input="code = ($event.target as HTMLInputElement).value"
                    :error="code === undefined ? error('code') : couponCodeError(code)"
                    required
                />
                <FormSelect
                    id="coupon-kind"
                    v-model="kind"
                    name="kind"
                    label="Tipo di sconto"
                    :options="kinds"
                    :error="error('kind')"
                />
                <FormInput
                    id="coupon-value"
                    name="value"
                    label="Valore dello sconto"
                    inputmode="decimal"
                    :hint="'Percentuale o importo in ' + currency + ', secondo il tipo selezionato.'"
                    :value="amount ?? form.value"
                    @input="amount = ($event.target as HTMLInputElement).value"
                    :error="valueError"
                    required
                />
                <FormInput
                    id="coupon-expiry"
                    name="expires_on"
                    label="Scadenza"
                    type="date"
                    :value="form.expires_on"
                    :error="error('expires_on')"
                    hint="L’ultimo giorno in cui il coupon è valido, nel fuso orario del negozio."
                />
                <FormInput
                    id="coupon-limit"
                    name="usage_limit"
                    label="Limite di utilizzi"
                    type="number"
                    min="1"
                    max="1000000000"
                    :value="form.usage_limit ?? ''"
                    :error="error('usage_limit')"
                    hint="Lascia vuoto per consentire utilizzi illimitati."
                />
                <label class="flex items-center gap-2 text-sm sm:col-span-2">
                    <FormCheckbox name="active" value="true" :checked="form.active" />
                    Attivo
                </label>
            </fieldset>
            <Button v-if="canWrite" type="submit" class="w-fit" :disabled="!!stale">Salva coupon</Button>
        </form>
    </Card>
</template>
