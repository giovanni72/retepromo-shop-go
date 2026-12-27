<script setup lang="ts">
import { computed, ref } from 'vue';
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import {
    analysisLimits,
    analysisProducts,
    needsAnalysis,
    approvedMatches,
    matchTotals,
    nextPassProducts,
    visibleMatches,
    type MatchReview,
    type MatchDecision,
} from '../../types/adminRemo';
import Alert from '../Alert.vue';
import Icon from '../Icon.vue';
import RemoVisionEvidence from './RemoVisionEvidence.vue';
import RemoPassSummary from './RemoPassSummary.vue';

const review = defineModel<MatchReview>({ required: true });
defineProps<{ busy: boolean; failed: boolean; progress: string; analysisError: string }>();
const emit = defineEmits<{
    apply: [rows: MatchDecision[], proceed?: boolean];
    cancel: [];
    next: [];
    retry: [];
    analyse: [ids: number[]];
    pause: [];
}>();
const tr = useInterfaceLanguage({});
const filters = computed(() => review.value.filters);
const session = computed(() => review.value.session);
const nextProducts = computed(() => nextPassProducts(review.value));
const noNewSuggestions = computed(
    () =>
        session.value.enabled &&
        (session.value.passes.length > 0 || review.value.rows.some((row) => row.analysis)) &&
        !review.value.rows.some((row) => row.targets.length || row.analysis?.choice || row.override) &&
        !analysisProducts(review.value.rows).length,
);
const editLabel = computed(() =>
    review.value.printing
        ? tr('Modifica codice stampa', 'Change print code')
        : tr('Modifica categoria', 'Change category'),
);
const editing = ref(0);
const confirming = ref(false);
const paths = computed(() => new Map(review.value.options?.map((c) => [c.id, c.path])));
const unresolved = computed(() => review.value.rows.filter(needsAnalysis));
const analysed = computed(() => review.value.rows.filter((row) => row.analysis && !row.override));
const approved = computed(() => approvedMatches(review.value));
const visible = computed(() => visibleMatches(review.value));
const totals = computed(() => matchTotals(review.value));
function deselectHidden() {
    const shown = new Set(visible.value.map((row) => row.id));
    for (const row of review.value.rows) if (!shown.has(row.id)) row.selected = false;
}
const hiddenSelected = computed(() => approved.value.length - visible.value.filter((row) => row.selected).length);
const pending = computed(() => analysisProducts(visible.value, filters.value.analysisLimit));
const suggestions = computed(() =>
    visible.value.filter((row) => !row.override && (row.targets.length || row.analysis?.choice)),
);
function toggleSuggested() {
    const select = !suggestions.value.every((row) => row.selected);
    for (const row of suggestions.value) row.selected = select;
}
function choose(row: MatchReview['rows'][number], value: number) {
    row.override = value;
    row.selected = Boolean(value || row.targets.length);
    editing.value = 0;
}
</script>
<template>
    <div class="space-y-2 px-1 pb-1">
        <h3 class="font-semibold text-zinc-900">
            {{
                review.printing
                    ? tr('Abbinamento codici stampa', 'Print code matching')
                    : tr('Abbinamento categorie', 'Category matching')
            }}
        </h3>
        <RemoPassSummary :session="session" />
        <p v-if="session.enabled" class="text-xs font-semibold text-mare-800">
            {{ tr('Passaggio :n', 'Pass :n', { n: session.passes.length + 1 }) }} / {{ session.maximum }}
        </p>
        <p v-if="!review.rows.length" class="py-2">
            {{
                review.printing
                    ? tr(
                          'Nessun prodotto senza codice stampa in questo insieme.',
                          'No products without a print code in this scope.',
                      )
                    : tr(
                          'Nessun prodotto senza categoria in questo insieme.',
                          'No uncategorised products in this scope.',
                      )
            }}
        </p>
        <p v-else-if="!review.options?.length" class="py-2">
            {{
                review.printing
                    ? tr(
                          'Serve un codice attivo con almeno una combinazione attiva e prezzi completi.',
                          'Activate a code with at least one active combination and complete prices.',
                      )
                    : tr(
                          'Crea o attiva prima le categorie del catalogo.',
                          'Create or activate catalogue categories first.',
                      )
            }}
        </p>
        <template v-else-if="confirming && !failed">
            <p class="rounded-xl bg-mare-500/10 p-3 leading-relaxed">
                {{
                    review.printing
                        ? tr(
                              'Prodotti da abbinare · :count. Minimo di stampa 1, senza esclusioni. I codici esistenti restano invariati.',
                              'Products to match · :count. Print minimum 1, no exclusions. Existing codes stay unchanged.',
                              { count: approved.length },
                          )
                        : tr(
                              'Prodotti da abbinare · :count. Le categorie già assegnate restano invariate.',
                              'Products to match · :count. Existing assignments stay unchanged.',
                              { count: approved.length },
                          )
                }}
            </p>
            <ul
                v-if="totals.length"
                class="max-h-48 divide-y divide-zinc-100 overflow-y-auto rounded-xl border border-zinc-200 px-3 text-xs"
            >
                <li v-for="total in totals" :key="total.id" class="flex justify-between gap-3 py-1.5">
                    <span>{{ total.path }}</span><strong class="tabular-nums">{{ total.count }}</strong>
                </li>
            </ul>
            <p v-if="hiddenSelected > 0" class="text-xs font-semibold text-amber-900">
                {{
                    tr('Selezionati fuori dal filtro corrente · :n', 'Selected outside the current filter · :n', {
                        n: hiddenSelected,
                    })
                }}
            </p>
            <p v-if="nextProducts.length" class="text-xs text-zinc-700">
                {{
                    tr(
                        'Prodotti da riesaminare nel prossimo passaggio · :n. Remo usa l’AI solo sui casi ancora incerti.',
                        'Products to review in the next pass · :n. Remo uses AI only for unresolved cases.',
                        { n: nextProducts.length },
                    )
                }}
            </p>
            <div class="flex flex-wrap justify-end gap-2">
                <button type="button" class="px-3 py-2" :disabled="busy" @click="confirming = false">
                    {{ tr('Indietro', 'Back') }}
                </button>
                <button
                    type="button"
                    :disabled="busy"
                    class="rounded-xl px-3 py-2 font-semibold disabled:opacity-50"
                    :class="nextProducts.length ? 'border border-mare-700 text-mare-800' : 'bg-mare-800 text-white'"
                    @click="emit('apply', approved)"
                >
                    {{
                        busy
                            ? tr('Elaborazione in corso…', 'Working…')
                            : session.enabled
                              ? tr('Conferma e termina', 'Confirm and finish')
                              : tr('Conferma abbinamenti', 'Confirm matches')
                    }}
                </button>
                <button
                    v-if="nextProducts.length"
                    type="button"
                    class="rounded-xl bg-mare-800 px-3 py-2 font-semibold text-white disabled:opacity-50"
                    :disabled="busy"
                    @click="emit('apply', approved, true)"
                >
                    {{ tr('Conferma e continua', 'Confirm and continue') }}
                </button>
            </div>
        </template>
        <template v-else-if="!failed">
            <p class="text-xs text-zinc-600">
                {{
                    review.printing
                        ? tr(
                              'Solo prodotti senza codice stampa. Controlla le proposte prima di confermare.',
                              'Only products without a print code. Check suggestions before confirming.',
                          )
                        : tr(
                              'Solo prodotti senza categoria. Le proposte selezionate attendono la tua conferma.',
                              'Only uncategorised products. Selected suggestions await your confirmation.',
                          )
                }}
            </p>
            <div class="flex flex-wrap items-center gap-2 text-xs text-zinc-700">
                <label class="flex items-center gap-1.5 font-semibold">
                    <input
                        type="checkbox"
                        v-model="session.enabled"
                        :disabled="busy || !!session.passes.length"
                        class="accent-mare-800"
                    />
                    {{ tr('Classificazione progressiva assistita', 'Assisted progressive classification') }}
                </label>
                <template v-if="session.enabled">
                    <label class="flex items-center gap-1.5">
                        {{ tr('Passaggi massimi', 'Maximum passes') }}
                        <select
                            v-model="session.maximum"
                            class="rounded-lg border border-zinc-200 bg-white p-1"
                            :disabled="busy || !!session.passes.length"
                        >
                            <option v-for="n in [2, 3, 4, 5]" :key="n" :value="n">{{ n }}</option>
                        </select>
                    </label>
                    <label class="flex items-center gap-1.5">
                        <input
                            type="checkbox"
                            v-model="session.preferExamples"
                            :disabled="busy || !!session.passes.length"
                            class="accent-mare-800"
                        />
                        {{
                            tr(
                                'Dai priorità agli esempi confermati in questa sessione',
                                'Prioritise examples confirmed in this session',
                            )
                        }}
                    </label>
                    <p class="w-full">
                        {{
                            tr(
                                'Ogni passaggio richiede conferma. Remo si ferma se non trova nuove proposte.',
                                'Each pass requires confirmation. Remo stops when there are no new suggestions.',
                            )
                        }}
                    </p>
                    <p v-if="noNewSuggestions && !busy" role="status" class="font-semibold text-amber-900">
                        {{
                            tr(
                                'Nessuna nuova proposta. Puoi chiudere o scegliere manualmente.',
                                'No new suggestions. Close or choose manually.',
                            )
                        }}
                    </p>
                </template>
            </div>
            <div
                v-if="pending.length || progress || analysed.length"
                class="flex flex-wrap items-center gap-2 rounded-xl bg-mare-500/5 px-3 py-2 text-xs"
            >
                <template v-if="progress">
                    <span class="flex-1 font-semibold text-mare-800" role="status">{{ progress }}</span>
                    <button
                        type="button"
                        class="rounded-lg border border-mare-700 px-3 py-1.5 text-mare-800"
                        @click="emit('pause')"
                    >
                        {{ tr('Interrompi analisi', 'Stop analysis') }}
                    </button>
                </template>
                <template v-else>
                    <label v-if="pending.length" class="flex flex-wrap items-center gap-1.5">
                        {{ tr('Prodotti per analisi', 'Products per analysis') }}
                        <select
                            v-model="filters.analysisLimit"
                            :disabled="busy"
                            class="rounded-lg border border-zinc-200 bg-white p-1.5"
                        >
                            <option :value="0">{{ tr('Tutti i rimanenti', 'All remaining') }}</option>
                            <option v-for="limit in analysisLimits" :key="limit" :value="limit">{{ limit }}</option>
                        </select>
                    </label>
                    <button
                        v-if="pending.length"
                        type="button"
                        :disabled="busy"
                        class="rounded-lg bg-mare-800 px-3 py-2 font-semibold text-white"
                        @click="emit('analyse', pending)"
                    >
                        {{ tr('Analizza con AI locale', 'Analyse with local AI') }} · {{ pending.length }}
                    </button>
                    <button
                        v-if="analysed.length"
                        class="font-semibold text-mare-800 underline"
                        type="button"
                        @click="
                            filters.status = 'ai';
                            filters.term = '';
                            filters.target = 0;
                        "
                    >
                        {{ tr('Esiti AI', 'AI results') }} · {{ analysed.length }}
                    </button>
                    <span class="min-w-36 flex-1 text-zinc-600">{{
                        tr(
                            'Testo e foto disponibili. Seleziona le proposte AI da applicare.',
                            'Available text and photos. Select AI suggestions to apply.',
                        )
                    }}</span>
                </template>
            </div>
            <Alert v-if="analysisError" tone="error">
                {{ analysisError }}
                <button class="font-semibold underline" type="button" :disabled="busy" @click="emit('retry')">
                    {{ tr('Ricalcola proposte', 'Recalculate suggestions') }}
                </button>
            </Alert>
            <div class="flex flex-wrap items-center gap-1 text-xs">
                <select
                    v-model="filters.status"
                    class="rounded-lg border border-zinc-200 p-1.5"
                    :aria-label="tr('Filtra proposte', 'Filter suggestions')"
                >
                    <option value="all">{{ tr('Tutti', 'All items') }} · {{ review.rows.length }}</option>
                    <option value="review">{{ tr('Da verificare', 'Needs review') }} · {{ unresolved.length }}</option>
                    <option value="ai">{{ tr('Esiti AI', 'AI results') }} · {{ analysed.length }}</option>
                    <option value="selected">
                        {{ tr('Selezionati · :n', 'Selected · :n', { n: approved.length }) }}
                    </option>
                </select>
                <select
                    v-model="filters.target"
                    class="max-w-44 rounded-lg border border-zinc-200 p-1.5"
                    :aria-label="
                        review.printing
                            ? tr('Filtra per codice stampa', 'Filter by print code')
                            : tr('Filtra per categoria', 'Filter by category')
                    "
                >
                    <option :value="0">
                        {{ review.printing ? tr('Tutti i codici', 'All codes') : tr('Tutte', 'All') }}
                    </option>
                    <option v-for="option in review.options" :key="option.id" :value="option.id">
                        {{ option.path }}
                    </option>
                </select>
                <input
                    v-model="filters.term"
                    class="min-w-24 flex-1 rounded-lg border border-zinc-200 p-1.5"
                    :aria-label="tr('Nome o codice', 'Name or code')"
                    :placeholder="tr('Nome o codice', 'Name or code')"
                />
                <button
                    v-if="suggestions.length"
                    type="button"
                    class="rounded-lg px-2 py-1.5 font-semibold text-mare-800 hover:bg-zinc-100"
                    @click="toggleSuggested"
                >
                    {{
                        suggestions.every((row) => row.selected)
                            ? tr('Deseleziona proposte', 'Deselect suggestions')
                            : tr('Seleziona proposte', 'Select suggestions')
                    }}
                    · {{ suggestions.length }}
                </button>
            </div>
            <div
                v-if="hiddenSelected > 0"
                class="flex flex-wrap items-center justify-between gap-1 rounded-lg bg-amber-50 px-2 py-1.5 text-xs text-amber-900"
            >
                <span>{{
                    tr('Selezionati fuori dal filtro corrente · :n', 'Selected outside the current filter · :n', {
                        n: hiddenSelected,
                    })
                }}</span>
                <button type="button" class="font-semibold underline" :disabled="busy" @click="deselectHidden">
                    {{ tr('Deseleziona i prodotti nascosti', 'Deselect hidden products') }}
                </button>
            </div>
            <div
                class="max-h-[min(42dvh,345px)] divide-y divide-zinc-100 overflow-y-auto overscroll-contain rounded-xl border border-zinc-200"
            >
                <p v-if="!visible.length" class="p-3 text-xs">{{ tr('Nessun risultato', 'No results') }}</p>
                <div
                    v-for="row in visible"
                    :key="row.id"
                    class="flex items-start gap-2 p-2 text-xs"
                    :class="row.selected && 'bg-mare-500/5'"
                >
                    <input
                        type="checkbox"
                        class="mt-1 size-4 shrink-0 accent-mare-800"
                        v-model="row.selected"
                        :disabled="row.blocked || needsAnalysis(row)"
                        :aria-label="row.model + ' ' + row.name"
                    />
                    <div class="min-w-0 flex-1 space-y-1 wrap-anywhere">
                        <div class="font-semibold">
                            {{ row.name }} <span class="font-normal text-zinc-500">· {{ row.model }}</span>
                        </div>
                        <template v-if="editing === row.id">
                            <select
                                class="w-full rounded-lg border border-zinc-300 bg-white p-2"
                                :aria-label="editLabel"
                                :value="row.override"
                                @change="choose(row, Number(($event.target as HTMLSelectElement).value))"
                            >
                                <option :value="0">
                                    {{
                                        row.targets.length || row.analysis?.choice
                                            ? tr('Proposta di Remo', 'Remo suggestion')
                                            : tr('Da verificare', 'Needs review')
                                    }}
                                </option>
                                <option v-for="leaf in review.options" :key="leaf.id" :value="leaf.id">
                                    {{ leaf.path }}
                                </option>
                            </select>
                        </template>
                        <template v-else>
                            <p v-if="row.override" class="font-medium text-mare-800">
                                {{ tr('Manuale', 'Manual') }} · {{ paths.get(row.override) }}
                            </p>
                            <p v-else-if="row.analysis?.choice" class="font-semibold text-mare-800">
                                {{ tr('AI locale', 'Local AI') }} ·
                                {{ row.analysis.visual?.after || paths.get(row.analysis.choice) }}
                            </p>
                            <p v-else-if="!row.targets.length" class="font-medium text-amber-800">
                                {{ tr('Da verificare', 'Needs review') }}
                            </p>
                            <p
                                v-for="id in row.override ? [] : row.targets"
                                :key="id"
                                class="font-medium text-mare-800"
                            >
                                {{ paths.get(id) }}
                            </p>
                            <RemoVisionEvidence
                                v-if="row.analysis?.visual && !row.override"
                                :product="row.id"
                                :result="row.analysis.visual"
                            />
                            <template v-else-if="row.analysis && !row.override">
                                <p class="text-zinc-700">{{ row.analysis.evidence }}</p>
                                <p class="text-zinc-500">
                                    {{
                                        row.analysis.photos
                                            ? tr('Foto analizzate · :n', 'Photos analysed · :n', {
                                                  n: row.analysis.photos,
                                              })
                                            : tr('Solo testo', 'Text only')
                                    }}
                                    <span v-if="row.analysis.partial">
                                        ·
                                        {{
                                            review.printing
                                                ? tr('Codici preselezionati', 'Shortlisted codes')
                                                : tr('Categorie preselezionate', 'Shortlisted categories')
                                        }}</span
                                    >
                                </p>
                            </template>
                            <template v-else-if="!row.override">
                                <details
                                    v-if="row.instruction"
                                    class="rounded-md bg-violet-50 px-2 py-1 text-violet-900"
                                >
                                    <summary class="cursor-pointer font-semibold">
                                        {{ tr('Istruzione del negozio', 'Store instruction') }}
                                    </summary>
                                    <p class="mt-1">{{ row.instruction }}</p>
                                </details>
                                <p v-else-if="row.targets.length" class="font-medium text-zinc-600">
                                    {{
                                        row.example
                                            ? tr('Esempi del catalogo', 'Catalogue examples')
                                            : tr('Regola standard', 'Standard rule')
                                    }}
                                </p>
                                <p class="text-zinc-500">{{ row.reason }}</p>
                            </template>
                            <button
                                type="button"
                                v-if="!row.blocked && !row.manual && needsAnalysis(row)"
                                :disabled="busy"
                                class="py-1 font-semibold text-mare-800 hover:underline disabled:opacity-50"
                                :aria-label="tr('Analizza con AI locale', 'Analyse with local AI') + ' · ' + row.model"
                                @click="emit('analyse', [row.id])"
                            >
                                {{
                                    row.analysis
                                        ? tr('Riprova con AI', 'Retry with AI')
                                        : tr('Analizza con AI locale', 'Analyse with local AI')
                                }}
                            </button>
                        </template>
                    </div>
                    <button
                        type="button"
                        v-if="!row.blocked"
                        class="rounded-lg p-2 text-zinc-600 hover:bg-zinc-100"
                        :aria-label="editLabel + ' · ' + row.model"
                        @click="editing = editing === row.id ? 0 : row.id"
                    >
                        <Icon :name="editing === row.id ? 'close' : 'pencil'" size="md" />
                    </button>
                </div>
            </div>
        </template>
        <div v-if="!confirming || failed" class="flex flex-wrap items-center justify-end gap-2 text-xs font-semibold">
            <button
                type="button"
                class="me-auto rounded-lg p-2 text-zinc-600 hover:bg-zinc-100"
                :disabled="busy"
                @click="emit('cancel')"
            >
                {{ tr('Chiudi', 'Close') }}
            </button>
            <button v-if="failed" type="button" class="p-2 text-mare-800" :disabled="busy" @click="emit('retry')">
                {{ tr('Ricalcola proposte', 'Recalculate suggestions') }}
            </button>
            <button
                v-else-if="review.next"
                type="button"
                class="p-2 text-mare-800"
                :disabled="busy"
                @click="emit('next')"
            >
                {{ tr('Salta lotto senza applicare', 'Skip batch without applying') }}
            </button>
            <button
                v-if="!failed && review.token"
                type="button"
                class="rounded-xl bg-mare-800 px-3 py-2.5 text-white disabled:opacity-40"
                :disabled="busy || !approved.length"
                @click="confirming = true"
            >
                {{ tr('Applica abbinamenti', 'Apply matches') }} · {{ approved.length }}
            </button>
        </div>
    </div>
</template>
