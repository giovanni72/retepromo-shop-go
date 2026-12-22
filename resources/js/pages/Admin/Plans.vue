<script setup lang="ts">
import { Head, router } from '@inertiajs/vue3';
import { computed, ref } from 'vue';
import Button from '../../components/Button.vue';
import FormSwitch from '../../components/FormSwitch.vue';
import Alert from '../../components/Alert.vue';
import PlanDetail from '../../components/admin/PlanDetail.vue';
import PlanOverview from '../../components/admin/PlanOverview.vue';
import PlanPrice from '../../components/admin/PlanPrice.vue';
import PlanTree from '../../components/admin/PlanTree.vue';
import {
    euro,
    modes,
    periods,
    planFilters,
    planSummary,
    resources,
    type Draft,
    type Period,
    type Plan,
    type PlanFilter,
    type PlanSettings,
    type Prices,
    type Revision,
} from '../../composables/subscriptionPlans';
import { jsonRequest } from '../../types/requests';

const props = defineProps<{
    plans: Plan[];
    templates: Record<string, Draft>;
    labels: Record<string, string>;
    available: Record<string, boolean>;
    settings: PlanSettings;
    floor: number;
}>();
const tabs = ['Generale', 'Prezzi e prova', 'Limiti', 'Moduli ed extra', 'Anteprima'];
const tab = ref(0),
    search = ref(''),
    filter = ref<PlanFilter>('active'),
    code = ref(''),
    password = ref(''),
    error = ref(''),
    notice = ref(''),
    busy = ref(false);
