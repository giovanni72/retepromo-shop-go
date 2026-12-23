<script setup lang="ts">
import { useRegionalFormat } from '../../composables/regionalFormat';
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';

import { computed, ref, watch } from 'vue';
import { router, usePage } from '@inertiajs/vue3';
import { jsonRequest } from '../../types/requests';
import { type Period, type Subscription, type Offer, type PublishedPlan, type Limit } from '../../types/subscription';
import PlanPrice from './PlanPrice.vue';
import Alert from '../Alert.vue';
import Button from '../Button.vue';
import FormSwitch from '../FormSwitch.vue';
import type { ContractStore as Store } from '../../composables/shopProvisioning';
const formats = useRegionalFormat();

const tr = useInterfaceLanguage(messagesIT);
const props = defineProps<{ store?: Store; starts?: string; available?: string[] }>();
const active = defineModel<boolean>({ default: false });
const page = usePage();
const context = computed(
    () =>
        page.props as unknown as {
            subscriptions?: PublishedPlan[];
            customTerms?: PublishedPlan['current']['terms'];
            labels: Record<string, string>;
            defaultPlan?: number;
            today: string;
        },
);
const plans = computed(() => {
    const all = [...(context.value.subscriptions ?? [])];
    if (context.value.customTerms)
        all.push({ id: -1, code: 'manuale', published: 0, current: { terms: context.value.customTerms } });
    return all;
});
const conflict = ref('');
function refresh() {
    router.reload({
        only: ['subscriptions', 'defaultPlan', 'today'],
        onSuccess: () => {
            const updated = plans.value.find((p) => p.id === plan.value?.id);
            if (!updated) {
                conflict.value = tr('Piano archiviato. Scegli un altro piano.', 'Plan archived. Choose another plan.');
                return;
            }
            if (updated.published !== plan.value?.published) {
                target.value = updated.id;
                conflict.value =
                    tr('Nuova revisione', 'New revision') +
                    ' ' +
                    updated.published +
                    '. Confronta le condizioni prima di continuare.';
            } else if (offer.value) offer.value = copy(offer.value);
        },
    });
}

const plan = ref<PublishedPlan>();
const terms = computed(() => plan.value!.current.terms);
const offer = ref<Offer>();
const s = computed(() => offer.value!.selection);
const rate = computed(() => terms.value.rates[s.value.period]!);
const preview = ref<Subscription>();
const error = ref('');
const target = ref<number>();
const periodPrices: Partial<
    Record<Period, Pick<Offer['selection'], 'baseCents' | 'totalCents' | 'modulePrices' | 'packPrices'>>
