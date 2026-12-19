<script setup lang="ts">
import PrintPricingGuide from './PrintPricingGuide.vue';
import { useVersion } from './version';
import FormCheckbox from '@/components/FormCheckbox.vue';
import { Head, Link, router, setLayoutProps, useForm } from '@inertiajs/vue3';
import { computed, ref } from 'vue';
import FormSelect from '@/components/FormSelect.vue';
import ModelInput from '@/components/catalog/ModelInput.vue';
import { lostCombinations, lossWarning, printCodeChoices, tierRanges } from './customizations';
import { positionImage } from './positionImages';
import Alert from '@/components/Alert.vue';
import Badge from '@/components/Badge.vue';
import ButtonLink from '@/components/ButtonLink.vue';
import Button from '@/components/Button.vue';
import GuideButton from '@/components/GuideButton.vue';
import Icon from '@/components/Icon.vue';
import PrintRateTools from './PrintRateTools.vue';
import PrintDuplicates from './PrintDuplicates.vue';
import type { DuplicateGroup } from './customizations';
import PrintBatch from './PrintBatch.vue';
import type { ListTarget } from './customizations';
import PrintDirectory from './PrintDirectory.vue';
import { useAdminPermissions } from '@/composables/adminPermissions';
import type { CodeLink, Directory, PrintCombination, PrintEntry, PrintList, PrintPrice } from './customizations';