const screen = ref<'overview' | 'detail' | 'edit' | 'publish' | 'settings'>('overview');
const section = ref<'' | 'history' | 'archive'>('');
const editingId = ref<number>();
const editing = computed(() => props.plans.find((p) => p.id === editingId.value));
const draft = ref<Draft>();
const terms = computed(() => draft.value!.terms);
const settings = ref({ ...props.settings });
const history = ref<Revision[]>([]);
const packCode = ref('');
const form = ref<HTMLFieldSetElement>();
const pane = ref<HTMLElement>();
const snapshot = ref('');
const draftState = () => JSON.stringify([code.value, draft.value]);
const filtered = computed(() =>
    props.plans.filter(
        (p) =>
            planFilters[filter.value](p) &&
            [p.code, p.draft?.terms.name, p.current?.terms.name]
                .join(' ')
                .toLowerCase()
                .includes(search.value.trim().toLowerCase()),
    ),
);
const treeView = computed(() => {
    if (screen.value === 'overview' || screen.value === 'settings') return screen.value;
    return editing.value ? 'plan' : 'new';
});
const count = (key: PlanFilter) => props.plans.filter(planFilters[key]).length;
const enabledPeriods = computed(() => (Object.keys(periods) as Period[]).filter((k) => terms.value.rates[k]));
const saving = computed(() => {
    const { monthly, annual } = terms.value.rates;
    return monthly?.mode === 'fixed' && annual?.mode === 'fixed' ? monthly.cents * 12 - annual.cents : null;
});
const comparison = computed(() => {
    const before = editing.value?.current ? planSummary(editing.value.current, props.labels) : {};
    const after = planSummary(draft.value!, props.labels);
    return [...new Set([...Object.keys(after), ...Object.keys(before)])].map((key) => ({
        key,
        old: before[key],
        value: after[key],
    }));
});
function change(next: typeof screen.value) {
    screen.value = next;
    section.value = '';
    error.value = '';
    notice.value = '';
    password.value = '';
    tab.value = 0;
    packCode.value = '';
    pane.value?.scrollTo(0, 0);
    window.scrollTo(0, 0);
}
function leave() {
    return (
        screen.value !== 'edit' ||
        draftState() === snapshot.value ||
        window.confirm('Le modifiche alla bozza non sono salvate. Vuoi abbandonarle?')
    );
}
function showOverview() {
    if (leave()) change('overview');
}
function showSettings() {
    if (!leave()) return;
    settings.value = { ...props.settings };
    change('settings');
}
function showPlan(p: Plan) {
    if (!leave()) return;
    editingId.value = p.id;
    change('detail');
}
function filterBy(value: PlanFilter) {
    filter.value = value;
    search.value = '';
}
function openTemplate(key: string) {
    open(props.templates[key], undefined, 'edit', props.plans.some((p) => p.code === key) ? '' : key);
}
function cancel() {
    if (!leave()) return;
    change(editing.value ? 'detail' : 'overview');
}
function open(source?: Draft, p?: Plan, view: 'edit' | 'publish' = 'edit', initialCode = '') {
    if (!leave()) return;
    editingId.value = p?.id;
    code.value = p?.code ?? initialCode;
    const d: Draft = source
        ? JSON.parse(JSON.stringify(source))
        : {
              visible: false,
              position: 0,
              terms: {
                  name: '',
                  support: '',
                  description: '',
                  trialDays: 0,
                  rates: { monthly: { mode: 'fixed', cents: 0 } },
                  limits: {},
                  packs: {},
                  modules: {},
              },
          };
    const t = d.terms;
    t.packs ??= {};
    t.limits ??= {};
    t.modules = Object.fromEntries(Object.entries(t.modules ?? {}).filter(([id]) => id in props.labels));
    for (const id of Object.keys(resources)) t.limits[id] ??= { value: null, blocking: false, warningPercent: 90 };
    for (const id of Object.keys(props.labels)) t.modules[id] ??= { mode: 'excluded' };
    if (!p) d.visible = false;
    draft.value = d;
    snapshot.value = draftState();
    change(view);
}
function setPeriod(k: Period, mode: string) {
    const t = terms.value;
    if (!mode) delete t.rates[k];
    else t.rates[k] = { mode, cents: 0 };
    for (const b of [...Object.values(t.modules), ...Object.values(t.packs)]) {
        if (!b.prices) continue;
        if (mode) b.prices[k] ??= 0;
        else Reflect.deleteProperty(b.prices, k);
    }
}
function blankPrices() {
    return Object.fromEntries(enabledPeriods.value.map((k) => [k, 0])) as Prices;
}
function addPack() {
    const id = packCode.value.trim();
    if (!/^[a-z][a-z0-9-]{0,62}$/.test(id) || id in terms.value.packs) {
        error.value = 'Usa un codice univoco con lettere minuscole, numeri e trattini.';
        return;
    }
    const resource = ['mediaMiB', 'products', 'admins'].find((key) => terms.value.limits[key].value !== null);
    if (!resource) {
        error.value = 'Imposta un limite finito prima di aggiungere un pacchetto.';
        return;
    }
    terms.value.packs[id] = { resource, units: resource === 'mediaMiB' ? 1024 : 1, prices: blankPrices() };
    packCode.value = '';
    error.value = '';
}
async function revisions(p: Plan) {
    busy.value = true;
    error.value = '';
    try {
        history.value = await jsonRequest<Revision[]>('/admin/plans/history?id=' + p.id);
        section.value = 'history';
    } catch (e) {
        error.value = (e as Error).message;
    } finally {
        busy.value = false;
    }
}
function valid() {
    const invalid = form.value?.querySelector<HTMLInputElement>(':invalid');
    if (invalid) {
        tab.value = Number(invalid.closest('[data-tab]')?.getAttribute('data-tab') ?? 0);
        error.value = 'Verifica il campo ' + (invalid.labels?.[0]?.textContent?.trim() ?? 'evidenziato');
        requestAnimationFrame(() => invalid.reportValidity());
        return false;
    }
    if (screen.value === 'edit' && !enabledPeriods.value.length) {
        tab.value = 1;
        error.value = 'Abilita almeno una periodicità.';
        return false;
    }
    if (screen.value === 'edit') {
        for (const k of enabledPeriods.value) {
            const rate = terms.value.rates[k]!;
            const promo = rate.promotion;
            if (rate.mode === 'fixed' && rate.cents <= 0) {
                tab.value = 1;
                error.value =
                    'Per il canone ' +
                    periods[k].toLowerCase() +
                    ' inserisci un importo positivo o seleziona Gratuito.';
                return false;
            }
            if (promo && (promo.until < promo.from || promo.cents >= rate.cents)) {
                tab.value = 1;
                error.value =
                    'Verifica le date e inserisci un prezzo promozionale inferiore al canone ' +
                    periods[k].toLowerCase() +
                    '.';
                return false;
            }
        }
        for (const [id, b] of Object.entries(terms.value.packs)) {
            if (terms.value.limits[b.resource].value === null) {
                tab.value = 3;
                error.value = 'Il pacchetto ' + id + ' richiede un limite finito per ' + resources[b.resource] + '.';
                return false;
            }
        }
    }
    return true;
}
async function submit(action: 'draft' | 'publish' | 'archive' | 'settings') {
    if (busy.value || !valid()) return;
    busy.value = true;
    error.value = '';
    const p = editing.value;
    try {
        const result = await jsonRequest<{ id?: number; publicPending?: boolean }>('/admin/plans', 'post', {
            action,
            password: password.value,
            version: action === 'settings' ? settings.value.version : (p?.version ?? 0),
            id: p?.id,
            code: p?.code ?? code.value,
            draft: action === 'draft' ? draft.value : undefined,
            settings: action === 'settings' ? settings.value : undefined,
        });
        const outcome = {
            draft: 'Bozza salvata.',
            publish: 'Versione pubblicata.',
            archive: 'Piano archiviato.',
            settings: 'Impostazioni salvate.',
        }[action];
        router.reload({
            only: ['plans', 'settings', 'available'],
            onSuccess: () => {
                if (action !== 'settings') editingId.value = p?.id ?? result?.id;
                settings.value = { ...props.settings };
                change(action === 'settings' ? 'settings' : editing.value ? 'detail' : 'overview');
                filterBy(action === 'archive' ? 'archived' : 'active');
                notice.value = outcome;
                if (result?.publicPending)
                    notice.value +=
                        ' Aggiornamento del sito pubblico in attesa. Il centrale riproverà automaticamente.';
            },
            onFinish: () => {
                busy.value = false;
            },
        });
    } catch (e) {
        error.value = (e as Error).message;
        busy.value = false;
    } finally {
        password.value = '';
    }
}
</script>
<template>
    <Head title="Piani di abbonamento" />
    <div
        class="shop-console -mx-4 -my-4 flex min-h-[calc(100dvh-4rem)] flex-col bg-white text-[13px] sm:-mx-6 sm:-my-6 lg:-mx-8 lg:-my-8 lg:h-[calc(100dvh-4rem)]"
    >
        <header class="flex flex-wrap items-center gap-2 border-b border-zinc-300 bg-zinc-100 px-4 py-2">
            <h1 class="mr-3 text-sm font-semibold text-zinc-950">Piani di abbonamento</h1>
            <label class="min-w-0 grow basis-60 sm:max-w-md">
                <span class="sr-only">Cerca piano</span>
                <input
                    v-model="search"
                    type="search"
                    class="form-field h-8"
                    placeholder="Nome o codice"
                    @keydown.enter="filtered[0] && !busy && showPlan(filtered[0])"
                />
            </label>
            <Button size="sm" class="sm:ml-auto" :disabled="busy" @click="open()">Nuovo piano</Button>
        </header>

        <div class="grid min-h-0 grow lg:grid-cols-[17rem_minmax(0,1fr)]">
            <PlanTree
                v-model:filter="filter"
                class="max-h-72 overflow-y-auto border-b border-zinc-300 bg-zinc-50 lg:max-h-none lg:border-r lg:border-b-0"
                :plans="plans"
                :visible="filtered"
                :view="treeView"
                :selected="editingId"
                :default-plan="props.settings.defaultPlan"
                :disabled="busy"
                @overview="showOverview"
                @settings="showSettings"
                @plan="showPlan"
            />

            <div class="flex min-h-0 min-w-0 flex-col">
                <div ref="pane" class="min-h-0 grow lg:overflow-y-auto">
                    <Alert v-if="notice" tone="success" class="m-4">{{ notice }}</Alert>
                    <Alert v-if="error" tone="error" class="m-4">{{ error }}</Alert>
                    <fieldset ref="form" :disabled="busy" class="plan-form min-w-0">
                        <PlanOverview
                            v-if="screen === 'overview'"
                            :plans="plans"
                            :visible="filtered"
                            :templates="templates"
                            :labels="labels"
                            :available="available"
                            @open="showPlan"
                            @template="openTemplate"
                            @filter="filterBy"
                        />
                        <PlanDetail
                            v-if="screen === 'detail' && editing"
                            v-model:section="section"
                            :plan="editing"
                            :labels="labels"
                            :available="available"
                            :is-default="editing.id === props.settings.defaultPlan"
                            :history="history"
                            @edit="open((editing.draft ?? editing.current)!, editing)"
                            @publish="open(editing.draft!, editing, 'publish')"
                            @duplicate="open($event)"
                            @history="revisions(editing)"
                            @archive="
                                password = '';
                                error = '';
                                section = 'archive';
                            "
                        >
                            <template #archive>
                                <p>
                                    Il piano non sarà più assegnabile. Lo storico e i contratti esistenti saranno
                                    conservati.
                                </p>
                                <div class="mt-3 flex flex-wrap items-end gap-3">
                                    <label class="w-full sm:w-80"
                                        >Password del centrale<input
                                            v-model="password"
                                            type="password"
                                            autocomplete="current-password"
                                            maxlength="1024"
                                            required
                                    /></label>
                                    <Button variant="danger" @click="submit('archive')">Conferma archiviazione</Button>
                                </div>
                            </template>
                        </PlanDetail>
                        <section v-if="screen === 'edit' && draft">
                            <h2 class="border-b border-zinc-300 px-4 py-3">
                                {{ editing ? 'Modifica ' + editing.code : 'Nuova bozza' }}
                            </h2>
                            <nav
                                class="flex flex-wrap gap-x-5 border-b border-zinc-300 bg-zinc-50 px-4"
                                aria-label="Sezioni piano"
                            >
                                <button
                                    v-for="(name, i) in tabs"
                                    :key="name"
                                    type="button"
                                    class="min-h-9 border-b-2 border-transparent font-medium text-zinc-600 hover:text-zinc-900 focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-mare-600 aria-pressed:border-mare-600 aria-pressed:text-mare-800"
                                    :aria-pressed="tab === i"
                                    @click="tab = i"
                                >
                                    {{ name }}
                                </button>
                            </nav>
                            <div v-show="tab === 0" data-tab="0" class="panel fields">
                                <label
                                    >Nome del piano<input v-model.trim="terms.name" required maxlength="160"
                                /></label>
                                <label
                                    >Codice univoco<input
                                        v-model.trim="code"
                                        required
                                        :disabled="!!editing"
                                        pattern="[a-z][a-z0-9\-]{0,62}"
                                        placeholder="es. pro"
                                /></label>
                                <label class="sm:col-span-2"
                                    >Descrizione<textarea v-model="terms.description" rows="3" />
                                </label>
                                <label
                                    >Assistenza<input
                                        v-model="terms.support"
                                        maxlength="500"
                                        placeholder="Es. prioritaria"
                                /></label>
                                <label
                                    >Ordine di visualizzazione<input
                                        v-model.number="draft.position"
                                        required
                                        type="number"
                                        min="0"
                                /></label>
                                <FormSwitch v-model="draft.visible" label="Visibile sul sito alla pubblicazione" />
                                <p>
                                    Un piano privato resta assegnabile dal centrale. Il collegamento alla pagina
                                    pubblica è previsto nella fase 6.
                                </p>
                            </div>
                            <div v-show="tab === 1" data-tab="1" class="panel space-y-4">
                                <label
                                    >Giorni di prova<input
                                        v-model.number="terms.trialDays"
                                        type="number"
                                        min="0"
                                        max="36500"
                                        required
                                /></label>
                                <div v-for="(name, k) in periods" :key="k" class="fields border-t border-zinc-200 pt-4">
                                    <label
                                        >{{ name
                                        }}<select
                                            :value="terms.rates[k]?.mode ?? ''"
                                            @change="setPeriod(k, ($event.target as HTMLSelectElement).value)"
                                        >
                                            <option value="">Disabilitato</option>
                                            <option value="fixed">Prezzo fisso</option>
                                            <option value="free">Gratuito</option>
                                            <option value="quote">Su preventivo</option>
                                        </select></label
                                    >
                                    <template v-if="terms.rates[k]?.mode === 'fixed'">
                                        <PlanPrice
                                            v-model="terms.rates[k]!.cents"
                                            :label="'Canone ' + name.toLowerCase()" />
                                        <Button
                                            variant="secondary"
                                            @click="
                                                terms.rates[k]!.promotion = terms.rates[k]!.promotion
                                                    ? undefined
                                                    : { cents: 0, periods: 1, from: '', until: '' }
                                            "
                                            >{{ terms.rates[k]!.promotion ? 'Rimuovi' : 'Aggiungi' }} promozione
                                            {{ name.toLowerCase() }}</Button
                                        >
                                        <template v-if="terms.rates[k]!.promotion">
                                            <PlanPrice
                                                v-model="terms.rates[k]!.promotion!.cents"
                                                label="Prezzo promozionale"
                                            />
                                            <label
                                                >Adesione dal<input
                                                    v-model="terms.rates[k]!.promotion!.from"
                                                    type="date"
                                                    required
                                            /></label>
                                            <label
                                                >Adesione fino al<input
                                                    v-model="terms.rates[k]!.promotion!.until"
                                                    type="date"
                                                    required
                                            /></label>
                                            <label
                                                >Periodi scontati<input
                                                    v-model.number="terms.rates[k]!.promotion!.periods"
                                                    type="number"
                                                    min="1"
                                                    required
                                            /></label> </template
                                    ></template>
                                </div>
                            </div>
                            <div v-show="tab === 2" data-tab="2" class="panel space-y-4">
                                <p>
                                    1 GiB = 1.024 MiB. Le immagini condivise del catalogo centrale sono escluse dalla
                                    quota privata.
                                </p>
                                <div
                                    v-for="(l, id) in terms.limits"
                                    :key="id"
                                    class="grid items-end gap-3 border-t border-zinc-200 pt-3 sm:grid-cols-2 lg:grid-cols-4"
                                >
                                    <div>
                                        <strong>{{ resources[id] }}</strong
                                        ><label class="flex items-center gap-2"
                                            ><input
                                                type="checkbox"
                                                :checked="l.value === null"
                                                @change="l.value = l.value === null ? 1 : null"
                                            />
                                            Illimitato</label
                                        >
                                    </div>
                                    <label v-if="l.value !== null"
                                        >Limite {{ resources[id]
                                        }}<input
                                            v-model.number="l.value"
                                            type="number"
                                            required
                                            min="1"
                                            :max="id === 'mediaMiB' ? 100000000 : undefined"
                                    /></label>
                                    <label
                                        >Avviso (%)<input
                                            v-model.number="l.warningPercent"
                                            type="number"
                                            required
                                            min="0"
                                            max="100"
                                    /></label>
                                    <FormSwitch v-model="l.blocking" label="Bloccante" />
                                </div>
                            </div>
                            <div v-show="tab === 3" data-tab="3" class="panel space-y-4">
                                <p>
                                    Configuratore e Catalogo centrale insieme richiedono almeno
                                    {{ euro(props.settings.minimumCents) }} al mese. Le disponibilità riguardano il
                                    centrale attuale.
                                </p>
                                <div
                                    v-for="(m, id) in terms.modules"
                                    :key="id"
                                    class="fields border-t border-zinc-200 pt-3"
                                >
                                    <div>
                                        <strong>{{ labels[id] ?? id }}</strong>
                                        <p :class="available[id] ? 'text-mare-800' : 'text-amber-800'">
                                            {{ available[id] ? 'Disponibile' : 'Non assegnabile al momento' }}
                                        </p>
                                        <p v-if="id === 'central-catalog'">
                                            Richiede catalogo condivisibile e autorizzazione ai prodotti.
                                        </p>
                                        <p v-if="id === 'stripe' || id === 'payment-paypal'">
                                            Il commerciante configura le credenziali prima degli incassi.
                                        </p>
                                    </div>
                                    <label
                                        >Accesso {{ labels[id]
                                        }}<select
                                            v-model="m.mode"
                                            @change="m.prices = m.mode === 'extra' ? blankPrices() : undefined"
                                        >
                                            <option v-for="(label, mode) in modes" :key="mode" :value="mode">
                                                {{ label }}
                                            </option>
                                        </select></label
                                    >
                                    <template v-if="m.prices"
                                        ><PlanPrice
                                            v-for="k in enabledPeriods"
                                            :key="k"
                                            v-model="m.prices[k]"
                                            :label="periods[k] + ' · ' + labels[id]"
                                    /></template>
                                </div>
                                <h2>Pacchetti aggiuntivi</h2>
                                <div v-for="(b, id) in terms.packs" :key="id" class="fields">
                                    <strong>{{ id }}</strong
                                    ><Button variant="danger-text" @click="delete terms.packs[id]"
                                        >Rimuovi pacchetto</Button
                                    >
                                    <label
                                        >Risorsa<select v-model="b.resource">
                                            <option
                                                v-for="(label, key) in resources"
                                                :key="key"
                                                :value="key"
                                                :disabled="terms.limits[key].value === null"
                                            >
                                                {{ label }}
                                            </option>
                                        </select></label
                                    >
                                    <label
                                        >Quantità aggiuntiva<input
                                            type="number"
                                            min="1"
                                            v-model.number="b.units"
                                            required
                                    /></label>
                                    <PlanPrice
                                        v-for="k in enabledPeriods"
                                        :key="k"
                                        v-model="b.prices[k]"
                                        :label="periods[k] + ' · ' + id"
                                    />
                                </div>
                                <div class="flex flex-wrap items-end gap-3">
                                    <label
                                        >Codice pacchetto<input
                                            v-model="packCode"
                                            placeholder="es. spazio-10gb" /></label
                                    ><Button variant="secondary" @click="addPack">Aggiungi pacchetto</Button>
                                </div>
                            </div>
                        </section>
                        <section
                            v-if="screen === 'publish' || (screen === 'edit' && tab === 4)"
                            class="panel space-y-3"
                        >
                            <h2>
                                {{ screen === 'publish' ? 'Conferma pubblicazione' : 'Anteprima' }} · {{ terms.name }}
                            </h2>
                            <p v-if="saving !== null">
                                Equivalente mensile {{ euro(terms.rates.annual!.cents / 12) }} ·
                                {{ saving >= 0 ? 'Risparmio' : 'Maggior costo' }} annuo {{ euro(Math.abs(saving)) }}
                            </p>
                            <p v-if="editing?.current">
                                I contratti esistenti conservano la versione concordata. Il numero di negozi associati a
                                ciascuna versione è nello storico.
                            </p>
                            <div class="comparison bg-zinc-50 font-semibold">
                                <span>Voce</span><span>Pubblicato</span><span>Bozza</span>
                            </div>
                            <div
                                v-for="row in comparison"
                                :key="row.key"
                                class="comparison"
                                :class="row.old !== row.value ? 'bg-mare-500/10' : ''"
                            >
                                <strong>{{ row.key }}</strong><span>{{ row.old || '—' }}</span
                                ><span>{{ row.value || '—' }}</span>
                            </div>
                        </section>
                        <section v-if="screen === 'settings'" class="panel space-y-4">
                            <h2>Impostazioni del listino</h2>
                            <div class="fields">
                                <label
                                    >Piano predefinito<select v-model="settings.defaultPlan">
                                        <option :value="null">Nessuna preselezione</option>
                                        <option
                                            v-for="p in plans.filter((p) => p.current && !p.archived)"
                                            :key="p.id"
                                            :value="p.id"
                                        >
                                            {{ p.current!.terms.name }} · {{ p.code }}
                                        </option>
                                    </select></label
                                >
                                <PlanPrice
                                    v-model="settings.minimumCents"
                                    label="Minimo mensile configuratore e catalogo"
                                />
                            </div>
                            <p>
                                Soglia minima {{ euro(floor) }} al mese. Il minimo annuo applicato sarà
                                {{ euro(settings.minimumCents * 12) }}. Un aumento incompatibile con un piano pubblicato
                                viene respinto.
                            </p>
                        </section>
                        <div
                            v-if="screen === 'edit'"
                            class="flex max-w-4xl flex-wrap justify-end gap-2 border-t border-zinc-200 px-4 py-3"
                        >
                            <Button variant="text" class="mr-auto" @click="cancel">Annulla</Button>
                            <Button variant="secondary" @click="tab = 4">Confronta</Button>
                            <Button @click="submit('draft')">Salva bozza</Button>
                        </div>
                        <div
                            v-if="screen === 'publish' || screen === 'settings'"
                            class="flex max-w-4xl flex-wrap items-end gap-3 border-t border-zinc-200 px-4 py-4"
                        >
                            <label class="w-full sm:w-80"
                                >Password del centrale<input
                                    v-model="password"
                                    type="password"
                                    autocomplete="current-password"
                                    maxlength="1024"
                                    required
                            /></label>
                            <Button @click="submit(screen)">{{
                                screen === 'publish' ? 'Pubblica versione' : 'Salva impostazioni'
                            }}</Button>
                            <Button v-if="screen === 'publish'" variant="secondary" @click="cancel">Annulla</Button>
                        </div>
                    </fieldset>
                </div>
            </div>
        </div>

        <footer class="flex flex-wrap gap-x-5 gap-y-0.5 bg-mare-600 px-4 py-1 text-xs text-white tabular-nums">
            <span>{{ count('published') }} pubblicati, {{ count('draft') }} con bozza</span>
            <span>{{ count('archived') }} archiviati</span>
            <span>Importi in euro per negozio, IVA esclusa</span>
        </footer>
    </div>
</template>
<style scoped>
@reference "../../../css/app.css";
.panel {
    @apply max-w-4xl min-w-0 p-4;
    overflow-wrap: anywhere;
}
.fields {
    @apply grid gap-4 sm:grid-cols-2;
}
.comparison {
    @apply mb-0 grid grid-cols-3 gap-2 border-b border-zinc-200 px-2 py-2 text-xs sm:text-[13px];
}
.plan-form :deep(label) {
    @apply min-w-0 text-[13px] font-medium;
}
.plan-form :deep(input:not([type='checkbox'])),
.plan-form select,
.plan-form textarea {
    @apply form-field mt-1 block min-w-0 font-normal;
}
.plan-form textarea {
    @apply h-auto py-2;
}
.plan-form h2 {
    @apply text-base font-semibold text-zinc-950;
}
</style>
