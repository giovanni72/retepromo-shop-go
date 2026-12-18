<script setup lang="ts">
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
    <PageHeader :title="title" :back-href="backPath" back-label="Coupon">
        <template v-if="coupon.id" #badges>
            <Badge :variant="form.active ? 'cielo' : 'sabbia'" dot>{{ form.active ? 'Attivo' : 'Disattivato' }}</Badge>
        </template>
        <template #description>Codice, valore dello sconto, validità e limite di utilizzi.</template>
    </PageHeader>
    <PageNotices
        :notice="notice"
        :stale="stale"
        :reload-href="action"
        :error="issues ? 'Controlla i campi evidenziati e riprova.' : null"
        :read-only="canWrite ? null : 'Puoi consultare il coupon ma non modificarlo.'"
    />
    <form method="post" :action="action" class="grid gap-6">
        <Card title="Dati del coupon" description="Come e quando il coupon si applica al carrello." icon="tag">
            <p v-if="coupon.id" class="text-sm text-zinc-600">
                Utilizzi {{ coupon.uses }}<span v-if="coupon.usage_limit !== null"> / {{ coupon.usage_limit }}</span>
            </p>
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
        </Card>
        <FormActionBar
            v-if="canWrite"
            :message="stale ? 'Riapri la scheda per salvare.' : 'Salva per applicare le modifiche al coupon.'"
            :cancel-href="backPath"
        >
            <Button type="submit" icon="check" :disabled="!!stale">Salva coupon</Button>
        </FormActionBar>
    </form>
</template>
