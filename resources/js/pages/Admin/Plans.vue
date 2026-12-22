<script setup lang="ts">
import { Head, router } from '@inertiajs/vue3';
import { computed, ref } from 'vue';
import PageHeader from '../../components/PageHeader.vue';
import Button from '../../components/Button.vue';
import FormSwitch from '../../components/FormSwitch.vue';
import Alert from '../../components/Alert.vue';
import PlanPrice from '../../components/admin/PlanPrice.vue';
import { jsonRequest } from '../../types/requests';

const periods = { monthly: 'Mensile', annual: 'Annuale' };
type Period = keyof typeof periods;
type Prices = Record<Period, number>;
type Rate = {
    mode: string;
    cents: number;
    promotion?: { from: string; until: string; periods: number; cents: number };
};
type Limit = { value: number | null; blocking: boolean; warningPercent: number };
type Pack = { resource: string; units: number; prices: Prices };
type Terms = {
    features?: Record<string, boolean>;
    name: string;
    description: string;
    support: string;
    trialDays: number;
    rates: Partial<Record<Period, Rate>>;
    limits: Record<string, Limit>;
    modules: Record<string, { mode: string; prices?: Prices }>;
    packs: Record<string, Pack>;
};
type Draft = { terms: Terms; visible: boolean; position: number };
type Plan = {
    id: number;
    code: string;
    version: number;
    published: number;
    archived: boolean;
    current: Draft | null;
    draft: Draft | null;
};
type Revision = Draft & { stores: number; revision: number; publishedAt: string; publishedBy: number };
type Settings = { minimumCents: number; defaultPlan: number | null; version: number };
const props = defineProps<{
    plans: Plan[];
    templates: Record<string, Draft>;
    labels: Record<string, string>;
    available: Record<string, boolean>;
    settings: Settings;
    floor: number;
}>();
const resources: Record<string, string> = {
    products: 'Prodotti',
    admins: 'Amministratori',
    mediaMiB: 'Spazio privato (MiB)',
};
const modes: Record<string, string> = { included: 'Incluso', extra: 'Extra', excluded: 'Escluso' };
const tabs = ['Generale', 'Prezzi e prova', 'Limiti', 'Moduli ed extra', 'Anteprima'];
const tab = ref(0),
    search = ref(''),
    filter = ref('active'),
    code = ref(''),
    password = ref(''),
    error = ref(''),
    notice = ref(''),
    busy = ref(false);
const screen = ref<'list' | 'edit' | 'publish' | 'archive' | 'settings' | 'history'>('list');
const editing = ref<Plan>();
const draft = ref<Draft>();
const terms = computed(() => draft.value!.terms);
const settings = ref({ ...props.settings });
const history = ref<Revision[]>([]);
const packCode = ref('');
const form = ref<HTMLFieldSetElement>();
const euro = (c: number) => new Intl.NumberFormat('it-IT', { style: 'currency', currency: 'EUR' }).format(c / 100);
const price = (r?: Rate) =>
    !r ? 'Disabilitato' : r.mode === 'quote' ? 'Su preventivo' : r.mode === 'free' ? 'Gratuito' : euro(r.cents);
