<script setup lang="ts">
import { useForm } from '@inertiajs/vue3';
import { useAdminLanguage } from '../composables/adminLanguage';
import Card from './Card.vue';

export type PriceRule = { scope: string; target: string; method: string; steps: { minimum: number; amount: string }[] };
type Tier = { minimum: number; cents: number };
export type Proposal = {
    blocked: boolean;
    product_id: number;
    variant_id: number;
    state: string;
    signature: string;
    tiers: Tier[];
    proposed: Tier[];
    rule_scope: string;
};
const props = defineProps<{
    supplier: string;
    version: number;
    rules: PriceRule[];
    automatic: boolean;
    proposals: Proposal[];
}>();
const { t } = useAdminLanguage();
const url = '/admin/catalog/suppliers/prices';
const form = useForm({
    supplier: props.supplier,
    version: props.version,
    automatic: props.automatic,
    prices: props.rules.map((r) => ({ ...r, steps: r.steps.map((s) => ({ ...s })) })),
    confirm: false,
});
const approval = useForm({
    supplier: props.supplier,
    product: 0,
    variant: 0,
    signature: '',
    below: false,
    confirm: false,
});
const scopes: Record<string, string> = {
    store: t('Negozio', 'Store'),
    supplier: t('Fornitore', 'Supplier'),
    brand: t('Marchio', 'Brand'),
    category: t('Categoria', 'Category'),
    product: t('Prodotto', 'Product'),
    variant: t('Variante', 'Variant'),
    manual: t('Variante manuale', 'Manual variant'),
};
const states: Record<string, string> = {
    applied: t('Applicato', 'Applied'),
    manual: t('Manuale', 'Manual'),
    pending: t('In attesa', 'Pending'),
    review: t('Da approvare', 'Review'),
    below: t('Sottocosto', 'Below cost'),
};
function changeScope(rule: PriceRule) {
    rule.target = rule.scope === 'supplier' ? props.supplier : '';
    if (rule.scope === 'manual') rule.method = 'fixed';
}
function save() {
    if (
        !window.confirm(
            t(
                'Salvare tutte le regole del negozio e ricalcolare alla prossima sincronizzazione?',
                'Save all store rules and recalculate at the next sync?',
            ),
        )
    )
        return;
    form.confirm = true;
    form.put(url, { preserveState: 'errors', preserveScroll: true });
}
function approve(p: Proposal) {
    const below = p.state === 'below';
    if (
        !window.confirm(
            below
                ? t(
                      'Confermi la vendita sottocosto per questi scaglioni?',
                      'Allow selling below cost for this schedule?',
                  )
                : t('Applicare questi prezzi?', 'Apply these prices?'),
        )
    )
        return;
    Object.assign(approval, {
        product: p.product_id,
        variant: p.variant_id,
        signature: p.signature,
        below,
        confirm: true,
    });
    approval.post(url, { preserveState: 'errors', preserveScroll: true });
}
function tiers(rows: Tier[]) {
    return rows.map((r) => r.minimum + '+ · ' + (r.cents / 100).toFixed(2)).join(' / ') || '—';
}
</script>
<template>
    <Card :title="t('Prezzi di vendita', 'Selling prices')">
        <details class="text-sm">
            <summary class="cursor-pointer font-semibold">
                {{ t('Regole del negozio e anteprime', 'Store rules and previews') }} · {{ proposals.length }}
            </summary>
            <form class="my-4 grid gap-4" @submit.prevent="save">
                <p>
                    {{
                        t(
                            'Usa importi netti e ID locali. La regola più specifica sostituisce le precedenti, dal negozio alla variante manuale.',
                            'Use net amounts and local IDs. The most specific rule wins, from store to manual variant.',
                        )
                    }}
                </p>
                <fieldset
                    v-for="(rule, i) in form.prices"
                    :key="i"
                    class="grid gap-3 rounded-lg border border-zinc-200 p-3"
                >
                    <div class="flex flex-wrap items-end gap-3">
                        <label class="grid"
                            >{{ t('Ambito', 'Scope')
                            }}<select v-model="rule.scope" @change="changeScope(rule)">
                                <option v-for="(label, key) in scopes" :key="key" :value="key">{{ label }}</option>
                            </select></label
                        >
                        <label v-if="rule.scope !== 'store'" class="grid"
                            >{{ rule.scope === 'supplier' ? t('Codice', 'Code') : 'ID'
                            }}<input v-model.trim="rule.target" required maxlength="96"
                        /></label>
                        <label class="grid"
                            >{{ t('Calcolo', 'Calculation')
                            }}<select v-model="rule.method" :disabled="rule.scope === 'manual'">
                                <option value="markup">{{ t('Ricarico sul costo %', 'Cost markup %') }}</option>
                                <option value="discount">{{ t('Sconto sul listino %', 'List discount %') }}</option>
                                <option value="fixed">{{ t('Prezzo fisso', 'Fixed price') }}</option>
                            </select></label
                        >
                        <button type="button" class="text-red-700" @click="form.prices.splice(i, 1)">
                            {{ t('Rimuovi regola', 'Remove rule') }}
                        </button>
                    </div>
                    <div v-for="(step, j) in rule.steps" :key="j" class="flex flex-wrap items-end gap-3">
                        <label class="grid"
                            >{{ t('Da quantità', 'From quantity')
                            }}<input
                                v-model.number="step.minimum"
                                required
                                type="number"
                                :disabled="!j"
                                min="1"
                                max="999999"
                        /></label>
                        <label class="grid"
                            >{{ rule.method === 'fixed' ? t('Importo', 'Amount') : '%'
                            }}<input
                                v-model.trim="step.amount"
                                required
                                inputmode="decimal"
                                @change="step.amount = step.amount.replace(',', '.')"
                        /></label>
                        <button v-if="j" type="button" @click="rule.steps.splice(j, 1)">
                            {{ t('Rimuovi', 'Remove') }}
                        </button>
                    </div>
                    <button
                        type="button"
                        class="justify-self-start text-brand-800"
                        @click="rule.steps.push({ minimum: (rule.steps.at(-1)?.minimum ?? 0) + 1, amount: '' })"
                    >
                        + {{ t('Scaglione', 'Tier') }}
                    </button>
                </fieldset>
                <button
                    type="button"
                    class="justify-self-start font-semibold text-brand-800"
                    @click="
                        form.prices.push({
                            scope: 'supplier',
                            target: supplier,
                            method: 'markup',
                            steps: [{ minimum: 1, amount: '' }],
                        })
                    "
                >
                    + {{ t('Aggiungi regola', 'Add rule') }}
                </button>
                <label
                    ><input v-model="form.automatic" type="checkbox" />
                    {{ t('Applica in automatico, salvo sottocosto', 'Apply automatically except below cost') }} ·
                    {{ supplier }}</label
                >
                <button
                    class="justify-self-start rounded-lg bg-brand-800 px-4 py-2 text-white"
                    :disabled="form.processing"
                >
                    {{ t('Salva regole', 'Save rules') }}
                </button>
            </form>
            <p v-for="message in { ...form.errors, ...approval.errors }" :key="String(message)" class="text-red-700">
                {{ message }}
            </p>
            <div v-if="proposals.length" class="overflow-x-auto">
                <table class="w-full text-left">
                    <thead>
                        <tr>
                            <th>{{ t('Prodotto / variante', 'Product / variant') }}</th>
                            <th>{{ t('Attuale', 'Current') }}</th>
                            <th>{{ t('Proposta', 'Proposal') }}</th>
                            <th>{{ t('Stato', 'Status') }}</th>
                        </tr>
                    </thead>
                    <tbody>
                        <tr
                            v-for="p in proposals"
                            :key="p.product_id + '-' + p.variant_id"
                            class="border-t border-zinc-200"
                        >
                            <td class="py-3">{{ p.product_id }} / {{ p.variant_id || '—' }}</td>
                            <td>{{ tiers(p.tiers) }}</td>
                            <td>{{ tiers(p.proposed) }} {{ scopes[p.rule_scope] }}</td>
                            <td>
                                {{ states[p.state] }}
                                <strong v-if="p.blocked" class="text-red-700">{{
                                    t('Pubblicazione sospesa', 'Publication paused')
                                }}</strong>
                                <button
                                    v-if="['below', 'review'].includes(p.state)"
                                    :disabled="approval.processing || form.isDirty"
                                    class="font-semibold text-brand-800 disabled:opacity-50"
                                    @click="approve(p)"
                                >
                                    {{ t('Approva', 'Approve') }}
                                </button>
                            </td>
                        </tr>
                    </tbody>
                </table>
            </div>
        </details></Card
    >
</template>