const version = useVersion();
const guideOpen = ref(false);
defineOptions({ inheritAttrs: false });
const props = withDefaults(
    defineProps<{
        section: Directory | 'matrix' | 'lists';
        lists?: PrintList[];
        duplicates?: DuplicateGroup[];
        types?: PrintEntry[];
        positions?: PrintEntry[];
        codeLinks?: CodeLink[];
        codes?: PrintEntry[];
        tiers?: PrintEntry[];
        tierVersion?: string;
        availableIds?: number[];
        selectedCode?: number;
        combinations?: PrintCombination[];
        prices?: PrintPrice[];
        currency?: string;
        priceMode?: string;
    }>(),
    {
        lists: () => [],
        duplicates: () => [],
        types: () => [],
        positions: () => [],
        codeLinks: () => [],
        codes: () => [],
        tiers: () => [],
        tierVersion: '',
        availableIds: () => [],
        selectedCode: 0,
        combinations: () => [],
        prices: () => [],
        currency: '',
        priceMode: '',
    },
);
const base = '/admin/catalog/customizations';
const titles = {
    matrix: 'Matrice',
    lists: 'Listini di stampa',
    types: 'Tecniche',
    positions: 'Posizioni',
    codes: 'Codici Stampa',
    tiers: 'Scaglioni',
};
const title = computed(() => titles[props.section]);
setLayoutProps({ title: title.value });
const dir = computed(() => (props.section === 'matrix' || props.section === 'lists' ? null : props.section));
const can = useAdminPermissions();
const editing = ref<number | null>(null);
const amount = (cents: number) => (cents / 100).toFixed(2);
const ratesByCombination = computed(() => {
    const grouped = new Map<number, Map<number, PrintPrice>>();
    for (const price of props.prices) {
        const rates = grouped.get(price.combination_id) ?? new Map<number, PrintPrice>();
        rates.set(price.tier_id, price);
        grouped.set(price.combination_id, rates);
    }
    return grouped;
});
const activeTiers = computed(() => props.tiers.filter((t) => t.active));
function complete(c: PrintCombination) {
    return activeTiers.value.every((t) => ratesByCombination.value.get(c.id)?.has(t.id));
}
const ranges = computed(() => tierRanges(props.tiers));
const selected = computed(() => props.codes.find((c) => c.id === props.selectedCode));
const positionsById = computed(() => new Map(props.positions.map((p) => [p.id, p])));
const summary = computed(() => {
    const active = props.combinations.filter((c) => c.active);
    const done = active.filter(complete).length;
    return { total: props.combinations.length, done, missing: active.length - done };
});
const money = computed(() =>
    props.currency
        ? new Intl.NumberFormat('it-IT', { style: 'currency', currency: props.currency })
        : new Intl.NumberFormat('it-IT', { minimumFractionDigits: 2 }),
);
function startingPrice(c: PrintCombination) {
    const prices = ratesByCombination.value.get(c.id);
    const rates = activeTiers.value.flatMap((t) => prices?.get(t.id)?.unit_cents ?? []);
    return rates.length ? money.value.format(Math.min(...rates) / 100) : '';
}
function filledRates(c: PrintCombination) {
    return activeTiers.value.filter((t) => ratesByCombination.value.get(c.id)?.has(t.id)).length;
}
const groups = computed(() => {
    const byPosition = new Map<number, PrintCombination[]>();
    for (const c of props.combinations) byPosition.set(c.position_id, [...(byPosition.get(c.position_id) ?? []), c]);
    return [...byPosition].map(([id, rows]) => ({
        id,
        position: positionsById.value.get(id),
        name: rows[0].position,
        rows,
    }));
});
const checked = ref<number[]>([]);
const library = computed(() => props.section === 'lists' || form.targets.length > 0);
const editingCombination = computed(() =>
    library.value ? undefined : props.combinations.find((c) => c.id === editing.value),
);
const currentList = computed(() =>
    props.lists.find((l) => l.id === (library.value ? editing.value : editingCombination.value?.list_id)),
);
const target = ref(0);
const source = computed(() => props.lists.find((l) => l.id === target.value));
const assignment = useForm({
    tier_version: '',
    confirmed_loss: 0,
    action: '',
    id: 0,
    revision: 0,
    code_id: 0,
    list_id: 0,
    list_revision: 0,
    currency: '',
    price_mode: '',
});
async function assign(action: string) {
    const c = editingCombination.value;
    if (!c || !(await version.check())) return;
    const loss =
        source.value && action !== 'detach'
            ? lostCombinations(props.tiers, source.value.prices, props.availableIds, [c])
            : 0;
    if (
        action !== 'detach' &&
        !window.confirm(
            'Sostituire tutti i prezzi, impianti e minimo garantito con quelli del listino ' +
                source.value?.code +
                '?' +
                lossWarning(loss),
        )
    )
        return;
    Object.assign(assignment, {
        action,
        id: c.id,
        tier_version: form.tier_version,
        confirmed_loss: loss,
        revision: c.revision,
        code_id: c.code_id,
        list_id: target.value,
        list_revision: source.value?.revision ?? 0,
        currency: props.currency,
        price_mode: props.priceMode,
    });
    assignment.post(base + '/assignments', {
        headers: version.headers,
        onSuccess: () => {
            closeEditor();
        },
    });
}
const form = useForm({
    tier_version: '',
    confirmed_loss: 0,
    targets: [] as ListTarget[],
    code: '',
    name: '',
    code_id: 0,
    type_id: 0,
    position_id: 0,
    revision: 0,
    active: true,
    guaranteed_quantity: 0,
    guaranteed: '',
    rates: [] as { tier_id: number; unit: string; setup: string }[],
    currency: props.currency,
    price_mode: props.priceMode,
});
function edit(c?: PrintCombination) {
    guideOpen.value = false;
    target.value = 0;
    assignment.clearErrors();
    form.reset();
    form.tier_version = props.tierVersion;
    form.currency = props.currency;
    form.price_mode = props.priceMode;
    form.clearErrors();
    editing.value = c?.id ?? 0;
    form.code_id = props.selectedCode;
    form.type_id = c?.type_id ?? 0;
    form.position_id = c?.position_id ?? 0;
    form.revision = c?.revision ?? 0;
    form.active = c?.active ?? true;
    form.guaranteed = c?.guaranteed_cents ? amount(c.guaranteed_cents) : '';
    form.guaranteed_quantity = c?.guaranteed_quantity ?? 0;
    form.rates = props.tiers.map((t) => {
        const p = ratesByCombination.value.get(c?.id ?? 0)?.get(t.id);
        return {
            tier_id: t.id,
            unit: p ? amount(p.unit_cents) : '',
            setup: p?.setup_cents ? amount(p.setup_cents) : '',
        };
    });
}
function newBatchList(targets: ListTarget[]) {
    edit();
    form.targets = targets;
}
function closeEditor() {
    editing.value = null;
    form.targets = [];
    checked.value = [];
}
function editList(list?: PrintList, duplicate = false) {
    edit();
    if (!list) return;
    if (!duplicate) {
        editing.value = list.id;
        form.code = list.code;
        form.revision = list.revision;
    }
    form.name = list.name;
    form.guaranteed_quantity = list.guaranteed_quantity;
    form.guaranteed = list.guaranteed_cents ? amount(list.guaranteed_cents) : '';
    for (const row of form.rates) {
        const rate = list.prices.find((r) => r.tier_id === row.tier_id);
        if (rate) {
            row.unit = amount(rate.unit_cents);
            row.setup = rate.setup_cents ? amount(rate.setup_cents) : '';
        }
    }
}
async function save() {
    if (!(await version.check())) return;
    const options = {
        headers: version.headers,
        preserveScroll: true,
        onSuccess: () => {
            closeEditor();
        },
    };
    const targets = library.value
        ? form.targets.length
            ? form.targets
            : (currentList.value?.links ?? [])
        : editingCombination.value
          ? [editingCombination.value]
          : [];
    const loss = lostCombinations(
        props.tiers,
        !library.value && !form.active ? [] : form.rates.filter((r) => r.unit.trim()),
        props.availableIds,
        targets,
    );
    let question = '';
    if (form.targets.length)
        question = 'Creare il listino e applicarne gli importi a ' + form.targets.length + ' combinazioni?';
    else if (library.value && targets.length)
        question = 'Aggiornare tutte le ' + targets.length + ' combinazioni collegate a questo listino?';
    if ((question || loss) && !window.confirm((question + lossWarning(loss)).trim())) return;
    form.confirmed_loss = loss;
    if (library.value) {
        if (editing.value) form.put(base + '/lists/' + editing.value, options);
        else form.post(base + '/lists', options);
        return;
    }
    if (editing.value) form.put(base + '/combinations/' + editing.value, options);
}
</script>
<template>
    <Head :title="title" />
    <PrintDirectory
        v-if="dir"
        :key="dir"
        :kind="dir"
        :rows="props[dir]"
        :positions="positions"
        :types="types"
        :links="codeLinks"
        :can-write="can('products.write')"
    />
    <div v-else class="space-y-4">
        <section v-if="library && editing === null" class="rounded-xl border border-zinc-200 bg-white shadow-xs">
            <header class="flex flex-wrap items-center gap-3 p-5">
                <div class="flex-1">
                    <h2 class="font-semibold">Listini di stampa</h2>
                    <p class="text-sm text-zinc-500">
                        Condividi gli importi tra più tecniche, posizioni e codici stampa.
                    </p>
                </div>
                <GuideButton v-model="guideOpen" controls="print-list-guide" />
                <Button v-if="can('products.write')" icon="plus" @click="editList()">Nuovo listino</Button>
            </header>
            <section
                id="print-list-guide"
                v-show="guideOpen"
                aria-labelledby="print-guide-title"
                class="mx-5 mb-4 space-y-4 rounded-lg border border-mare-600/20 bg-mare-500/5 p-4 text-sm leading-6 text-zinc-700 sm:p-5"
            >
                <div class="max-w-3xl">
                    <h3 id="print-guide-title" class="text-base font-semibold text-zinc-900">
                        Come funzionano i listini condivisi
                    </h3>
                    <p class="mt-1">
                        Un listino raccoglie i costi di stampa per fascia di quantità. Puoi usarlo per più lavorazioni,
                        anche con codici stampa diversi.
                    </p>
                    <p class="mt-2">
                        <strong>Esempio.</strong> Se la serigrafia sul fronte e sul retro costa uguale, collega entrambe
                        le posizioni allo stesso listino. Se cambi il prezzo per 100 pezzi, il nuovo importo vale per
                        entrambe.
                    </p>
                </div>
                <div class="grid gap-5 border-t border-mare-600/15 pt-4 lg:grid-cols-2">
                    <div>
                        <h4 class="font-semibold text-zinc-900">Se parti da zero</h4>
                        <ol class="mt-2 list-decimal space-y-2 pl-5 marker:font-semibold marker:text-mare-800">
                            <li>
                                Scegli <strong>Nuovo listino</strong>. Inserisci un codice riconoscibile, ad esempio
                                SER-01, e una descrizione.
                            </li>
                            <li>
                                Per ogni fascia di quantità inserisci il prezzo per pezzo e l’eventuale impianto,
                                addebitato una volta per lavorazione.
                            </li>
                            <li>
                                Premi <strong>Salva listino</strong>. Nella <strong>Matrice</strong> seleziona le
                                lavorazioni, scegli il listino e premi <strong>Assegna listino</strong>. Gli importi del
                                listino sostituiscono quelli delle righe selezionate.
                            </li>
                        </ol>
                    </div>
                    <div>
                        <h4 class="font-semibold text-zinc-900">Se hai già inserito gli stessi prezzi più volte</h4>
                        <ol class="mt-2 list-decimal space-y-2 pl-5 marker:font-semibold marker:text-mare-800">
                            <li>
                                Apri <strong>Individua listini identici</strong> e scegli un gruppo. Il confronto
                                include prezzi e impianti di tutti gli scaglioni, anche inattivi, e il minimo garantito.
                            </li>
                            <li>
                                Seleziona solo le lavorazioni che vuoi aggiornare insieme in futuro. Per creare un nuovo
                                listino selezionane almeno due e indica codice e descrizione. Se compare un listino
                                compatibile, puoi sceglierlo come <strong>Destinazione</strong> anche per una sola
                                lavorazione.
                            </li>
                            <li>
                                Premi <strong>Accorpa selezione</strong> e conferma. I prezzi attuali restano uguali. Da
                                quel momento ogni modifica al listino si applica a tutte le lavorazioni collegate.
                            </li>
                        </ol>
                    </div>
                </div>
                <PrintPricingGuide>
                    Se fronte e retro condividono un listino completo e cancelli il prezzo da 100 pezzi, entrambe le
                    lavorazioni diventano indisponibili per tutte le quantità, anche per 10 pezzi.
                </PrintPricingGuide>
                <p class="rounded-md bg-white p-3">
                    <strong>Vuoi mantenere prezzi indipendenti?</strong> Nella Matrice usa
                    <strong>Copia prezzi</strong> per copiare gli importi una sola volta. Se una lavorazione è già
                    collegata, aprila e scegli <strong>Scollega mantenendo i prezzi</strong> prima di modificarla.
                </p>
            </section>
            <details v-if="can('products.write')" class="mx-5 mb-4 rounded-lg bg-zinc-50 p-4 text-sm">
                <summary class="cursor-pointer font-medium">
                    Individua listini identici · {{ duplicates.length }} gruppi
                </summary>
                <p class="mt-2">
                    Confronto fra lavorazioni indipendenti e listini condivisi su tutti i codici, inclusi impianti,
                    minimo e scaglioni inattivi. I listini senza prezzi sono esclusi.
                </p>
                <PrintDuplicates
                    v-for="group in duplicates"
                    :key="group.rows.map((r) => r.id + '-' + r.revision).join(',')"
                    :group="group"
                    :ranges="ranges"
                    :currency="currency"
                    :mode="priceMode"
                />
            </details>
            <p v-if="!lists.length" class="p-5 text-sm">
                Nessun listino condiviso. Le lavorazioni esistenti conservano i propri prezzi.
            </p>
            <div
                v-for="l in lists"
                :key="l.id"
                class="flex flex-wrap items-center gap-4 border-t border-zinc-100 p-5 text-sm"
            >
                <div class="min-w-48 flex-1">
                    <strong>{{ l.code }}</strong> · {{ l.name }}
                    <p class="text-xs text-zinc-500">
                        {{ activeTiers.filter((t) => l.prices.some((r) => r.tier_id === t.id)).length }}/{{
                            activeTiers.length
                        }}
                        scaglioni attivi
                    </p>
                </div>
                <span>{{ l.links.length }} combinazioni</span>
                <Button size="sm" variant="secondary" @click="editList(l)">Apri</Button>
                <Button v-if="can('products.write')" size="sm" variant="secondary" @click="editList(l, true)"
                    >Duplica</Button
                >
            </div>
        </section>
        <header
            v-if="!library && editing === null"
            class="flex flex-wrap items-end gap-4 rounded-xl border border-zinc-200 bg-white px-5 py-4 shadow-xs"
        >
            <span class="grid size-10 shrink-0 place-items-center self-center rounded-lg bg-mare-500/10 text-mare-800">
                <Icon name="card" />
            </span>
            <div class="min-w-56 flex-1">
                <FormSelect
                    v-if="codes.length"
                    id="matrix-code"
                    label="Codice stampa"
                    :model-value="String(selectedCode)"
                    :options="printCodeChoices(codes)"
                    @update:model-value="router.get(base + '/matrix', { code: Number($event) })"
                />
                <p v-else class="text-sm text-zinc-600">
                    Per creare un listino serve almeno un
                    <Link :href="base + '/codes'" class="font-medium text-mare-800 hover:underline">codice stampa</Link
                    >.
                </p>
            </div>
            <dl v-if="selected" class="flex flex-wrap gap-2 text-center">
                <div class="min-w-24 rounded-lg bg-zinc-50 px-3 py-2 ring-1 ring-zinc-200">
                    <dt class="text-xs text-zinc-500">Lavorazioni</dt>
                    <dd class="text-lg font-semibold text-zinc-900 tabular-nums">{{ summary.total }}</dd>
                </div>
                <div class="min-w-24 rounded-lg bg-mare-500/5 px-3 py-2 ring-1 ring-mare-600/15">
                    <dt class="text-xs text-mare-800">Complete</dt>
                    <dd class="text-lg font-semibold text-mare-800 tabular-nums">{{ summary.done }}</dd>
                </div>
                <div
                    class="min-w-24 rounded-lg px-3 py-2 ring-1"
                    :class="summary.missing ? 'bg-sabbia-200/40 ring-sabbia-700/20' : 'bg-zinc-50 ring-zinc-200'"
                >
                    <dt class="text-xs" :class="summary.missing ? 'text-sabbia-900' : 'text-zinc-500'">
                        Da completare
                    </dt>
                    <dd
                        class="text-lg font-semibold tabular-nums"
                        :class="summary.missing ? 'text-sabbia-900' : 'text-zinc-900'"
                    >
                        {{ summary.missing }}
                    </dd>
                </div>
            </dl>
            <div class="ml-auto flex flex-wrap items-center justify-end gap-3 self-center">
                <GuideButton v-model="guideOpen" controls="matrix-guide" />
                <ButtonLink
                    v-if="selected && can('products.write')"
                    icon="pencil"
                    :href="base + '/codes?edit=' + selected.id"
                    >Gestisci combinazioni</ButtonLink
                >
            </div>
            <section
                id="matrix-guide"
                v-show="guideOpen"
                aria-labelledby="matrix-guide-title"
                class="w-full space-y-4 rounded-lg border border-mare-600/20 bg-mare-500/5 p-4 text-sm leading-6 text-zinc-700 sm:p-5"
            >
                <div class="max-w-3xl">
                    <h3 id="matrix-guide-title" class="text-base font-semibold text-zinc-900">
                        Come usare i listini nella Matrice
                    </h3>
                    <p class="mt-1">
                        Scegli un <strong>Codice stampa</strong>. Ogni riga abbina una tecnica a una posizione, per
                        esempio serigrafia sul fronte. Se manca una combinazione, usa
                        <strong>Gestisci combinazioni</strong>.
                    </p>
                    <p class="mt-2">
                        Per una sola riga premi <strong>Apri</strong>. Per più righe spunta le caselle oppure usa
                        <strong>Seleziona per tecnica</strong>. Controlla il numero di combinazioni selezionate prima di
                        procedere.
                    </p>
                </div>
                <div class="grid gap-4 border-t border-mare-600/15 pt-4 lg:grid-cols-3">
                    <div>
                        <h4 class="font-semibold text-zinc-900">Assegnare un listino</h4>
                        <p>
                            Scegli il listino e premi <strong>Collega</strong> per una singola riga oppure
                            <strong>Assegna listino</strong> per la selezione. Le modifiche future al listino
                            aggiorneranno tutte le righe collegate.
                        </p>
                        <p class="mt-2">
                            Se il listino non esiste ancora, spunta le righe e premi
                            <strong>Crea e assegna nuovo listino</strong>.
                        </p>
                    </div>
                    <div>
                        <h4 class="font-semibold text-zinc-900">Copiare i prezzi</h4>
                        <p>
                            Scegli il listino di partenza e premi <strong>Copia prezzi</strong>. Ogni riga riceve una
                            copia indipendente e perde l’eventuale collegamento precedente. Puoi poi modificarla con
                            <strong>Apri</strong>.
                        </p>
                    </div>
                    <div>
                        <h4 class="font-semibold text-zinc-900">Scollegare un listino</h4>
                        <p>
                            Per conservare gli importi attuali, apri la riga e premi
                            <strong>Scollega mantenendo i prezzi</strong>. Per più righe usa
                            <strong>Scollega listino</strong>. Il comando compare solo se tutte le righe selezionate
                            sono collegate.
                        </p>
                    </div>
                </div>
                <PrintPricingGuide>
                    Se assegni o copi un listino con 9 scaglioni compilati su 10 attivi a tre righe, di cui una già
                    incompleta, l’avviso conta le due che perderanno la disponibilità per tutte le quantità.
                </PrintPricingGuide>
                <p class="rounded-md bg-white p-3">
                    <strong>Prima di confermare.</strong> Assegnare un listino o copiarne i prezzi sostituisce prezzi
                    per pezzo, impianti e minimo garantito delle righe scelte. Se vuoi cambiare solo il prezzo del
                    retro, scollega prima quella riga e poi riaprila. Il fronte resterà collegato.
                </p>
            </section>
        </header>

        <Alert v-if="!activeTiers.length" tone="warning">
            <p>
                Nessuno scaglione attivo: definisci gli
                <Link :href="base + '/tiers'" class="font-medium underline">scaglioni di quantità</Link> prima di
                inserire i prezzi.
            </p>
        </Alert>

        <section
            v-if="!library && editing === null && selected"
            class="overflow-hidden rounded-xl border border-zinc-200 bg-white shadow-xs"
        >
            <header class="flex flex-wrap items-center justify-between gap-3 border-b border-zinc-100 px-5 py-4">
                <div class="min-w-0">
                    <h2 class="text-sm font-semibold text-zinc-900">
                        <span class="mr-1.5 rounded-md bg-zinc-100 px-1.5 py-0.5 font-mono text-xs">{{
                            selected.code
                        }}</span>
                        {{ selected.name }}
                    </h2>
                    <p class="mt-1 text-xs text-zinc-500">
                        Importi in {{ currency }}, {{ priceMode === 'inclusive' ? 'IVA inclusa' : 'IVA esclusa' }}.
                    </p>
                </div>
            </header>
            <PrintBatch
                v-if="can('products.write') && combinations.length"
                :key="selectedCode"
                :tiers="tiers"
                :tier-version="tierVersion"
                :available-ids="availableIds"
                v-model="checked"
                :code="selectedCode"
                :types="types"
                :lists="lists"
                :rows="combinations"
                :currency="currency"
                :mode="priceMode"
                @create="newBatchList"
            />
            <div v-if="!combinations.length" class="grid justify-items-center gap-3 px-6 py-14 text-center">
                <span class="grid size-12 place-items-center rounded-full bg-zinc-100 text-zinc-500">
                    <Icon name="card" />
                </span>
                <p class="max-w-sm text-sm text-zinc-600">
                    Nessuna lavorazione per questo codice.
                    <span v-if="can('products.write')"
                        >Apri <strong>Gestisci combinazioni</strong> per abbinare posizioni e tecniche di stampa.</span
                    >
                </p>
            </div>
            <div v-else class="overflow-x-auto">
                <table class="w-full text-sm">
                    <caption class="sr-only">
                        Listino per codice stampa
                    </caption>
                    <thead>
                        <tr class="text-left text-xs text-zinc-500">
                            <th scope="col" class="px-5 py-2.5 font-medium">Tecnica</th>
                            <th scope="col" class="px-4 py-2.5 font-medium">Prezzi</th>
                            <th scope="col" class="px-4 py-2.5 text-right font-medium">A partire da</th>
                            <th scope="col" class="px-4 py-2.5 font-medium">Listino</th>
                            <th scope="col" class="px-5 py-2.5"><span class="sr-only">Azioni</span></th>
                        </tr>
                    </thead>
                    <tbody v-for="group in groups" :key="group.id" class="border-t border-zinc-200">
                        <tr class="bg-zinc-50/80">
                            <th colspan="5" scope="colgroup" class="px-5 py-2 text-left">
                                <span class="flex items-center gap-3">
                                    <span
                                        class="relative grid size-9 shrink-0 place-items-center overflow-hidden rounded-lg bg-white ring-1 ring-zinc-200"
                                    >
                                        <img
                                            v-if="positionImage(group.position?.image)"
                                            loading="lazy"
                                            decoding="async"
                                            :src="positionImage(group.position?.image)"
                                            alt=""
                                            class="absolute inset-0 size-full object-contain p-0.5"
                                        />
                                        <Icon v-else name="columns" size="md" class="text-zinc-300" />
                                    </span>
                                    <span class="font-semibold text-zinc-900">{{ group.name }}</span>
                                    <span class="text-xs font-normal text-zinc-500"
                                        >{{ group.rows.length }}
                                        {{ group.rows.length === 1 ? 'lavorazione' : 'lavorazioni' }}</span
                                    >
                                </span>
                            </th>
                        </tr>
                        <tr
                            v-for="c in group.rows"
                            :key="c.id"
                            class="border-t border-zinc-100 transition-colors hover:bg-zinc-50"
                        >
                            <th scope="row" class="py-2.5 pr-4 pl-17 text-left font-medium text-zinc-800">
                                <input
                                    v-if="can('products.write')"
                                    v-model="checked"
                                    class="mr-2"
                                    type="checkbox"
                                    :aria-label="c.technique + ' · ' + c.position"
                                    :value="c.id"
                                />
                                {{ c.technique }}
                            </th>
                            <td class="px-4 py-2.5">
                                <span class="flex items-center gap-2 text-xs text-zinc-500 tabular-nums">
                                    <span class="h-1.5 w-16 overflow-hidden rounded-full bg-zinc-100">
                                        <span
                                            class="block h-full rounded-full"
                                            :class="complete(c) ? 'bg-mare-600' : 'bg-sabbia-700'"
                                            :style="{
                                                width:
                                                    (activeTiers.length
                                                        ? (filledRates(c) / activeTiers.length) * 100
                                                        : 0) + '%',
                                            }"
                                        />
                                    </span>
                                    {{ filledRates(c) }}/{{ activeTiers.length }}
                                </span>
                            </td>
                            <td class="px-4 py-2.5 text-right font-medium text-zinc-900 tabular-nums">
                                {{ startingPrice(c) || '—' }}
                            </td>
                            <td class="px-4 py-2.5">
                                <span v-if="c.list_id" class="mr-2 font-medium">{{
                                    lists.find((l) => l.id === c.list_id)?.code
                                }}</span>
                                <Badge dot :variant="!c.active ? 'secondary' : complete(c) ? 'primary' : 'sabbia'">{{
                                    !c.active ? 'Inattivo' : complete(c) ? 'Completo' : 'Da completare'
                                }}</Badge>
                            </td>
                            <td class="px-5 py-2 text-right">
                                <Button variant="secondary" size="sm" @click="edit(c)">Apri</Button>
                            </td>
                        </tr>
                    </tbody>
                </table>
            </div>
        </section>

        <section v-if="editing !== null" class="rounded-xl border border-zinc-200 bg-white shadow-xs">
            <header class="flex flex-wrap items-center justify-between gap-3 border-b border-zinc-100 px-5 py-4">
                <div>
                    <p class="text-xs font-medium tracking-wide text-zinc-500 uppercase">
                        {{ library ? 'Listino condiviso' : 'Prezzi della lavorazione' }}
                    </p>
                    <h2 class="text-sm font-semibold text-zinc-900">
                        {{
                            library
                                ? currentList?.code || 'Nuovo listino'
                                : editingCombination
                                  ? editingCombination.technique + ' · ' + editingCombination.position
                                  : selected?.code + ' · ' + selected?.name
                        }}
                    </h2>
                </div>
                <Button variant="secondary" size="sm" icon="close" aria-label="Chiudi listino" @click="closeEditor" />
            </header>
            <form class="space-y-6 p-5" @submit.prevent="save">
                <fieldset class="space-y-6" :disabled="!can('products.write')">
                    <div v-if="library" class="grid gap-4 sm:grid-cols-2">
                        <ModelInput id="list-code" v-model="form.code" label="Codice listino" maxlength="64" required />
                        <ModelInput id="list-name" v-model="form.name" label="Descrizione" maxlength="120" required />
                        <details
                            v-if="currentList?.links.length"
                            class="col-span-full rounded-lg bg-sabbia-200/40 p-3 text-sm"
                        >
                            <summary class="cursor-pointer">
                                La modifica aggiornerà {{ currentList.links.length }} combinazioni. Visualizza elenco
                            </summary>
                            <p v-for="link in currentList.links" :key="link.id">{{ link.label }}</p>
                        </details>
                    </div>
                    <div v-else-if="editing && lists.length" class="space-y-3 rounded-lg bg-zinc-50 p-4 text-sm">
                        <p v-if="currentList">
                            Collegato a <strong>{{ currentList.code }} · {{ currentList.name }}</strong>. Per modificare
                            solo questa lavorazione scollega il listino.
                        </p>
                        <div class="flex flex-wrap items-end gap-2">
                            <FormSelect
                                id="list-source"
                                label="Listino condiviso"
                                :model-value="String(target)"
                                :options="[
                                    { value: '0', label: 'Scegli listino' },
                                    ...lists.map((l) => ({ value: String(l.id), label: l.code + ' · ' + l.name })),
                                ]"
                                @update:model-value="target = Number($event)"
                            />
                            <Button :disabled="!source || assignment.processing" @click="assign('link')"
                                >Collega</Button
                            >
                            <Button
                                variant="secondary"
                                :disabled="!source || assignment.processing"
                                @click="assign('copy')"
                                >Copia prezzi</Button
                            >
                            <Button
                                v-if="currentList"
                                variant="secondary"
                                :disabled="assignment.processing"
                                @click="assign('detach')"
                                >Scollega mantenendo i prezzi</Button
                            >
                        </div>
                        <Alert v-if="Object.keys(assignment.errors).length" tone="error">{{
                            Object.values(assignment.errors).join(' ')
                        }}</Alert>
                    </div>
                    <fieldset :disabled="!!editingCombination?.list_id" class="space-y-6">
                        <div>
                            <div class="mb-2 flex flex-wrap items-baseline justify-between gap-2">
                                <h3 class="text-sm font-semibold text-zinc-900">Prezzi per scaglione</h3>
                                <p class="text-xs text-zinc-500">
                                    Importi in {{ currency }},
                                    {{ priceMode === 'inclusive' ? 'IVA inclusa' : 'IVA esclusa' }}. L’impianto si
                                    applica una volta per lavorazione.
                                </p>
                            </div>
                            <PrintRateTools
                                v-if="can('products.write') && !editingCombination?.list_id"
                                v-model="form.rates"
                                :ranges="ranges"
                            />
                            <div class="overflow-x-auto rounded-lg border border-zinc-200">
                                <table class="w-full text-sm">
                                    <thead class="bg-zinc-50 text-left text-xs text-zinc-500">
                                        <tr>
                                            <th scope="col" class="px-4 py-2.5 font-medium">Quantità (pezzi)</th>
                                            <th scope="col" class="px-4 py-2.5 font-medium">Prezzo per pezzo</th>
                                            <th scope="col" class="px-4 py-2.5 font-medium">Impianto</th>
                                        </tr>
                                    </thead>
                                    <tbody class="divide-y divide-zinc-100">
                                        <tr
                                            v-for="(rate, i) in form.rates"
                                            :key="rate.tier_id"
                                            :class="{ 'bg-zinc-50/60 text-zinc-500': !tiers[i]?.active }"
                                        >
                                            <th scope="row" class="px-4 py-2 text-left font-medium whitespace-nowrap">
                                                <span class="tabular-nums">{{ ranges.get(rate.tier_id) }}</span>
                                                <Badge v-if="!tiers[i]?.active" variant="secondary" class="ml-2"
                                                    >Inattivo</Badge
                                                >
                                            </th>
                                            <td class="px-4 py-2">
                                                <label class="relative block max-w-40">
                                                    <span class="sr-only">Prezzo da {{ tiers[i]?.minimum }} pezzi</span>
                                                    <input
                                                        :id="'print-unit-' + rate.tier_id"
                                                        v-model="rate.unit"
                                                        inputmode="decimal"
                                                        placeholder="0,00"
                                                        :aria-invalid="
                                                            form.errors[`rates.${i}.unit`] ? true : undefined
                                                        "
                                                        class="form-field h-9 pr-12 text-right tabular-nums"
                                                    />
                                                    <span
                                                        class="pointer-events-none absolute inset-y-0 right-3 grid place-items-center text-xs text-zinc-400"
                                                        >{{ currency }}</span
                                                    >
                                                </label>
                                            </td>
                                            <td class="px-4 py-2">
                                                <label class="relative block max-w-40">
                                                    <span class="sr-only"
                                                        >Impianto da {{ tiers[i]?.minimum }} pezzi</span
                                                    >
                                                    <input
                                                        :id="'print-setup-' + rate.tier_id"
                                                        v-model="rate.setup"
                                                        inputmode="decimal"
                                                        placeholder="0,00"
                                                        :aria-invalid="
                                                            form.errors[`rates.${i}.setup`] ? true : undefined
                                                        "
                                                        class="form-field h-9 pr-12 text-right tabular-nums"
                                                    />
                                                    <span
                                                        class="pointer-events-none absolute inset-y-0 right-3 grid place-items-center text-xs text-zinc-400"
                                                        >{{ currency }}</span
                                                    >
                                                </label>
                                            </td>
                                        </tr>
                                    </tbody>
                                </table>
                            </div>
                        </div>

                        <div class="rounded-lg bg-zinc-50 p-4 ring-1 ring-zinc-200">
                            <h3 class="text-sm font-semibold text-zinc-900">Minimo garantito</h3>
                            <p class="mb-3 text-xs text-zinc-500">
                                Sotto questa quantità il minimo si applica solo se aumenta il costo di stampa e il
                                totale con impianto.
                            </p>
                            <div class="grid gap-4 sm:grid-cols-2">
                                <ModelInput
                                    id="print-guaranteed-quantity"
                                    label="Sotto i pezzi"
                                    v-model="form.guaranteed_quantity"
                                    type="number"
                                    min="0"
                                    max="999999"
                                    required
                                />
                                <ModelInput
                                    id="print-guaranteed"
                                    :label="'Importo minimo (' + currency + ')'"
                                    v-model="form.guaranteed"
                                    inputmode="decimal"
                                    placeholder="0,00"
                                />
                            </div>
                        </div>
                    </fieldset>
                    <label
                        v-if="!library && !editingCombination?.list_id"
                        class="flex cursor-pointer items-start gap-3 rounded-lg border border-zinc-200 px-3 py-2.5 hover:bg-zinc-50"
                    >
                        <FormCheckbox v-model="form.active" class="mt-0.5" />
                        <span class="grid text-sm"
                            ><span class="font-medium text-zinc-900">Lavorazione attiva</span
                            ><span class="text-zinc-500"
                                >Proposta ai clienti quando tutti i prezzi sono completi.</span
                            ></span
                        >
                    </label>
                </fieldset>
                <Alert v-if="Object.keys(form.errors).length" tone="error">
                    <p v-for="(message, key) in form.errors" :key="key">{{ message }}</p>
                </Alert>
                <div class="flex gap-2 border-t border-zinc-100 pt-4">
                    <Button
                        v-if="can('products.write') && !editingCombination?.list_id"
                        type="submit"
                        icon="check"
                        :disabled="form.processing"
                        >Salva listino</Button
                    ><Button variant="secondary" @click="closeEditor">Chiudi</Button>
                </div>
            </form>
        </section>
    </div>
</template>
