<script setup lang="ts">
import { commercialLabel } from '../../composables/shopNetwork';
import { useRegionalFormat } from '../../composables/regionalFormat';
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';

import { computed, ref, watch } from 'vue';
import { router, usePage } from '@inertiajs/vue3';
import { logLine } from '../../composables/shopConsole';
import { jsonRequest } from '../../types/requests';
import type { ContractStore as Store } from '../../composables/shopProvisioning';
import ShopResourceUsage from './ShopResourceUsage.vue';
import ShopOffer from './ShopOffer.vue';

import type { Contract } from '../../composables/shopProvisioning';
import Button from '../Button.vue';
import FormCheckbox from '../FormCheckbox.vue';
const formats = useRegionalFormat();

const tr = useInterfaceLanguage(messagesIT);
const props = defineProps<{ store: Store; available: string[]; labels: Record<string, string>; plans: string[] }>();
const form = ref({ ...props.store.contract, included: [...(props.store.contract.included ?? [])] });
const password = ref('');
const error = ref('');
const busy = ref(false);
const confirmExcess = ref(false);
const page = usePage();
const renew = ref(false);
const proposal = ref<InstanceType<typeof ShopOffer>>();
const planned = ref(false);
const usage = ref<InstanceType<typeof ShopResourceUsage>>();
const recovery = ref<{ id: number; target: Contract; step: string }>();
const retry = ref(false);
watch(retry, () => {
    planned.value = false;
    schedule.value = false;
});
const sub = props.store.contract.subscription;
const pending = props.store.contract.pending?.next;
const schedule = ref(false);
const records = ref<{ at: string; contract: Contract }[]>();
const nextStart = computed(() =>
    schedule.value && props.store.contract.ends
        ? new Date(Date.parse(props.store.contract.ends) + 86400000).toISOString().slice(0, 10)
        : undefined,
);
async function history() {
    try {
        const { domain, reference } = props.store;
        records.value = await jsonRequest(
            '/admin/shops/contract-history?' +
                new URLSearchParams({
                    domain,
                    reference,
                    node: props.store.nodeId,
                    generation: String(props.store.generation),
                }),
        );
    } catch (e) {
        error.value = (e as Error).message;
    }
}