const filtered = computed(() =>
    props.plans.filter((p) => {
        if (
            (filter.value === 'active' && p.archived) ||
            (filter.value === 'archived' && !p.archived) ||
            (filter.value === 'draft' && (!p.draft || p.archived)) ||
            (filter.value === 'published' && (!p.current || p.archived))
        )
            return false;
        return [p.code, p.draft?.terms.name, p.current?.terms.name]
            .join(' ')
            .toLowerCase()
            .includes(search.value.trim().toLowerCase());
    }),
);
const enabledPeriods = computed(() => (Object.keys(periods) as Period[]).filter((k) => terms.value.rates[k]));
const saving = computed(() => {
    const { monthly, annual } = terms.value.rates;
    return monthly?.mode === 'fixed' && annual?.mode === 'fixed' ? monthly.cents * 12 - annual.cents : null;
});
function summary(d: Draft) {
    const t = d.terms;
    const out: Record<string, string> = {
        Nome: t.name,
        Descrizione: t.description,
        Visibilità: d.visible ? 'Pubblico' : 'Privato',
        Ordine: String(d.position),
        Assistenza: t.support,
        Prova: t.trialDays + ' giorni',
    };
    for (const k of Object.keys(periods) as Period[]) {
        const r = t.rates[k],
            a = r?.promotion;
        out[periods[k]] =
            price(r) +
            (a ? ' · ' + euro(a.cents) + ' per ' + a.periods + ' periodi, adesione ' + a.from + ' – ' + a.until : '');
    }
    for (const [id, l] of Object.entries(t.limits ?? {}))
        out[resources[id] ?? id] =
            l.value === null
                ? 'Illimitato'
                : l.value + ' · ' + (l.blocking ? 'Bloccante' : 'Informativo') + ' · avviso ' + l.warningPercent + '%';
    const extra = (prices?: Prices) =>
        Object.entries(prices ?? {})
            .map(([k, v]) => periods[k as Period] + ' ' + euro(v))
            .join(' / ');
    for (const [id, label] of Object.entries(props.labels)) {
        const m = t.modules?.[id];
        out[label] = m ? (modes[m.mode] + ' ' + extra(m.prices)).trim() : 'Escluso';
    }
    out['Importazioni Koala'] = t.features?.koalaImport === false ? 'Disabilitate' : 'Con il modulo';
    for (const [id, b] of Object.entries(t.packs ?? {}))
        out['Extra ' + id] = b.units + ' ' + resources[b.resource] + ' · ' + extra(b.prices);
    return out;
}
const comparison = computed(() => {
    const before = editing.value?.current ? summary(editing.value.current) : {};
    const after = summary(draft.value!);
    return [...new Set([...Object.keys(after), ...Object.keys(before)])].map((key) => ({
        key,
        old: before[key],
        value: after[key],
    }));
});
function change(next: typeof screen.value) {
    screen.value = next;
    error.value = '';
    notice.value = '';
    password.value = '';
    tab.value = 0;
    packCode.value = '';
    window.scrollTo(0, 0);
}
function open(source?: Draft, p?: Plan, view: 'edit' | 'publish' = 'edit') {
    editing.value = p;
    code.value = p?.code ?? '';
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
    t.modules ??= {};
    for (const id of Object.keys(resources)) t.limits[id] ??= { value: null, blocking: false, warningPercent: 90 };
    for (const id of Object.keys(props.labels)) t.modules[id] ??= { mode: 'excluded' };
    if (!p) d.visible = false;
    draft.value = d;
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
    try {
        history.value = await jsonRequest<Revision[]>('/admin/plans/history?id=' + p.id);
        editing.value = p;
        change('history');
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
        const result = await jsonRequest<{ publicPending?: boolean }>('/admin/plans', 'post', {
            action,
            password: password.value,
            version: action === 'settings' ? settings.value.version : (p?.version ?? 0),
            id: p?.id,
            code: code.value,
            draft: action === 'draft' ? draft.value : undefined,
            settings: action === 'settings' ? settings.value : undefined,
        });
        router.reload({
            only: ['plans', 'settings', 'available'],
            onSuccess: () => {
                change('list');
                filter.value = 'active';
                search.value = '';
                notice.value = {
                    draft: 'Bozza salvata.',
                    publish: 'Versione pubblicata.',
                    archive: 'Piano archiviato.',
                    settings: 'Impostazioni salvate.',
                }[action];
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
    <div class="plans space-y-5">
        <PageHeader
            title="Piani di abbonamento"
            description="Listino del centrale · Importi in euro per negozio, IVA esclusa"
        >
            <template #actions>
                <template v-if="screen === 'list'">
                    <Button
                        variant="secondary"
                        :disabled="busy"
                        @click="
                            settings = { ...props.settings };
                            change('settings');
                        "
                        >Impostazioni</Button
                    >
                    <Button :disabled="busy" @click="open()">Nuovo piano</Button>
                </template>
                <Button v-else variant="secondary" :disabled="busy" @click="change('list')">Torna al listino</Button>
            </template>
        </PageHeader>
        <Alert v-if="notice" tone="success">{{ notice }}</Alert>
        <fieldset ref="form" :disabled="busy" class="min-w-0 space-y-4">
            <template v-if="screen === 'list'">
                <section class="panel flex flex-wrap items-center gap-3">
                    <div class="grow">
                        <h2>Modelli di partenza</h2>
                        <p>Apri un modello, personalizza le condizioni e salva una bozza privata.</p>
                    </div>
                    <Button
                        v-for="(d, key) in templates"
                        :key="key"
                        variant="secondary"
                        @click="
                            open(d);
                            code = plans.some((p) => p.code === key) ? '' : key;
                        "
                        >{{ d.terms.name }} · {{ price(d.terms.rates.monthly) }}</Button
                    >
                </section>
                <div class="flex flex-wrap gap-3">
                    <input
                        v-model="search"
                        type="search"
                        aria-label="Cerca piano"
                        placeholder="Cerca nome o codice"
                        class="flex-1"
                    /><select v-model="filter" aria-label="Stato del piano">
                        <option value="active">In gestione</option>
                        <option value="draft">Con bozza</option>
                        <option value="published">Pubblicati</option>
                        <option value="archived">Archiviati</option>
                    </select>
                </div>
                <p v-if="!filtered.length" class="panel text-center">
                    {{
                        plans.length
                            ? 'Nessun piano corrisponde ai filtri.'
                            : 'Il listino è vuoto. Scegli un modello o crea un nuovo piano.'
                    }}
                </p>
                <section v-for="p in filtered" :key="p.id" class="panel space-y-3">
                    <div class="grid items-start gap-3 sm:grid-cols-2 lg:grid-cols-[2fr_1fr_1fr_2fr]">
                        <div>
                            <h2>{{ (p.current ?? p.draft)!.terms.name }}</h2>
                            <p>
                                {{ p.code }} ·
                                {{
                                    p.archived
                                        ? 'Archiviato'
                                        : p.current
                                          ? 'Versione ' +
                                            p.published +
                                            ' · ' +
                                            (p.current.visible ? 'Pubblico' : 'Privato')
                                          : 'Bozza'
                                }}
                            </p>
                            <strong v-if="p.id === props.settings.defaultPlan" class="text-mare-800"
                                >Predefinito</strong
                            >
                        </div>
                        <div v-for="(label, k) in periods" :key="k">
                            <p>{{ label }}</p>
                            <strong class="text-lg tabular-nums">{{
                                price((p.current ?? p.draft)!.terms.rates[k])
                            }}</strong>
                        </div>
                        <div>
                            <p>Moduli inclusi</p>
                            {{
                                Object.entries((p.current ?? p.draft)!.terms.modules ?? {})
                                    .filter(([, m]) => m.mode === 'included')
                                    .map(([id]) => labels[id] ?? id)
                                    .join(', ') || 'Nessuno'
                            }}
                        </div>
                    </div>
                    <p v-if="p.current && p.draft && !p.archived" class="rounded bg-amber-50 p-2 text-amber-900">
                        Modifiche in bozza · {{ p.draft.terms.name }} · {{ price(p.draft.terms.rates.monthly) }} al mese
                    </p>
                    <div class="flex flex-wrap gap-2 border-t border-zinc-100 pt-3">
                        <template v-if="!p.archived">
                            <Button size="sm" variant="secondary" @click="open((p.draft ?? p.current)!, p)">{{
                                p.draft ? 'Modifica bozza' : 'Nuova revisione'
                            }}</Button>
                            <Button v-if="p.draft" size="sm" @click="open(p.draft, p, 'publish')"
                                >Verifica e pubblica</Button
                            >
                        </template>
                        <Button size="sm" variant="secondary" @click="open((p.draft ?? p.current)!)"
                            >Duplica{{ p.draft && p.current ? ' bozza' : '' }}</Button
                        >
                        <Button v-if="p.published" size="sm" variant="text" @click="revisions(p)">Storico</Button>
                        <Button
                            v-if="!p.archived"
                            size="sm"
                            variant="danger-text"
                            class="sm:ml-auto"
                            @click="
                                editing = p;
                                change('archive');
                            "
                            >Archivia</Button
                        >
                    </div>
                </section>
            </template>
            <section v-if="screen === 'edit' && draft" class="panel space-y-5">
                <h2>{{ editing ? 'Modifica ' + editing.code : 'Nuova bozza' }}</h2>
                <nav class="flex flex-wrap gap-2" aria-label="Sezioni piano">
                    <Button
                        v-for="(name, i) in tabs"
                        :key="name"
                        size="sm"
                        :variant="tab === i ? 'primary' : 'secondary'"
                        :aria-pressed="tab === i"
                        @click="tab = i"
                        >{{ name }}</Button
                    >
                </nav>
                <div v-show="tab === 0" data-tab="0" class="fields">
                    <label>Nome del piano<input v-model.trim="terms.name" required maxlength="160" /></label>
                    <label
                        >Codice univoco<input
                            v-model.trim="code"
                            required
                            :disabled="!!editing"
                            pattern="[a-z][a-z0-9\-]{0,62}"
                            placeholder="es. pro"
                    /></label>
                    <label class="sm:col-span-2">Descrizione<textarea v-model="terms.description" rows="3" /></label>
                    <label
                        >Assistenza<input v-model="terms.support" maxlength="500" placeholder="Es. prioritaria"
                    /></label>
                    <label
                        >Ordine di visualizzazione<input v-model.number="draft.position" required type="number" min="0"
                    /></label>
                    <FormSwitch v-model="draft.visible" label="Visibile sul sito alla pubblicazione" />
                    <p>
                        Un piano privato resta assegnabile dal centrale. Il collegamento alla pagina pubblica è previsto
                        nella fase 6.
                    </p>
                </div>
                <div v-show="tab === 1" data-tab="1" class="space-y-4">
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
                            <PlanPrice v-model="terms.rates[k]!.cents" :label="'Canone ' + name.toLowerCase()" />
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
                                <PlanPrice v-model="terms.rates[k]!.promotion!.cents" label="Prezzo promozionale" />
                                <label
                                    >Adesione dal<input v-model="terms.rates[k]!.promotion!.from" type="date" required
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
                <div v-show="tab === 2" data-tab="2" class="space-y-4">
                    <p>
                        1 GiB = 1.024 MiB. Le immagini condivise del catalogo centrale sono escluse dalla quota privata.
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
                <div v-show="tab === 3" data-tab="3" class="space-y-4">
                    <p>
                        Configuratore e Catalogo centrale insieme richiedono almeno
                        {{ euro(props.settings.minimumCents) }} al mese. Le disponibilità riguardano il centrale
                        attuale.
                    </p>
                    <div v-for="(m, id) in terms.modules" :key="id" class="fields border-t border-zinc-200 pt-3">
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
                                <option v-for="(label, mode) in modes" :key="mode" :value="mode">{{ label }}</option>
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
                    <label v-if="terms.modules['koala-import']"
                        ><input
                            type="checkbox"
                            :checked="terms.features?.koalaImport !== false"
                            @change="
                                terms.features = terms.features?.koalaImport === false ? {} : { koalaImport: false }
                            "
                        />
                        Consenti le importazioni quando Koala è incluso</label
                    >
                    <h2>Pacchetti aggiuntivi</h2>
                    <div v-for="(b, id) in terms.packs" :key="id" class="fields">
                        <strong>{{ id }}</strong
                        ><Button variant="danger-text" @click="delete terms.packs[id]">Rimuovi pacchetto</Button>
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
                            >Quantità aggiuntiva<input type="number" min="1" v-model.number="b.units" required
                        /></label>
                        <PlanPrice
                            v-for="k in enabledPeriods"
                            :key="k"
                            v-model="b.prices[k]"
                            :label="periods[k] + ' · ' + id"
                        />
                    </div>
                    <div class="flex flex-wrap items-end gap-3">
                        <label>Codice pacchetto<input v-model="packCode" placeholder="es. spazio-10gb" /></label
                        ><Button variant="secondary" @click="addPack">Aggiungi pacchetto</Button>
                    </div>
                </div>
            </section>
            <section v-if="screen === 'publish' || (screen === 'edit' && tab === 4)" class="panel space-y-3">
                <h2>{{ screen === 'publish' ? 'Conferma pubblicazione' : 'Anteprima' }} · {{ terms.name }}</h2>
                <p v-if="saving !== null">
                    Equivalente mensile {{ euro(terms.rates.annual!.cents / 12) }} ·
                    {{ saving >= 0 ? 'Risparmio' : 'Maggior costo' }} annuo {{ euro(Math.abs(saving)) }}
                </p>
                <p v-if="editing?.current">
                    I contratti esistenti conservano la versione concordata. Il numero di negozi associati a ciascuna
                    versione è nello storico.
                </p>
                <div class="comparison font-semibold"><span>Voce</span><span>Pubblicato</span><span>Bozza</span></div>
                <div
                    v-for="row in comparison"
                    :key="row.key"
                    class="comparison"
                    :class="row.old !== row.value ? 'bg-mare-500/10' : ''"
                >
                    <strong>{{ row.key }}</strong><span>{{ row.old || '—' }}</span><span>{{ row.value || '—' }}</span>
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
                    <PlanPrice v-model="settings.minimumCents" label="Minimo mensile configuratore e catalogo" />
                </div>
                <p>
                    Soglia minima {{ euro(floor) }} al mese. Il minimo annuo applicato sarà
                    {{ euro(settings.minimumCents * 12) }}. Un aumento incompatibile con un piano pubblicato viene
                    respinto.
                </p>
            </section>
            <section v-if="screen === 'archive'" class="panel">
                <h2>Archivia {{ editing?.code }}</h2>
                <p>Il piano non sarà più assegnabile. Lo storico e i contratti esistenti saranno conservati.</p>
            </section>
            <template v-if="screen === 'history'">
                <h2>Storico · {{ editing?.code }}</h2>
                <details v-for="rev in history" :key="rev.revision" class="panel">
                    <summary class="cursor-pointer font-semibold">
                        Versione {{ rev.revision }} · {{ rev.terms.name }} ·
                        {{ new Date(rev.publishedAt).toLocaleString('it-IT') }} · Operatore {{ rev.publishedBy }} ·
                        Negozi {{ rev.stores }}
                    </summary>
                    <div v-for="(value, label) in summary(rev)" :key="label" class="fields mt-3">
                        <strong>{{ label }}</strong><span>{{ value || '—' }}</span>
                    </div>
                    <Button variant="secondary" class="mt-4" @click="open(rev)">Duplica versione</Button>
                </details>
            </template>
            <Alert v-if="error" tone="error">{{ error }}</Alert>
            <div v-if="screen === 'edit'" class="flex flex-wrap justify-end gap-3">
                <Button variant="secondary" @click="tab = 4">Confronta</Button
                ><Button @click="submit('draft')">Salva bozza</Button>
            </div>
            <div
                v-if="screen === 'publish' || screen === 'archive' || screen === 'settings'"
                class="panel flex flex-wrap items-end gap-3"
            >
                <label
                    >Password del centrale<input
                        v-model="password"
                        type="password"
                        autocomplete="current-password"
                        maxlength="1024"
                        required
                /></label>
                <Button :variant="screen === 'archive' ? 'danger' : 'primary'" @click="submit(screen)">{{
                    screen === 'publish'
                        ? 'Pubblica versione'
                        : screen === 'archive'
                          ? 'Conferma archiviazione'
                          : 'Salva impostazioni'
                }}</Button>
            </div>
        </fieldset>
    </div>
</template>
<style scoped>
@reference "../../../css/app.css";
.panel {
    @apply min-w-0 rounded-xl border border-zinc-200 bg-white p-4 text-sm sm:p-5;
}
.fields {
    @apply grid gap-4 sm:grid-cols-2;
}
.comparison {
    @apply grid grid-cols-3 gap-2 rounded-md p-2 text-xs sm:text-sm;
}
.plans :deep(label) {
    @apply min-w-0 text-sm font-medium;
}
.plans :deep(input:not([type='checkbox'])),
.plans select,
.plans textarea {
    @apply mt-1 block min-h-10 w-full min-w-0 rounded-lg border border-zinc-300 bg-white px-3 py-2 text-sm disabled:bg-zinc-100;
}
.plans h2 {
    @apply text-base font-semibold text-zinc-950;
}
.plans p {
    @apply text-sm;
}
.panel {
    overflow-wrap: anywhere;
}
</style>
