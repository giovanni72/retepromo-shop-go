<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { router, usePage } from '@inertiajs/vue3';
import { logLine } from '../../composables/shopConsole';
import { jsonRequest } from '../../types/requests';
import type { ContractStore as Store } from '../../composables/shopProvisioning';
import ShopResourceUsage from './ShopResourceUsage.vue';
import ShopOffer from './ShopOffer.vue';
import { money } from '../../types/subscription';
import type { Contract } from '../../composables/shopProvisioning';
import Button from '../Button.vue';
import FormCheckbox from '../FormCheckbox.vue';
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
        logLine('ok', domain + ': contratto salvato');
        router.visit(window.location.pathname + window.location.search, { preserveScroll: true });
    } catch (e) {
        retry.value = false;
        void usage.value?.refresh();
        error.value = e instanceof Error ? e.message : 'Salvataggio non riuscito.';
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
            {{ store.contract.plan || 'Nessun piano' }} · {{ store.commercial || 'Da assegnare' }}
            {{ store.contract.ends }}
        </p>
        <p class="text-xs text-zinc-600">
            <span v-if="store.createdAt">Creato il {{ new Date(store.createdAt).toLocaleDateString('it-IT') }}</span>
            <span v-if="store.deliveredAt"
                >· Fine allestimento rilevata il {{ new Date(store.deliveredAt).toLocaleDateString('it-IT') }}</span
            >
        </p>
        <div v-if="sub" class="rounded-lg bg-zinc-50 p-3">
            <strong
                >Revisione {{ sub.offer.revision }} · Canone contrattuale {{ money(sub.quote.totalCents) }} /
                {{ sub.offer.selection.period === 'annual' ? 'anno' : 'mese' }}</strong
            >
            <p>
                Importi previsti, incassi non rilevati. Rinnovo ·
                {{ money(sub.paidPeriods >= sub.quote.promoPeriods ? sub.quote.renewalCents : sub.quote.totalCents) }}
            </p>
            <p>
                {{ store.contract.included?.map((id) => labels[id]).join(' · ') }} ·
                {{ store.contract.quotaMiB || 'Illimitato' }} MiB
            </p>
            <p>{{ sub.offer.support }} · {{ sub.offer.reason }}</p>
        </div>
        <p v-else-if="store.contract.version">Personalizzato esistente · prezzo non registrato</p>
        <p v-if="sub?.quote.features?.koalaImport === false && store.modules.includes('koala-import')">
            Importazioni Koala disabilitate per contratto
        </p>
        <p
            v-for="id in store.modules.filter((id) => id === 'stripe' || id === 'payment-paypal')"
            :key="id"
            class="text-xs"
        >
            {{ labels[id] }} · incluso ·
            {{
                !(id === 'stripe' ? store.stripeConfigured : store.paypalConfigured)
                    ? 'credenziali da configurare'
                    : (
                            id === 'stripe'
                                ? store.stripeUnavailable || store.stripePackageBlocked
                                : store.paypalUnavailable || store.paypalPackageBlocked
                        )
                      ? 'servizio indisponibile'
                      : 'credenziali configurate'
            }}
        </p>
        <details @toggle="($event.target as HTMLDetailsElement).open && history()">
            <summary class="cursor-pointer">Storico contratto</summary>
            <p v-for="r in records" :key="r.at">
                {{ new Date(r.at).toLocaleString('it-IT') }} · {{ r.contract.plan }} ·
                {{
                    r.contract.subscription ? money(r.contract.subscription.quote.totalCents) : 'Prezzo non registrato'
                }}
                · {{ r.contract.ends }} {{ r.contract.pending ? 'Cambio programmato' : '' }}
            </p>
        </details>
        <form @submit.prevent="save">
            <fieldset :disabled="busy" class="grid gap-3 md:grid-cols-3">
                <div v-if="recovery" class="col-span-full space-y-2 rounded-lg bg-amber-50 p-3">
                    <strong
                        >Da riallineare · {{ recovery.target.plan }} ·
                        {{ money(recovery.target.subscription!.quote.totalCents) }}</strong
                    >
                    <p v-if="recovery.step === 'registered'">
                        Contratto registrato. Verifica finale dei processi da completare.
                    </p>
                    <p v-else>
                        {{
                            recovery.step === 'prepared'
                                ? 'Configurazione verificata, salvataggio interrotto.'
                                : 'Verifica di moduli e lavori in corso da ripetere.'
                        }}
                        Il contratto precedente resta attivo.
                    </p>
                    <p>
                        Moduli richiesti ·
                        {{ recovery.target.included?.map((id) => labels[id]).join(' · ') || 'Nessuno' }}
                    </p>
                    <label><FormCheckbox v-model="retry" /> Riprendi lo stesso intervento</label>
                </div>
                <p v-if="pending" class="col-span-full">
                    Cambio programmato dal {{ pending.starts }} · {{ pending.plan }} ·
                    {{ money(pending.subscription!.quote.totalCents) }}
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
                        ><FormCheckbox v-model="schedule" /> Applica al rinnovo, dal giorno successivo alla
                        scadenza</label
                    >
                </template>
                <template v-if="!retry && !pending && (!sub || planned)">
                    <label
                        >Cliente o ragione sociale<input
                            v-model.trim="form.customer"
                            maxlength="160"
                            class="form-field"
                            required
                    /></label>
                    <label>Codice cliente<input v-model.trim="form.code" maxlength="160" class="form-field" /></label>
                    <label
                        >Email commerciale<input v-model.trim="form.contact" type="email" required class="form-field"
                    /></label>
                </template>
                <template v-if="!retry && !pending && !planned && !sub">
                    <label
                        >Piano<input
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
                        >Attivazione<input
                            v-model="form.starts"
                            type="date"
                            required
                            :readonly="renew"
                            class="form-field"
                    /></label>
                    <label
                        >Scadenza inclusa<input
                            v-model="form.ends"
                            type="date"
                            :required="form.trial || renew"
                            :min="form.starts"
                            class="form-field"
                    /></label>
                    <label><FormCheckbox v-model="form.trial" /> Periodo di prova</label>
                    <label v-if="store.contract.ends"
                        ><FormCheckbox v-model="renew" @change="form.starts = store.contract.starts" /> Registra rinnovo
                        con nuova scadenza</label
                    >
                    <div class="col-span-full flex flex-wrap gap-3">
                        <span>Moduli inclusi nel piano</span>
                        <label v-for="(label, id) in labels" :key="id"
                            ><FormCheckbox v-model="form.included" :value="id" /> {{ label }}</label
                        >
                    </div>
                    <p class="col-span-full text-xs">
                        Assegnazione tecnica dei moduli e sospensione restano manuali. Le scadenze sono calcolate in
                        UTC.
                    </p>
                    <label
                        >Quota media in MiB (0 senza limite)<input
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
                    Le soglie informative segnalano il consumo senza bloccare le operazioni. Quelle bloccanti
                    impediscono solo gli incrementi. Immagini condivise escluse dalla quota privata.
                </p>
                <label
                    v-if="retry || planned || due || (!pending && !sub)"
                    class="col-span-full flex items-start gap-2"
                >
                    <FormCheckbox v-model="confirmExcess" /> Confermo la riduzione anche se il consumo supera il nuovo
                    limite. Conserva i dati e blocca solo gli incrementi fino al rientro.
                </label>
                <p v-if="schedule && planned" class="col-span-full text-xs">
                    Alla decorrenza il centrale verifica di nuovo i consumi. Senza conferma il cambio resta in attesa se
                    la nuova quota è insufficiente.
                </p>
                <label
                    >Password centrale<input
                        v-model="password"
                        class="form-field"
                        type="password"
                        autocomplete="current-password"
                        required
                /></label>
                <div class="col-span-full">
                    <Button type="submit">{{
                        retry
                            ? 'Riprendi cambio'
                            : pending
                              ? due
                                  ? 'Riprova il cambio in attesa'
                                  : 'Annulla cambio programmato'
                              : planned
                                ? schedule
                                    ? 'Programma cambio'
                                    : 'Assegna piano'
                                : sub
                                  ? 'Rinnova alle condizioni attuali'
                                  : renew
                                    ? 'Registra rinnovo'
                                    : 'Salva scheda'
                    }}</Button>
                    <Button v-if="due" type="submit" value="cancel" variant="secondary" class="ml-2"
                        >Annulla cambio in attesa</Button
                    >
                    <Button
                        v-if="recovery && recovery.step !== 'registered' && !pending"
                        type="submit"
                        value="discard"
                        variant="secondary"
                        class="ml-2"
                        >Abbandona intervento</Button
                    >
                </div>
            </fieldset>
            <p v-if="error" role="alert">{{ error }}</p>
        </form>
    </div>
</template>