> = {};
const limitNames: Record<string, string> = {
    products: tr('Prodotti', 'Products'),
    admins: tr('Amministratori', 'Administrators'),
    mediaMiB: tr('Spazio privato (MiB)', 'Private storage (MiB)'),
};
const unlimited: Limit = { value: null, blocking: false, warningPercent: 90 };
const copy = <T>(v: T): T => JSON.parse(JSON.stringify(v));
const priceMode = ref('plan');
const included = (id: string) => s.value.modules[id] ?? terms.value.modules?.[id]?.mode === 'included';
const modulePrice = (id: string) => terms.value.modules?.[id]?.prices?.[s.value.period] ?? 0;
const unavailable = computed(() =>
    Object.keys(context.value.labels).filter((id) => included(id) && props.available && !props.available.includes(id)),
);
const additions = computed(() =>
    Object.keys(context.value.labels).filter((id) => included(id) && !props.store?.modules.includes(id)),
);
const removals = computed(() => (offer.value && props.store ? props.store.modules.filter((id) => !included(id)) : []));
const confirmedRemoval = ref(false);
watch(
    () => [plan.value?.id, removals.value.join(',')].join('|'),
    () => {
        confirmedRemoval.value = false;
    },
);
function select(id: number, keep = false) {
    const next = plans.value.find((p) => p.id === id);
    const old = offer.value;
    const previous = plan.value?.current.terms;
    conflict.value = '';
    plan.value = next;
    target.value = undefined;
    active.value = !!next;
    error.value = '';
    delete periodPrices.monthly;
    delete periodPrices.annual;
    priceMode.value = 'plan';
    if (!next) {
        offer.value = undefined;
        return;
    }
    const t = next.current.terms;
    const period =
        keep && old && t.rates[old.selection.period] ? old.selection.period : t.rates.monthly ? 'monthly' : 'annual';
    const changes = keep && old ? old.selection : undefined;
    const samePeriod = changes?.period === period;
    offer.value = {
        planId: Math.max(0, id),
        revision: next.published,
        trialDays: keep && old && old.trialDays !== previous?.trialDays ? old.trialDays : t.trialDays,
        reason: keep && old ? old.reason : '',
        support: keep && old && old.support !== previous?.support ? old.support : t.support,
        ends: samePeriod && old ? old.ends : '',
        selection: {
            period,
            starts: props.starts ?? changes?.starts ?? context.value.today,
            features: changes?.features ?? {},
            modules: changes?.modules ?? {},
            limits: changes?.limits ?? {},
            packs: changes?.packs ?? {},
            modulePrices: samePeriod ? changes.modulePrices : {},
            packPrices: samePeriod ? changes.packPrices : {},
            baseCents: samePeriod ? changes.baseCents : undefined,
            totalCents: samePeriod ? changes.totalCents : undefined,
        },
    };
    for (const key of Object.keys(s.value.packs))
        if (!t.packs?.[key]) {
            delete s.value.packs[key];
            delete s.value.packPrices[key];
            conflict.value += tr('Pacchetto incompatibile rimosso:', 'Incompatible package removed:') + ' ' + key + ' ';
        }
    for (const id of Object.keys(s.value.modulePrices)) if (!included(id)) delete s.value.modulePrices[id];
    for (const id of Object.keys(s.value.modules))
        if (included(id) && (!t.modules?.[id] || t.modules[id].mode === 'excluded')) s.value.modulePrices[id] ??= 0;
    if (t.rates[period]?.mode === 'quote' && s.value.baseCents == null && s.value.totalCents == null)
        s.value.totalCents = 0;
    priceMode.value = s.value.totalCents != null ? 'total' : s.value.baseCents != null ? 'base' : 'plan';
}
function reuseAgreement() {
    const sub = props.store?.contract.subscription;
    if (!sub) return;
    const old = copy(sub.offer);
    const id = old.planId || -1;
    const next = plans.value.find((p) => p.id === id);
    if (!next) return;
    old.ends = '';
    old.trialDays = 0;
    old.selection.starts = props.starts ?? context.value.today;
    for (const field of ['features', 'modules', 'modulePrices', 'packs', 'packPrices', 'limits'] as const)
        old.selection[field] ??= {};
    // Previous agreements can contain overrides for a retired shop module.
    delete old.selection.features.koalaImport;
    for (const id of Object.keys(old.selection.modules)) {
        if (!(id in context.value.labels)) {
            delete old.selection.modules[id];
            delete old.selection.modulePrices[id];
        }
    }
    plan.value = { ...next, current: { terms: sub.terms }, published: old.revision };
    offer.value = old;
    select(id, true);
    if (old.revision !== next.published)
        conflict.value =
            'Le eccezioni sono applicate alla revisione corrente. Verifica canone e moduli prima di confermare.';
}
function choose(id: number) {
    if (plan.value && id !== plan.value.id) {
        target.value = id;
        return;
    }
    select(id);
}
if (!props.store && context.value.defaultPlan) select(context.value.defaultPlan);
function period(k: Period) {
    const x = s.value;
    periodPrices[x.period] = {
        baseCents: x.baseCents,
        totalCents: x.totalCents,
        modulePrices: x.modulePrices,
        packPrices: x.packPrices,
    };
    x.period = k;
    offer.value!.ends = '';
    x.baseCents = periodPrices[k]?.baseCents;
    x.totalCents = periodPrices[k]?.totalCents;
    x.modulePrices = periodPrices[k]?.modulePrices ?? {};
    x.packPrices = periodPrices[k]?.packPrices ?? {};
    for (const id of Object.keys(x.modulePrices)) if (!included(id)) delete x.modulePrices[id];
    for (const id of Object.keys(x.packPrices)) if (!x.packs[id]) delete x.packPrices[id];
    for (const id of Object.keys(x.modules))
        if (included(id) && (!terms.value.modules?.[id] || terms.value.modules[id].mode === 'excluded'))
            x.modulePrices[id] ??= 0;
    if (rate.value.mode === 'quote' && x.baseCents == null && x.totalCents == null) x.totalCents = 0;
    priceMode.value = x.totalCents != null ? 'total' : x.baseCents != null ? 'base' : 'plan';
}
function toggle(id: string, on: boolean) {
    s.value.modules[id] = on;
    if (!on) delete s.value.modulePrices[id];
    else if (!terms.value.modules?.[id] || terms.value.modules[id].mode === 'excluded') s.value.modulePrices[id] = 0;
}
function resetModule(id: string) {
    delete s.value.modules[id];
    delete s.value.modulePrices[id];
}
function pack(id: string, n: number) {
    if (n > 0) s.value.packs[id] = n;
    else {
        delete s.value.packs[id];
        delete s.value.packPrices[id];
    }
}
function pricing(mode: string) {
    const calculated = preview.value?.quote.totalCents;
    priceMode.value = mode;
    delete s.value.baseCents;
    delete s.value.totalCents;
    if (mode === 'base') s.value.baseCents = rate.value.cents;
    if (mode === 'total') s.value.totalCents = calculated ?? rate.value.cents;
}
watch(
    () => props.starts,
    (v) => {
        if (offer.value) {
            s.value.starts = v ?? context.value.today;
            offer.value.ends = '';
        }
    },
);
watch(
    offer,
    (_v, _old, cleanup) => {
        preview.value = undefined;
        if (!offer.value) return;
        const controller = new AbortController();
        const timer = setTimeout(async () => {
            try {
                const result = await jsonRequest<Subscription>(
                    '/admin/shops/offer',
                    'post',
                    offer.value,
                    controller.signal,
                );
                if (!controller.signal.aborted) {
                    preview.value = result;
                    error.value = '';
                }
            } catch (e) {
                if (!controller.signal.aborted) error.value = (e as Error).message;
            }
        }, 250);
        cleanup(() => {
            clearTimeout(timer);
            controller.abort();
        });
    },
    { deep: true, immediate: true, flush: 'sync' },
);
function confirmed() {
    if (!offer.value) return undefined;
    if (target.value !== undefined || !preview.value)
        throw new Error(error.value || 'Attendi il riepilogo aggiornato e conferma la scelta del piano.');
    if (removals.value.length && !confirmedRemoval.value)
        throw new Error('Conferma i moduli da rimuovere o mantienili nella proposta.');
    if (unavailable.value.length)
        throw new Error('Verifica la disponibilità dei moduli selezionati prima della conferma.');
    return { ...offer.value, expected: preview.value.quote.totalCents };
}
defineExpose({ confirmed, preview, confirmedRemoval });
</script>
<template>
    <section
        v-if="plans.length || plan"
        class="col-span-full min-w-0 space-y-3 rounded-xl border border-zinc-200 bg-zinc-50 p-4 text-sm"
    >
        <label
            >{{ tr('Subscription plan')
            }}<select
                class="form-field"
                :value="target ?? plan?.id ?? 0"
                @change="choose(Number(($event.target as HTMLSelectElement).value))"
            >
                <option :value="0">
                    {{ store ? tr('Maintain current contract') : tr('Without plan · manual management') }}
                </option>
                <option v-for="p in plans" :key="p.id" :value="p.id">
                    {{ p.current.terms.name }} · {{ p.code }} {{ p.published ? '· v' + p.published : '' }}
                </option>
            </select></label
        >
        <Button
            v-if="
                !plan &&
                store?.contract.subscription &&
                plans.some((p) => p.id === (store?.contract.subscription?.offer.planId || -1))
            "
            variant="secondary"
            size="sm"
            @click="reuseAgreement"
            >{{ tr('Resume customizations on the current list') }}</Button
        >
        <p v-if="conflict" class="text-amber-900">{{ conflict }}</p>
        <div v-if="target && plan" class="space-y-1">
            <p v-for="p in plans.filter((item) => item.id === target)" :key="p.id">
                {{ p.current.terms.name }} ·
                {{
                    p.current.terms.rates.monthly
                        ? formats.money(p.current.terms.rates.monthly.cents) + '/mese'
                        : tr('Mesh not available')
                }}
                ·
                {{
                    p.current.terms.rates.annual
                        ? formats.money(p.current.terms.rates.annual.cents) + '/anno'
                        : tr('Annual not available')
                }}
                ·
                {{
                    Object.keys(context.labels)
                        .filter((id) => p.current.terms.modules?.[id]?.mode === 'included')
                        .map((id) => context.labels[id])
                        .join(' · ') || 'Nessun modulo incluso'
                }}
            </p>
        </div>
        <div v-if="target !== undefined" class="flex flex-wrap gap-2">
            <Button size="sm" @click="select(target)">{{ tr('Use new values') }}</Button>
            <Button v-if="target" size="sm" variant="secondary" @click="select(target, true)">{{
                tr('Maintain compatible customizations')
            }}</Button>
            <Button size="sm" variant="text" @click="target = undefined">{{ tr('Cancel') }}</Button>
        </div>
        <template v-if="offer && plan">
            <p v-if="!store && page.props.fleet" class="text-xs">{{ tr('For this plan, choose the local server.') }}</p>
            <div class="flex flex-wrap items-center justify-between gap-2">
                <strong>{{ terms.name }} {{ plan.published ? '· revisione ' + plan.published : '' }}</strong
                ><Button size="sm" variant="secondary" @click="select(plan.id)">{{ tr('Restore plan') }}</Button>
            </div>
            <div class="grid gap-3 sm:grid-cols-2">
                <label
                    >{{ tr('Periodical')
                    }}<select
                        :value="s.period"
                        class="form-field"
                        @change="period(($event.target as HTMLSelectElement).value as Period)"
                    >
                        <option v-if="terms.rates.monthly" value="monthly">{{ tr('Monthly') }}</option>
                        <option v-if="terms.rates.annual" value="annual">{{ tr('Annual') }}</option>
                    </select></label
                >
                <label
                    >{{ tr('Trial days · from plan') }} {{ terms.trialDays
                    }}<input
                        type="number"
                        min="0"
                        max="36500"
                        required
                        class="form-field"
                        v-model.number="offer.trialDays"
                        @change="offer.ends = ''"
                /></label>
                <label
                    >{{ tr('Effective date')
                    }}<input
                        type="date"
                        class="form-field"
                        v-model="s.starts"
                        :readonly="!!starts"
                        required
                        @change="offer.ends = ''"
                /></label>
                <label v-if="!offer.trialDays"
                    >{{ tr('Expiry · automatic if empty')
                    }}<input type="date" class="form-field" :min="s.starts" v-model="offer.ends"
                /></label>
                <label>{{ tr('Support') }}<input class="form-field" v-model="offer.support" maxlength="500" /></label>
                <label
                    >{{ tr('Trade Note') }}<input class="form-field" v-model.trim="offer.reason" maxlength="250"
                /></label>
            </div>
            <div class="flex flex-wrap items-center justify-between">
                <strong>{{ tr('Modules and prices') }}</strong
                ><Button
                    size="sm"
                    variant="text"
                    @click="
                        s.features = {};
                        s.modules = {};
                        s.modulePrices = {};
                    "
                    >{{ tr('Reset Modules') }}</Button
                >
            </div>
            <div
                v-for="(label, id) in context.labels"
                :key="id"
                class="border-t border-zinc-200 pt-2"
                :class="id in s.modules || id in s.modulePrices ? 'bg-amber-50' : ''"
            >
                <FormSwitch :model-value="included(id)" :label="label" @update:model-value="toggle(id, $event)" />
                <p class="text-xs">
                    {{ tr('From plan ·') }}
                    {{
                        terms.modules?.[id]?.mode === 'included'
                            ? tr('Included')
                            : terms.modules?.[id]?.mode === 'extra'
                              ? formats.money(modulePrice(id))
                              : tr('Excluded')
                    }}
                    <span v-if="available && !available.includes(id)" class="text-red-700">
                        {{ tr('· Not available') }}</span
                    >
                </p>
                <div class="flex flex-wrap items-center gap-2">
                    <PlanPrice
                        v-if="included(id) && id in s.modulePrices"
                        v-model="s.modulePrices[id]"
                        :label="tr('Extras agreed')"
                    />
                    <Button
                        v-else-if="included(id)"
                        size="sm"
                        variant="text"
                        @click="s.modulePrices[id] = modulePrice(id)"
                        >{{ tr('Change price') }}</Button
                    >
                    <Button
                        v-if="id in s.modules || id in s.modulePrices"
                        size="sm"
                        variant="text"
                        @click="resetModule(id)"
                        >{{ tr('Restore [2]') }} {{ label }}</Button
                    >
                </div>
            </div>
            <div class="flex flex-wrap items-center justify-between">
                <strong>{{ tr('Resources') }}</strong
                ><Button
                    size="sm"
                    variant="text"
                    @click="
                        s.limits = {};
                        s.packs = {};
                        s.packPrices = {};
                    "
                    >{{ tr('Restore Resources') }}</Button
                >
            </div>
            <div v-for="(name, id) in limitNames" :key="id" class="space-y-1">
                <p>{{ name }} {{ tr('· from plan') }} {{ terms.limits?.[id]?.value ?? 'Illimitato' }}</p>
                <Button
                    v-if="!s.limits[id]"
                    size="sm"
                    variant="secondary"
                    @click="s.limits[id] = copy(terms.limits?.[id] ?? { ...unlimited, blocking: id === 'mediaMiB' })"
                    >{{ tr('Edit') }} {{ name }}</Button
                >
                <div v-else class="flex flex-wrap items-center gap-2 bg-amber-50">
                    <label
                        ><input
                            type="checkbox"
                            :checked="s.limits[id].value === null"
                            @change="s.limits[id].value = s.limits[id].value === null ? 1 : null"
                        />
                        {{ tr('Unlimited') }}</label
                    >
                    <label v-if="s.limits[id].value !== null"
                        >{{ name
                        }}<input v-model.number="s.limits[id].value" type="number" min="1" required class="form-field"
                    /></label>
                    <label
                        >{{ tr('Notice %')
                        }}<input
                            v-model.number="s.limits[id].warningPercent"
                            type="number"
                            min="0"
                            max="100"
                            required
                            class="form-field"
                    /></label>
                    <FormSwitch v-model="s.limits[id].blocking" :label="tr('Blocking')" />
                    <Button size="sm" variant="text" @click="delete s.limits[id]">{{ tr('Restore [2]') }}</Button>
                </div>
            </div>
            <div v-for="(b, id) in terms.packs" :key="id" class="grid gap-2 sm:grid-cols-2">
                <label
                    >{{ id }} · {{ b.units }} {{ limitNames[b.resource] }} · {{ formats.money(b.prices[s.period] ?? 0)
                    }}<input
                        class="form-field"
                        type="number"
                        min="0"
                        :value="s.packs[id] ?? 0"
                        @input="pack(id, ($event.target as HTMLInputElement).valueAsNumber)"
                /></label>
                <PlanPrice v-if="id in s.packPrices" v-model="s.packPrices[id]" :label="tr('Unit price')" />
                <Button
                    v-else-if="s.packs[id]"
                    size="sm"
                    variant="text"
                    @click="s.packPrices[id] = b.prices[s.period] ?? 0"
                    >{{ tr('Change package price') }}</Button
                >
            </div>
            <label
                >{{ tr('Fee ·') }} {{ rate.mode === 'quote' ? tr('On request') : formats.money(rate.cents)
                }}<select
                    class="form-field"
                    :value="priceMode"
                    @change="pricing(($event.target as HTMLSelectElement).value)"
                >
                    <option value="plan">{{ tr('Plan price + extra') }}</option>
                    <option value="base">{{ tr('Custom Fee + extra') }}</option>
                    <option value="total">{{ tr('Total agreed') }}</option>
                </select></label
            >
            <PlanPrice v-if="priceMode === 'base'" v-model="s.baseCents!" :label="tr('Custom Fee')" />
            <PlanPrice v-if="priceMode === 'total'" v-model="s.totalCents!" :label="tr('Total agreed')" />
            <Button size="sm" variant="text" @click="refresh">{{ tr('Update list') }}</Button>
            <p v-if="s.totalCents != null" class="text-xs">
                {{ tr('The agreed total includes all extras. Check the amount after each change.') }}
            </p>
            <Alert v-if="error" tone="error">{{ error }}</Alert>
            <div v-if="store" class="space-y-2">
                <p v-if="additions.length">
                    {{ tr('To activate ·') }} {{ additions.map((id) => context.labels[id]).join(' · ') }}
                </p>
                <div v-if="removals.length" class="space-y-2 rounded-lg bg-amber-50 p-3">
                    <strong>{{ tr('Modules to remove') }}</strong>
                    <p v-for="id in removals" :key="id">
                        {{ context.labels[id] ?? id }}
                        {{
                            !store.contract.subscription || !store.contract.included?.includes(id)
                                ? tr('· Manual assignment')
                                : ''
                        }}
                        <Button size="sm" variant="text" @click="toggle(id, true)"
                            >{{ tr('Keep') }} {{ context.labels[id] }}</Button
                        >
                    </p>
                    <label
                        ><input v-model="confirmedRemoval" type="checkbox" />
                        {{ tr('I confirm the removal of the modules indicated to the additive') }}</label
                    >
                </div>
                <p v-if="additions.length || removals.length" class="text-xs">
                    {{ tr('If there are incompatible operations, the previous contract remains active.') }}
                </p>
            </div>
            <div v-if="preview" class="space-y-1 rounded-lg bg-white p-3">
                <p v-if="store">
                    {{ tr('Current ·') }} {{ store.contract.plan || 'Senza piano' }} ·
                    {{
                        store.contract.subscription
                            ? formats.money(store.contract.subscription.quote.totalCents)
                            : tr('Price not registered')
                    }}
                    · {{ store.contract.quotaMiB || 'Illimitato' }} MiB
                </p>
                <p v-if="s.totalCents != null">
                    {{ tr('Difference from calculated ·') }}
                    {{ formats.money(s.totalCents - preview.quote.calculatedCents) }}
                </p>
                <p>
                    {{ tr('From the') }} {{ s.starts }} {{ tr('to') }} {{ preview.offer.ends }} ·
                    {{ offer.trialDays ? tr('Free trial') : tr('Period for payment') }}
                </p>
                <p>
                    {{ (preview.quote.included ?? []).map((id) => context.labels[id]).join(' · ') || 'Nessun modulo' }}
                </p>
                <p v-for="(l, id) in preview.quote.limits" :key="id">
                    {{ limitNames[id] }} · {{ l.value ?? 'Illimitato' }} {{ l.blocking ? '' : '(informativo)' }}
                </p>
                <p>
                    {{ tr('Extras') }} {{ formats.money(preview.quote.extrasCents) }} {{ tr('· Calculated') }}
                    {{ formats.money(preview.quote.calculatedCents) }}
                </p>
                <strong class="text-lg"
                    >{{ offer.trialDays ? tr('After the test') : tr('Total [2]') }} ·
                    {{ formats.money(preview.quote.totalCents) }} /
                    {{ s.period === 'annual' ? 'anno' : 'mese' }}</strong
                >
                <p v-if="preview.quote.promoPeriods">
                    {{ tr('For') }} {{ preview.quote.promoPeriods }} {{ tr('periods, then') }}
                    {{ formats.money(preview.quote.renewalCents) }}
                </p>
            </div>
            <p v-else-if="!error">{{ tr('Calculation in progress…') }}</p>
        </template>
    </section>
</template>