const due = computed(() => pending && pending.starts <= String(page.props.today));
const proposed = computed(
    () =>
        (retry.value ? recovery.value?.target.subscription?.quote.limits : undefined) ??
        pending?.subscription?.quote.limits ??
        proposal.value?.preview?.quote.limits ??
        (!sub && !planned.value
            ? { mediaMiB: { value: form.value.quotaMiB || null, blocking: true, warningPercent: 90 } }
            : undefined),
);
watch([proposed, schedule, planned], () => {
    confirmExcess.value = false;
});
async function save(event: SubmitEvent) {
    if (busy.value) return;
    busy.value = true;
    error.value = '';
    try {
        const { reference, domain } = props.store;
        const command = event.submitter?.getAttribute('value');
        const action =
            command === 'cancel' || command === 'discard'
                ? command
                : retry.value && recovery.value
                  ? 'retry'
                  : pending
                    ? due.value
                        ? 'apply'
                        : 'cancel'
                    : planned.value
                      ? schedule.value
                          ? 'schedule'
                          : 'assign'
                      : sub
                        ? 'renew'
                        : '';
        await jsonRequest('/admin/shops/contracts', 'post', {
            reference,
            domain,
            node: props.store.nodeId,
            generation: props.store.generation,
            password: password.value,
            contract: { ...form.value, subscription: undefined, pending: undefined },
            change: {
                action,
                confirmExcess: confirmExcess.value,
                moduleRevision: props.store.revision,
                retryId: retry.value || action === 'discard' ? recovery.value?.id : undefined,
                confirmRemoval: proposal.value?.confirmedRemoval ?? false,
                offer: action === 'assign' || action === 'schedule' ? proposal.value?.confirmed() : undefined,
            },
            renew: renew.value,
        });
        logLine('ok', domain + ': ' + tr('contratto salvato', 'contract saved'));
        router.visit(window.location.pathname + window.location.search, { preserveScroll: true });
    } catch (e) {
        retry.value = false;
        void usage.value?.refresh();
        error.value = e instanceof Error ? e.message : tr('Rescue failed.');
        logLine('error', props.store.domain + ': ' + error.value);
    } finally {
        password.value = '';
        busy.value = false;
    }
}
</script>
<template>
    <div class="grid gap-3">
        <p class="font-medium text-zinc-900">
            {{ store.contract.plan || tr('Nessun piano', 'No plan') }} ·
            {{ commercialLabel(store.commercial || 'Da assegnare') }}
            {{ store.contract.ends }}
        </p>
        <p class="text-xs text-zinc-600">
            <span v-if="store.createdAt"
                >{{ tr('Created on') }}
                {{
                    new Date(store.createdAt).toLocaleDateString(formats.locale.value, { timeZone: formats.zone.value })
                }}</span
            >
            <span v-if="store.deliveredAt"
                >{{ tr('· End display detected the') }}
                {{
                    new Date(store.deliveredAt).toLocaleDateString(formats.locale.value, {
                        timeZone: formats.zone.value,
                    })
                }}</span
            >
        </p>
        <div v-if="sub" class="rounded-lg bg-zinc-50 p-3">
            <strong
                >{{ tr('Revision') }} {{ sub.offer.revision }} {{ tr('· Contractual Fee') }}
                {{ formats.money(sub.quote.totalCents) }} /
                {{ sub.offer.selection.period === 'annual' ? 'anno' : 'mese' }}</strong
            >
            <p>
                {{ tr('Expected amounts, undetected cash. Renewal ·') }}
                {{
                    formats.money(
                        sub.paidPeriods >= sub.quote.promoPeriods ? sub.quote.renewalCents : sub.quote.totalCents,
                    )
                }}
            </p>
            <p>
                {{ store.contract.included?.map((id) => labels[id]).join(' · ') }} ·
                {{ store.contract.quotaMiB || tr('Illimitato', 'Unlimited') }} MiB
            </p>
            <p>{{ sub.offer.support }} · {{ sub.offer.reason }}</p>
        </div>
        <p v-else-if="store.contract.version">{{ tr('Custom existing · unregistered price') }}</p>
        <p
            v-for="id in store.modules.filter((id) => id === 'stripe' || id === 'payment-paypal')"
            :key="id"
            class="text-xs"
        >
            {{ labels[id] }} {{ tr('· included ·') }}
            {{
                !(id === 'stripe' ? store.stripeConfigured : store.paypalConfigured)
                    ? tr('credentials to configure')
                    : (
                            id === 'stripe'
                                ? store.stripeUnavailable || store.stripePackageBlocked
                                : store.paypalUnavailable || store.paypalPackageBlocked
                        )
                      ? tr('service indisposable')
                      : tr('configured credentials')
            }}
        </p>
        <details @toggle="($event.target as HTMLDetailsElement).open && history()">
            <summary class="cursor-pointer">{{ tr('Historical contract') }}</summary>
            <p v-for="r in records" :key="r.at">
                {{ new Date(r.at).toLocaleString(formats.locale.value, { timeZone: formats.zone.value }) }} ·
                {{ r.contract.plan }} ·
                {{
                    r.contract.subscription
                        ? formats.money(r.contract.subscription.quote.totalCents)
                        : tr('Price not registered')
                }}
                · {{ r.contract.ends }} {{ r.contract.pending ? tr('Programmed change') : '' }}
            </p>
        </details>
        <form @submit.prevent="save">
            <fieldset :disabled="busy" class="grid gap-3 md:grid-cols-3">
                <div v-if="recovery" class="col-span-full space-y-2 rounded-lg bg-amber-50 p-3">
                    <strong
                        >{{ tr('To be reallined ·') }} {{ recovery.target.plan }} ·
                        {{ formats.money(recovery.target.subscription!.quote.totalCents) }}</strong
                    >
                    <p v-if="recovery.step === 'registered'">
                        {{ tr('Registered contract. Final verification of the processes to be completed.') }}
                    </p>
                    <p v-else>
                        {{
                            recovery.step === 'prepared'
                                ? tr('Verified configuration, interrupted rescue.')
                                : tr('Verification of modules and works in progress to be repeated.')
                        }}
                        {{ tr('The previous contract remains active.') }}
                    </p>
                    <p>
                        {{ tr('Required modules ·') }}
                        {{ recovery.target.included?.map((id) => labels[id]).join(' · ') || tr('Nessuno', 'None') }}
                    </p>
                    <label><FormCheckbox v-model="retry" /> {{ tr('Recognize the same intervention') }}</label>
                </div>
                <p v-if="pending" class="col-span-full">
                    {{ tr('Change programmed by') }} {{ pending.starts }} · {{ pending.plan }} ·
                    {{ formats.money(pending.subscription!.quote.totalCents) }}
                </p>
                <template v-else-if="!retry">
                    <ShopOffer
                        :available="available"
                        ref="proposal"
                        v-model="planned"
                        :store="store"
                        :starts="nextStart"
                    />
                    <label v-if="planned && store.contract.ends" class="col-span-full"
                        ><FormCheckbox v-model="schedule" />
                        {{ tr('Apply to renewal, from the day after expiry') }}</label
                    >
                </template>
                <template v-if="!retry && !pending && (!sub || planned)">
                    <label
                        >{{ tr('Customer or social reason')
                        }}<input v-model.trim="form.customer" maxlength="160" class="form-field" required
                    /></label>
                    <label
                        >{{ tr('Client code') }}<input v-model.trim="form.code" maxlength="160" class="form-field"
                    /></label>
                    <label
                        >{{ tr('Email commercial')
                        }}<input v-model.trim="form.contact" type="email" required class="form-field"
                    /></label>
                </template>
                <template v-if="!retry && !pending && !planned && !sub">
                    <label
                        >{{ tr('Plan')
                        }}<input
                            v-model.trim="form.plan"
                            :list="'plans-' + store.reference"
                            maxlength="160"
                            required
                            class="form-field"
                    /></label>
                    <datalist :id="'plans-' + store.reference">
                        <option v-for="name in new Set(plans)" :key="name" :value="name" />
                    </datalist>
                    <label
                        >{{ tr('Activation')
                        }}<input v-model="form.starts" type="date" required :readonly="renew" class="form-field"
                    /></label>
                    <label
                        >{{ tr('Expiry included')
                        }}<input
                            v-model="form.ends"
                            type="date"
                            :required="form.trial || renew"
                            :min="form.starts"
                            class="form-field"
                    /></label>
                    <label><FormCheckbox v-model="form.trial" /> {{ tr('Test period') }}</label>
                    <label v-if="store.contract.ends"
                        ><FormCheckbox v-model="renew" @change="form.starts = store.contract.starts" />
                        {{ tr('Register renewal with new expiration') }}</label
                    >
                    <div class="col-span-full flex flex-wrap gap-3">
                        <span>{{ tr('Modules included in the plan') }}</span>
                        <label v-for="(label, id) in labels" :key="id"
                            ><FormCheckbox v-model="form.included" :value="id" /> {{ label }}</label
                        >
                    </div>
                    <p class="col-span-full text-xs">
                        {{
                            tr(
                                'Technical assignment of modules and suspension remain manual. Deadlines are calculated in UTC.',
                            )
                        }}
                    </p>
                    <label
                        >{{ tr('Average quota in MiB (0 without limit)')
                        }}<input
                            v-model.number="form.quotaMiB"
                            type="number"
                            min="0"
                            max="100000000"
                            required
                            class="form-field"
                    /></label>
                </template>
                <ShopResourceUsage
                    ref="usage"
                    @recovery="
                        recovery = $event;
                        retry = false;
                    "
                    :store="store"
                    :proposed="proposed"
                />
                <p class="col-span-full text-xs">
                    {{
                        tr(
                            'Information thresholds report consumption without blocking operations. Those blockers prevent only increments. Shared images excluded from private share.',
                        )
                    }}
                </p>
                <label
                    v-if="retry || planned || due || (!pending && !sub)"
                    class="col-span-full flex items-start gap-2"
                >
                    <FormCheckbox v-model="confirmExcess" />
                    {{
                        tr(
                            'I confirm the reduction even if the consumption exceeds the new limit. Keep the data and block only the increments until the return.',
                        )
                    }}
                </label>
                <p v-if="schedule && planned" class="col-span-full text-xs">
                    {{
                        tr(
                            'At the beginning, the central panel checks again the consumption. Without confirming the change, it remains waiting if the new share is insufficient.',
                        )
                    }}
                </p>
                <label
                    >{{ tr('Central admin password')
                    }}<input
                        v-model="password"
                        class="form-field"
                        type="password"
                        autocomplete="current-password"
                        required
                /></label>
                <div class="col-span-full">
                    <Button type="submit">{{
                        retry
                            ? tr('Resume change')
                            : pending
                              ? due
                                  ? tr('Try again the gearbox')
                                  : tr('Cancel change programmed')
                              : planned
                                ? schedule
                                    ? tr('Exchange programme')
                                    : tr('Assign plan')
                                : sub
                                  ? tr('Renewal under current conditions')
                                  : renew
                                    ? tr('Renewal')
                                    : tr('Save tab')
                    }}</Button>
                    <Button v-if="due" type="submit" value="cancel" variant="secondary" class="ml-2">{{
                        tr('Cancel change on hold')
                    }}</Button>
                    <Button
                        v-if="recovery && recovery.step !== 'registered' && !pending"
                        type="submit"
                        value="discard"
                        variant="secondary"
                        class="ml-2"
                        >{{ tr('Abandoned intervention') }}</Button
                    >
                </div>
            </fieldset>
            <p v-if="error" role="alert">{{ error }}</p>
        </form>
    </div>
</template>
