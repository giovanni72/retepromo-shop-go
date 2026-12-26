<script setup lang="ts">
import { computed, ref } from 'vue';
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import { needsAnalysis, approvedMatches, type CategoryReview, type CategoryDecision } from '../../types/adminRemo';
import Alert from '../Alert.vue';
import Icon from '../Icon.vue';

const review = defineModel<CategoryReview>({ required: true });
defineProps<{ busy: boolean; failed: boolean; progress: string; analysisError: string }>();
const emit = defineEmits<{
    apply: [rows: CategoryDecision[]];
    cancel: [];
    next: [];
    retry: [];
    analyse: [ids: number[]];
    pause: [];
}>();
const tr = useInterfaceLanguage({});
const filter = ref<'all' | 'review' | 'selected' | 'ai'>('all');
const editing = ref(0);
const term = ref('');
const confirming = ref(false);
const paths = computed(() => new Map(review.value.leaves?.map((c) => [c.id, c.path])));
const unresolved = computed(() => review.value.rows.filter(needsAnalysis));
const analysed = computed(() => review.value.rows.filter((row) => row.analysis && !row.override));
const approved = computed(() => approvedMatches(review.value));
const visible = computed(() => {
    const source =
        filter.value === 'review' ? unresolved.value : filter.value === 'ai' ? analysed.value : review.value.rows;
    const search = term.value.trim().toLowerCase();
    return source.filter(
        (row) =>
            (filter.value !== 'selected' || row.selected) &&
            (row.name + ' ' + row.model).toLowerCase().includes(search),
    );
});
const hiddenSelected = computed(() => approved.value.length - visible.value.filter((row) => row.selected).length);
const pending = computed(() => visible.value.filter((row) => needsAnalysis(row) && !row.analysis).map((row) => row.id));
const suggestions = computed(() =>
    visible.value.filter((row) => !row.override && (row.categories?.length || row.analysis?.category)),
);
function toggleSuggested() {
    const select = !suggestions.value.every((row) => row.selected);
    for (const row of suggestions.value) row.selected = select;
}
function choose(row: CategoryReview['rows'][number], value: number) {
    row.override = value;
    row.selected = Boolean(value || row.categories?.length);
    editing.value = 0;
}
</script>
<template>
    <div class="space-y-2 px-1 pb-1">
        <h3 class="font-semibold text-zinc-900">{{ tr('Abbinamento categorie', 'Category matching') }}</h3>
        <p v-if="!review.rows.length" class="py-2">
            {{ tr('Nessun prodotto senza categoria in questo insieme.', 'No uncategorised products in this scope.') }}
        </p>
        <p v-else-if="!review.leaves?.length" class="py-2">
            {{ tr('Crea o attiva prima le categorie del catalogo.', 'Create or activate catalogue categories first.') }}
        </p>
        <template v-else-if="confirming && !failed">
            <p class="rounded-xl bg-mare-500/10 p-3 leading-relaxed">
                {{
                    tr(
                        'Prodotti da abbinare · :count. Le categorie già assegnate restano invariate.',
                        'Products to match · :count. Existing assignments stay unchanged.',
                        { count: approved.length },
                    )
                }}
            </p>
            <p v-if="hiddenSelected > 0" class="text-xs font-semibold text-amber-900">
                {{
                    tr('Selezionati fuori dal filtro corrente · :n', 'Selected outside the current filter · :n', {
                        n: hiddenSelected,
                    })
                }}
            </p>
            <div class="flex flex-wrap justify-end gap-2">
                <button type="button" class="px-3 py-2" :disabled="busy" @click="confirming = false">
                    {{ tr('Indietro', 'Back') }}
                </button>
                <button
                    type="button"
                    :disabled="busy"
                    class="rounded-xl bg-mare-800 px-3 py-2 font-semibold text-white disabled:opacity-50"
                    @click="emit('apply', approved)"
                >
                    {{
                        busy ? tr('Elaborazione in corso…', 'Working…') : tr('Conferma abbinamenti', 'Confirm matches')
                    }}
                </button>
            </div>
        </template>
        <template v-else-if="!failed">
            <p class="text-xs text-zinc-600">
                {{
                    tr(
                        'Solo prodotti senza categoria. Le proposte selezionate attendono la tua conferma.',
                        'Only uncategorised products. Selected suggestions await your confirmation.',
                    )
                }}
            </p>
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
                            filter = 'ai';
                            term = '';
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
                    v-model="filter"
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
                <input
                    v-model="term"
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
                        :disabled="needsAnalysis(row)"
                        :aria-label="row.model + ' ' + row.name"
                    />
                    <div class="min-w-0 flex-1 space-y-1 wrap-anywhere">
                        <div class="font-semibold">
                            {{ row.name }} <span class="font-normal text-zinc-500">· {{ row.model }}</span>
                        </div>
                        <template v-if="editing === row.id">
                            <select
                                class="w-full rounded-lg border border-zinc-300 bg-white p-2"
                                :aria-label="tr('Modifica categoria', 'Change category')"
                                :value="row.override"
                                @change="choose(row, Number(($event.target as HTMLSelectElement).value))"
                            >
                                <option :value="0">
                                    {{
                                        row.categories?.length || row.analysis?.category
                                            ? tr('Proposta di Remo', 'Remo suggestion')
                                            : tr('Da verificare', 'Needs review')
                                    }}
                                </option>
                                <option v-for="leaf in review.leaves" :key="leaf.id" :value="leaf.id">
                                    {{ leaf.path }}
                                </option>
                            </select>
                        </template>
                        <template v-else>
                            <p v-if="row.override" class="font-medium text-mare-800">
                                {{ tr('Manuale', 'Manual') }} · {{ paths.get(row.override) }}
                            </p>
                            <p v-else-if="row.analysis?.category" class="font-semibold text-mare-800">
                                {{ tr('AI locale', 'Local AI') }} · {{ paths.get(row.analysis.category) }}
                            </p>
                            <p v-else-if="!row.categories?.length" class="font-medium text-amber-800">
                                {{ tr('Da verificare', 'Needs review') }}
                            </p>
                            <p
                                v-for="id in row.override ? [] : row.categories"
                                :key="id"
                                class="font-medium text-mare-800"
                            >
                                {{ paths.get(id) }}
                            </p>
                            <template v-if="row.analysis && !row.override">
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
                                        · {{ tr('Categorie preselezionate', 'Shortlisted categories') }}</span
                                    >
                                </p>
                            </template>
                            <p v-else-if="!row.override" class="text-zinc-500">{{ row.reason }}</p>
                            <button
                                type="button"
                                v-if="needsAnalysis(row)"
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
                        class="rounded-lg p-2 text-zinc-600 hover:bg-zinc-100"
                        :aria-label="tr('Modifica categoria', 'Change category') + ' · ' + row.model"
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
