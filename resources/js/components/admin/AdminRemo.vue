<script setup lang="ts">
import { usePage, router } from '@inertiajs/vue3';
import { computed, ref, onMounted, nextTick, onBeforeUnmount, watch } from 'vue';
import Alert from '../Alert.vue';
import Icon from '../Icon.vue';
import type { IconName } from '../icons';
import RemoMatchReview from './RemoMatchReview.vue';
import RemoPassSummary from './RemoPassSummary.vue';
import RemoGuidedSearch from './RemoGuidedSearch.vue';
import RemoInstructionsLink from './RemoInstructionsLink.vue';
import RemoButton from './RemoButton.vue';
import AssistantAvatar from '../catalog/AssistantAvatar.vue';
import { assistantIdentity } from '../../types/assistantIdentity';
import {
    quickParams,
    analysisProducts,
    assistedSession,
    confirmedPass,
    nextPassQuery,
    type RemoOverview,
    categorySelection,
    conversationScope,
    attachAnalysis,
    attachVision,
    type VisualResult,
    type MatchAnalysis,
    needsAnalysis,
    prepareReview,
    reviewFilters,
    type MatchReview,
    type MatchDecision,
    type MatchPreview,
    productList,
    productContext,
    productParams,
    type Scope,
} from '../../types/adminRemo';
import { formatLocale, minorMoney, type Choice, type Page, type ProductChoice } from '../../types/catalog';
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import { useAdminPermissions } from '../../composables/adminPermissions';
import { useRemoWindow } from '../../composables/remoWindow';
import models from '../../../../internal/shopmodules/ai_models.json';

type Message = {
    remaining?: string;
    ai_products?: string;
    thread: string;
    question: string;
    answer: string;
    filters: string;
};
type Settings = { enabled: boolean; model: string };
type History = { settings: Settings; messages: Message[] | null; tools: string[] };
type Tool = 'guided_search' | 'analyze_products' | 'explain_categories';
type References = { brands: Choice[]; categories: Choice[]; printCodes?: Choice[] };
type OrderSummary = { total: number; cents: string; currency: string };
const emit = defineEmits<{ available: [enabled: boolean]; colors: [] }>();
const props = defineProps<{ selection: number[] }>();
const page = usePage<{ products?: Page<{ id: number }> }>();
const can = useAdminPermissions();
const tr = useInterfaceLanguage({});
const { mode, conversation, change, center, startDrag, move, endDrag } = useRemoWindow();
const controller = new AbortController();
onBeforeUnmount(() => controller.abort());
const chat = ref<HTMLElement>();
const state = ref<History>();
const settingsOpen = ref(false);
const historyOpen = ref(false);
const working = ref('');
const busy = computed(() => Boolean(working.value));
const unread = ref(false);
const error = ref('');
const showingResults = ref(false);
const readingHistory = ref(false);
const searching = ref(false);
const searchQuery = ref('');
const references = ref<References>();
const overview = ref<RemoOverview>();
const counts = computed(() => overview.value?.counts);
const previewTotal = ref<number>();
const pendingOrders = ref<number>();
const loadError = ref('');
const reload = ref(0);
const path = computed(() => page.url.split('?')[0]);
const onCodes = computed(() => path.value.startsWith('/admin/catalog/customizations/codes'));
const onCategories = computed(() => path.value.startsWith('/admin/catalog/categories'));
const printing = computed(() => page.props.configuratorState === 'ready' && !!page.props.configuratorViews?.digest);

const thread = ref('');
const scope = ref<Scope>('all');
const messages = computed(() => (state.value?.messages ?? []).filter((m) => m.thread === thread.value).reverse());
const threads = computed(() => Array.from(new Map((state.value?.messages ?? []).map((m) => [m.thread, m.question]))));
const recentlyClosed = ref('');
const previousMessage = computed(() => messages.value.findLast((m) => m.filters));
const previous = computed(() => recentlyClosed.value || conversationScope(previousMessage.value));
const remainingScope = computed(() => !!recentlyClosed.value || !!previousMessage.value?.remaining);
const context = computed(() => productContext(page.url, props.selection));
const currentRows = computed(() => (context.value.list ? (page.props.products?.data ?? []) : []));
const params = computed(() => productParams(scope.value, page.url, props.selection, previous.value, currentRows.value));
const canReadOrders = computed(() => can('orders.read'));
const orders = computed(() => context.value.orders && canReadOrders.value);
const orderResult = ref<{ question: string; answer: string; url: string }>();
const status = computed(
    () =>
        working.value ||
        (unread.value
            ? error.value
                ? tr('Richiesta non riuscita', 'Request failed')
                : tr('Risultati pronti', 'Results ready')
            : 'Remo'),
);
const selectionLabel = computed(() =>
    props.selection.length === 1
        ? tr('1 prodotto selezionato', '1 selected product')
        : tr('Selezionati · :n', 'Selected · :n', { n: props.selection.length }),
);
const previousLabel = computed(() =>
    remainingScope.value
        ? tr('Esclusi dal lotto', 'Excluded from batch')
        : tr('Risultati precedenti', 'Previous results'),
);
const scopeLabel = computed(() => {
    switch (scope.value) {
        case 'selected':
            return selectionLabel.value;
        case 'page':
            return tr('Elenco prodotti', 'Product list');
        case 'currentPage':
            return tr('Pagina corrente', 'Current page');
        case 'product':
            return tr('Prodotto #', 'Product #') + context.value.product;
        case 'previous':
            return previousLabel.value;
        default:
            return page.props.managedShop ? tr('Negozio', 'Shop') : tr('Catalogo centrale', 'Central catalogue');
    }
});
const relatedChoice = computed(() => {
    if (scope.value !== 'product') return;
    const saved = page.props.related as ProductChoice[] | undefined;
    const category = (page.props.categoryIds as number[] | undefined)?.[0];
    const brand = (page.props.product as { brand_id?: number } | undefined)?.brand_id;
    if (saved?.length)
        return {
            label: tr('Prodotti correlati', 'Related products'),
            params: 'selection=' + saved.map((p) => p.id).join(','),
        };
    if (category) return { label: tr('Stessa categoria', 'Same category'), params: 'category_id=' + category };
    if (brand) return { label: tr('Stessa marca', 'Same brand'), params: 'brand_id=' + brand };
});
const analysisLabel = computed(() =>
    scope.value === 'selected' || scope.value === 'currentPage'
        ? tr('Verifica selezione', 'Check selection')
        : scope.value === 'product'
          ? tr('Verifica scheda', 'Check product')
          : tr('Analizza catalogo', 'Analyse catalogue'),
);
const categoryTitle = computed(() => tr('Abbina categorie', 'Match categories'));
const printTitle = computed(() => tr('Abbina codici stampa', 'Match print codes'));
const tools = computed(() => {
    const actions: {
        icon: IconName;
        printing: boolean;
        missing: number;
        label: string;
        action: string;
        match: boolean;
    }[] = [];
    const c = counts.value;
    if (!c || !c.total) return actions;
    if (printing.value && c.unprinted != null && !onCategories.value) {
        const match = !!canPrint.value && !!overview.value?.match_print;
        actions.push({
            printing: true,
            icon: 'printer',
            missing: c.unprinted,
            label: tr('Senza codice stampa', 'Missing print code'),
            action: match ? printTitle.value : tr('Mostra prodotti', 'Show products'),
            match,
        });
    }
    if (!onCodes.value || !actions.length) {
        const match = !!canMatch.value && !!overview.value?.match_categories;
        actions.push({
            printing: false,
            icon: 'folder',
            missing: c.uncategorized,
            label: tr('Senza categoria', 'Uncategorised'),
            action: match ? categoryTitle.value : tr('Mostra prodotti', 'Show products'),
            match,
        });
    }
    return actions;
});
const quick = computed(
    () =>
        [
            {
                key: 'missing_image',
                icon: 'image',
                label: tr('Senza immagine', 'Missing image'),
                count: counts.value?.unpictured,
            },
            { key: 'status', icon: 'document', label: tr('Solo bozze', 'Drafts only'), count: counts.value?.drafts },
            { key: 'depleted', icon: 'box', label: tr('Esauriti', 'Out of stock'), count: counts.value?.depleted },
        ] as const,
);
let contextVersion = 0;
watch(
    [() => page.url, () => props.selection.join(','), canReadOrders, () => currentRows.value.length > 0],
    () => {
        contextVersion++;
        if (scope.value !== 'currentPage' || !currentRows.value.length || props.selection.length) {
            scope.value = context.value.scope;
        }
        searching.value = false;
        if (!busy.value) {
            showingResults.value = false;
            orderResult.value = undefined;
        }
        if (!canReadOrders.value) orderResult.value = undefined;
        references.value = undefined;
        if (orders.value) historyOpen.value = false;
    },
    { immediate: true },
);
function scrollChat() {
    void nextTick(() => {
        if (chat.value) chat.value.scrollTop = chat.value.scrollHeight;
    });
}
watch(mode, () => {
    if (conversation.value) {
        unread.value = false;
        scrollChat();
    }
});
function toggle() {
    if (conversation.value) change('mini');
    else change(review.value ? 'expanded' : 'talk', true);
}
async function api<T>(
    path: string,
    body?: unknown,
    method = body ? 'POST' : 'GET',
    signal = controller.signal,
): Promise<T> {
    const response = await fetch('/admin/remo/' + path, {
        method,
        signal,
        headers: {
            Accept: 'application/json',
            'Content-Type': 'application/json',
            ...(path.startsWith('print-')
                ? { 'X-Configurator-Version': page.props.configuratorViews?.digest ?? '' }
                : {}),
            'X-CSRF-TOKEN': page.props.adminCsrfToken ?? '',
        },
        body: body ? JSON.stringify(body) : undefined,
        cache: 'no-store',
        redirect: 'error',
    });
    if (path.endsWith('-vision') && response.status === 426)
        throw new Error(
            tr(
                'Aggiorna il modulo AI alla versione 1.9.0 o successiva.',
                'Update the AI module to version 1.9.0 or later.',
            ),
        );
    if ((path.endsWith('-analysis') || path.endsWith('-vision')) && response.status === 412)
        throw new Error(tr('Scegli un modello nelle impostazioni di Remo.', 'Choose a model in Remo settings.'));
    if (path === 'print-analysis' && response.status === 426)
        throw new Error(
            tr(
                'Aggiorna il modulo AI alla versione 1.7.0 o successiva.',
                'Update the AI module to version 1.7.0 or later.',
            ),
        );
    if (path === 'category-analysis' && response.status === 426)
        throw new Error(
            tr(
                'Aggiorna il modulo AI alla versione 1.5.0 o successiva.',
                'Update the AI module to version 1.5.0 or later.',
            ),
        );
    if (path.startsWith('print-') && response.status === 422)
        throw new Error(
            tr('Verifica i filtri e i codici stampa selezionati.', 'Check the filters and selected print codes.'),
        );
    if (
        !response.ok &&
        (path.startsWith('category-') || path.startsWith('print-')) &&
        [403, 409, 422].includes(response.status)
    ) {
        throw new Error(
            response.status === 403
                ? tr('Operazione non autorizzata.', 'Action not authorised.')
                : response.status === 422
                  ? tr(
                        'Verifica i filtri e la selezione delle categorie. Nessuna modifica applicata.',
                        'Check the filters and selected categories. No changes applied.',
                    )
                  : tr(
                        'Anteprima scaduta o dati cambiati. Nessuna modifica applicata.',
                        'Preview expired or data changed. No changes applied.',
                    ),
        );
    }
    if (!response.ok)
        throw new Error(
            response.status === 409
                ? 'Verifica il modello nelle impostazioni di Remo e riprova.'
                : response.status === 422
                  ? tr('Verifica i filtri selezionati.', 'Check the selected filters.')
                  : response.status === 429
                    ? 'Troppe richieste. Riprova tra un minuto.'
                    : 'Servizio non disponibile. Riprova o ricarica la pagina.',
        );
    return response.json();
}
async function load() {
    state.value = await api<History>('messages');
    emit('available', state.value.settings.enabled);
}
onMounted(() =>
    load().catch(() => {
        state.value = undefined;
    }),
);
function switchThread(value: string) {
    discardReview();
    recentlyClosed.value = '';
    thread.value = value;
    error.value = '';
    searching.value = false;
    readingHistory.value = showingResults.value = !!value;
    historyOpen.value = false;
    settingsOpen.value = false;
    orderResult.value = undefined;
    scope.value = value && previous.value ? 'previous' : context.value.scope;
    scrollChat();
}
async function summarizeOrders(work: 'shipment' | 'placed') {
    if (!orders.value || busy.value) return;
    const question = work === 'shipment' ? tr('Da evadere', 'Awaiting shipment') : tr('Totale ordini', 'Order totals');
    const version = contextVersion;
    working.value = tr('Elaborazione in corso…', 'Working…');
    error.value = '';
    try {
        const query = work === 'shipment' ? '?work=shipment' : '';
        const totals = await api<OrderSummary[] | null>('orders' + query);
        if (!orders.value || version !== contextVersion) return;
        const label =
            work === 'shipment' ? tr('Da evadere', 'Awaiting shipment') : tr('Ordini confermati', 'Placed orders');
        const lines = totals?.map(
            (row) =>
                label +
                ' · ' +
                row.total +
                ' · ' +
                minorMoney(row.cents, row.currency, formatLocale(page.props.adminLocale)),
        );
        orderResult.value = {
            question,
            answer: lines?.join('\n') || label + ' · 0',
            url: '/admin/orders' + (query || '?status=placed'),
        };
    } catch (e) {
        if (version === contextVersion) error.value = (e as Error).message;
    } finally {
        working.value = '';
        unread.value = !conversation.value && !!orderResult.value;
        scrollChat();
    }
}
const canMatch = computed(() => can('products.bulk') && state.value?.settings.enabled);
const canPrint = computed(() => canMatch.value && can('products.write') && printing.value);
const review = ref<MatchReview>();
const batch = ref<{
    printing: boolean;
    query: string;
    question: string;
    label: string;
    after: number;
    filters: ReturnType<typeof reviewFilters>;
    session: ReturnType<typeof assistedSession>;
    residual?: string;
}>();
type Receipt = { message: Message; undo: string; count: number };
const receipt = ref<Receipt>();
const nextBatch = ref(0);
const confirmUndo = ref(false);
watch(canMatch, (allowed) => {
    if (!allowed) discardReview();
});
watch(canPrint, (allowed) => {
    if (!allowed && batch.value?.printing) discardReview();
});
const analysisProgress = ref('');
const analysisError = ref('');
let analysisController: AbortController | undefined;
function pauseAnalysis() {
    analysisController?.abort();
}
async function analyseMatches(products: number[]) {
    const target = review.value;
    if (!target?.token || !canMatch.value || busy.value || !products.length) return;
    const stop = new AbortController();
    analysisController = stop;
    const signal = AbortSignal.any([controller.signal, stop.signal]);
    analysisError.value = '';
    try {
        for (const [index, id] of products.entries()) {
            if (signal.aborted || review.value !== target || !canMatch.value) break;
            const row = target.rows.find((r) => r.id === id);
            if (!row || row.blocked || row.manual || !needsAnalysis(row)) continue;
            working.value = analysisProgress.value = tr(
                'AI locale · :current di :total',
                'Local AI · :current of :total',
                { current: index + 1, total: products.length },
            );
            if (row.visual) {
                const result = await api<VisualResult>(
                    target.printing ? 'print-vision' : 'category-vision',
                    { token: target.token, product: id },
                    'POST',
                    signal,
                );
                if (signal.aborted || review.value !== target || !canMatch.value) break;
                attachVision(target, id, result);
                continue;
            }
            const result = await api<MatchAnalysis>(
                target.printing ? 'print-analysis' : 'category-analysis',
                { token: target.token, product: id },
                'POST',
                signal,
            );
            if (signal.aborted || review.value !== target || !canMatch.value) break;
            attachAnalysis(target, id, result);
        }
    } catch (e) {
        if (!signal.aborted) analysisError.value = (e as Error).message;
    } finally {
        analysisController = undefined;
        working.value = analysisProgress.value = '';
        unread.value = !conversation.value;
    }
}
function discardReview() {
    pauseAnalysis();
    analysisError.value = '';
    review.value = undefined;
    batch.value = undefined;
    nextBatch.value = 0;
    receipt.value = undefined;
    confirmUndo.value = false;
    error.value = '';
}
function closeReview() {
    if (batch.value?.session.passes.length && receipt.value) {
        review.value = undefined;
        error.value = analysisError.value = '';
        showingResults.value = true;
        scrollChat();
        return;
    }
    const remaining = review.value?.rows
        .filter((row) => !row.selected)
        .map((row) => row.id)
        .join(',');
    const query = remaining && categorySelection(remaining, review.value?.printing);
    discardReview();
    backToTools();
    if (query) {
        recentlyClosed.value = productList + '?' + query;
        scope.value = 'previous';
    }
}
async function previewMatches(after: number, analyse = false, residual?: string) {
    if (!canMatch.value || !batch.value || busy.value) return;
    const source = batch.value;
    const previous = residual ? receipt.value?.undo : undefined;
    const interrupted = tr(
        'Abbinamenti salvati. Per continuare, avvia una nuova verifica sui prodotti rimasti.',
        'Matches saved. To continue, start a new review of the remaining products.',
    );
    if (residual && !previous) {
        error.value = interrupted;
        return;
    }
    working.value = source.printing
        ? tr('Cerco i codici stampa…', 'Matching print codes…')
        : tr('Cerco le categorie…', 'Matching categories…');
    error.value = '';
    try {
        const data = await api<MatchPreview>(
            (source.printing ? 'print-matches?' : 'category-matches?') + (residual || source.query),
            {
                previous,
                standard_examples: residual ? !source.session.preferExamples : undefined,
                after,
                question: source.question,
                thread: thread.value,
            },
        );
        if (!canMatch.value || batch.value !== source) return;
        if (after !== source.after || residual !== source.residual) {
            source.filters = reviewFilters(source.filters.analysisLimit);
            if (!residual) source.session = assistedSession();
        }
        source.residual = residual;
        source.after = after;
        review.value = prepareReview(data, source.printing, source.filters, source.session);
        if (analyse) for (const row of review.value.rows) row.selected = false;
        analysisError.value = '';
        if (!residual) receipt.value = undefined;
        confirmUndo.value = false;
        if (conversation.value) change('expanded');
        else {
            unread.value = true;
        }
    } catch (e) {
        error.value = residual ? interrupted : (e as Error).message;
        unread.value = !conversation.value;
    } finally {
        working.value = '';
        scrollChat();
    }
    if (review.value?.options?.length && batch.value === source && !error.value) {
        if (residual) {
            await analyseMatches(analysisProducts(review.value.rows, source.filters.analysisLimit));
            return;
        }
        await analyseMatches(
            review.value.rows.filter((row) => (analyse || row.visual) && needsAnalysis(row)).map((row) => row.id),
        );
    }
}
async function commitMatches(selected?: MatchDecision[], proceed = false) {
    if (!canMatch.value || busy.value || !state.value) return;
    const token = selected ? review.value?.token : receipt.value?.undo;
    if (!token || (!selected && !confirmUndo.value)) return;
    const source = batch.value;
    const target = review.value;
    let residual = '';
    working.value = tr('Elaborazione in corso…', 'Working…');
    error.value = '';
    try {
        const result = await api<Receipt>(
            batch.value?.printing ? 'print-matches' : 'category-matches',
            { token, confirm: true, selected },
            selected ? 'PUT' : 'DELETE',
        );
        if (!canMatch.value || batch.value !== source || review.value !== target) return;
        if (target && !source?.residual) nextBatch.value = target.next;
        if (selected && target?.session.enabled) {
            if (proceed) residual = nextPassQuery(target, result.message.remaining);
            target.session.passes.push(confirmedPass(target, selected));
        } else if (!selected && source) {
            source.session = assistedSession();
        }
        receipt.value = result;
        review.value = undefined;
        recentlyClosed.value = '';
        thread.value = result.message.thread;
        if (result.message.filters || result.message.remaining) scope.value = 'previous';
        state.value.messages = [result.message, ...(state.value.messages ?? [])].slice(0, 100);
        reload.value++;
        readingHistory.value = false;
        showingResults.value = true;
        if (context.value.list) router.reload({ only: ['products', 'filters'] });
    } catch (e) {
        error.value = (e as Error).message;
        if (!selected) receipt.value = undefined;
    } finally {
        confirmUndo.value = false;
        working.value = '';
        unread.value = !conversation.value;
        scrollChat();
    }
    if (residual && batch.value === source) await previewMatches(0, false, residual);
}

function analyseRemaining(message: Message) {
    if (!message.ai_products) return;
    const query = categorySelection(message.ai_products);
    if (query) return beginMatching(tr('Analizza con AI locale', 'Analyse with local AI'), query);
}
function explainRemaining(message: Message) {
    const query = message.remaining ? categorySelection(message.remaining) : message.filters.split('?')[1];
    if (!query) return;
    const label = tr('Perché sono senza categoria?', 'Why are they uncategorised?');
    return send(label, 'explain_categories', query);
}
function beginMatching(question: string, analysisQuery?: string, printing = false) {
    if (printing && (!canPrint.value || Number(new URLSearchParams(params.value).get('print_code_id')) > 0)) {
        error.value = !canPrint.value
            ? tr(
                  'Servono il configuratore attivo e i permessi di modifica e modifica multipla prodotti.',
                  'An active configurator and both edit and bulk product permissions are required.',
              )
            : tr(
                  'Rimuovi il filtro sul codice già assegnato o scegli i prodotti senza codice stampa.',
                  'Clear the assigned code filter or choose products without a print code.',
              );
        return;
    }
    if (!canMatch.value || busy.value) return;
    discardReview();
    searching.value = false;
    historyOpen.value = settingsOpen.value = false;
    orderResult.value = undefined;
    batch.value = {
        printing,
        query: analysisQuery ?? params.value,
        question,
        label: analysisQuery
            ? tr('Da verificare', 'Needs review')
            : scopeLabel.value +
              (counts.value && scope.value !== 'selected' && scope.value !== 'product'
                  ? ' · ' + counts.value.total
                  : ''),
        after: 0,
        filters: reviewFilters(),
        session: assistedSession(),
    };
    return previewMatches(0, !!analysisQuery);
}
function backToTools() {
    searching.value = showingResults.value = historyOpen.value = settingsOpen.value = confirmUndo.value = false;
    error.value = '';
    orderResult.value = undefined;
    reload.value++;
    if (mode.value === 'expanded') change('talk');
}
function search() {
    searchQuery.value = params.value;
    error.value = '';
    showingResults.value = false;
    searching.value = true;
}
function runQuick(key: Parameters<typeof quickParams>[1], label: string) {
    return send(label, 'guided_search', quickParams(params.value, key));
}
async function send(question: string, tool: Tool, filters = params.value) {
    if (!state.value?.settings.enabled || busy.value || review.value || !state.value.tools.includes(tool)) return;
    const version = contextVersion;
    error.value = '';
    confirmUndo.value = false;
    orderResult.value = undefined;
    historyOpen.value = settingsOpen.value = false;
    working.value =
        tool === 'analyze_products' ? tr('Analisi in corso…', 'Analysing…') : tr('Ricerca in corso…', 'Searching…');
    try {
        const m = await api<Message>('messages?' + filters, { thread: thread.value, question, plan: { tool } });
        state.value.messages = [m, ...(state.value.messages ?? [])].slice(0, 100);
        recentlyClosed.value = '';
        thread.value = m.thread;
        searching.value = false;
        readingHistory.value = false;
        showingResults.value = true;
        if (m.filters && version === contextVersion && tool !== 'analyze_products') scope.value = 'previous';
        reload.value++;
    } catch (e) {
        error.value = (e as Error).message;
    } finally {
        working.value = '';
        unread.value = !conversation.value;
        scrollChat();
    }
}
const showTools = computed(
    () =>
        conversation.value &&
        state.value?.settings.enabled &&
        !historyOpen.value &&
        !settingsOpen.value &&
        !review.value,
);
watch(
    [showTools, orders, params, searching, searchQuery, printing, reload, () => page.props.products, () => page.url],
    (_, __, cleanup) => {
        overview.value = undefined;
        pendingOrders.value = undefined;
        previewTotal.value = undefined;
        loadError.value = '';
        if (!showTools.value) return;
        const stop = new AbortController();
        const signal = stop.signal;
        const timer = setTimeout(
            async () => {
                try {
                    if (orders.value) {
                        const result = await api<OrderSummary[] | null>(
                            'orders?work=shipment',
                            undefined,
                            'GET',
                            signal,
                        );
                        if (!signal.aborted) pendingOrders.value = (result ?? []).reduce((sum, r) => sum + r.total, 0);
                    } else if (searching.value) {
                        if (!references.value) {
                            const options = await api<References>('references', undefined, 'GET', signal);
                            if (signal.aborted) return;
                            references.value = options;
                        }
                        const result = await api<{ total: number }>(
                            'count?' + searchQuery.value,
                            undefined,
                            'GET',
                            signal,
                        );
                        if (!signal.aborted) previewTotal.value = result.total;
                    } else {
                        const result = await api<RemoOverview>('overview?' + params.value, undefined, 'GET', signal);
                        if (!signal.aborted) overview.value = result;
                    }
                } catch (e) {
                    if (!signal.aborted) loadError.value = (e as Error).message;
                }
            },
            searching.value ? 240 : 120,
        );
        cleanup(() => {
            clearTimeout(timer);
            stop.abort();
        });
    },
);
watch(printing, () => {
    references.value = undefined;
    searching.value = false;
});
async function configure(changes: Partial<Settings>) {
    if (!state.value || busy.value) return;
    working.value = tr('Elaborazione in corso…', 'Working…');
    error.value = '';
    try {
        await api('settings', { ...state.value.settings, ...changes }, 'PUT');
        await load();
        switchThread('');
        if (!state.value.settings.enabled && mode.value !== 'closed') change('talk');
    } catch (e) {
        error.value = (e as Error).message;
    } finally {
        working.value = '';
    }
}
function showResults(url: string) {
    if (!url.startsWith(productList + '?') && !(canReadOrders.value && url === orderResult.value?.url)) return;
    change('mini');
    router.visit(url);
}
</script>
<template>
    <template v-if="state">
        <button
            ref="trigger"
            type="button"
            class="relative inline-flex shrink-0 items-center gap-1.5 rounded-full border border-zinc-200 p-1 text-sm font-semibold text-mare-800 hover:border-mare-500 sm:pe-3"
            :aria-label="tr('Apri Remo', 'Open Remo')"
            :aria-expanded="mode !== 'closed' && mode !== 'mini'"
            aria-keyshortcuts="Control+k Meta+k"
            @click="toggle"
        >
            <AssistantAvatar class="size-8" :avatar="assistantIdentity()" /><span class="max-sm:hidden">Remo</span>
            <span
                v-if="unread || busy"
                class="absolute top-0 right-0 size-3 rounded-full border-2 border-white bg-emerald-500"
                :class="busy && 'motion-safe:animate-pulse'"
            />
            <span v-if="!conversation && mode !== 'mini'" class="sr-only" role="status">{{ status }}</span>
        </button>
        <Teleport to="body">
            <section
                v-if="mode !== 'closed'"
                ref="panel"
                tabindex="-1"
                :aria-label="tr('Remo amministrazione', 'Remo back office')"
                :data-mode="mode"
                class="remo fixed z-[35] flex flex-col rounded-[23px] border border-mare-600/35 bg-white p-2.5 text-sm text-zinc-800 outline-none"
            >
                <div
                    v-if="mode !== 'mini'"
                    class="grip"
                    :title="
                        tr(
                            'Trascina per spostare. Doppio clic per ricentrare.',
                            'Drag to move. Double-click to centre.',
                        )
                    "
                    @pointerdown="startDrag"
                    @pointermove="move"
                    @lostpointercapture="endDrag"
                    @dblclick="center"
                ></div>
                <button
                    v-if="mode === 'mini'"
                    :aria-label="status"
                    type="button"
                    class="flex items-center gap-2 rounded-full pe-2 font-semibold text-mare-800"
                    @click="change(review ? 'expanded' : 'talk')"
                >
                    <AssistantAvatar class="size-8 shrink-0" :avatar="assistantIdentity()" />
                    <span role="status" class="min-w-0 truncate"
                        >{{ status
                        }}<span v-if="!busy && !unread" class="ms-1 text-xs font-medium"
                            >·
                            {{
                                review ? tr('Anteprima', 'Preview') : orders ? tr('Ordini', 'Orders') : scopeLabel
                            }}</span
                        ><progress v-if="busy" class="mt-1 block h-1 w-full accent-mare-600"></progress
                    ></span>
                    <Icon name="chevron-down" size="md" class="rotate-180" />
                </button>
                <template v-else>
                    <template v-if="conversation">
                        <div class="flex items-center gap-0.5 pt-1 pb-1.5 ps-1.5 max-[455px]:flex-wrap">
                            <div class="relative me-1.5 shrink-0">
                                <AssistantAvatar class="size-10 max-sm:size-8" :avatar="assistantIdentity()" />
                                <span
                                    class="absolute end-0 bottom-0 size-3.5 rounded-full border-2 border-white bg-emerald-500"
                                ></span>
                            </div>
                            <strong class="me-1 text-[16px] text-mare-800 max-[455px]:grow">Remo</strong>
                            <span v-if="review" class="min-w-0 flex-1 truncate px-1 text-xs text-zinc-600"
                                >{{ batch?.label }} · {{ tr('Anteprima', 'Preview') }}</span
                            >
                            <span
                                v-else-if="orders && !historyOpen && !settingsOpen"
                                class="grow px-2 text-xs text-zinc-600"
                                >{{ tr('Ordini', 'Orders') }}</span
                            >
                            <label
                                v-else-if="state.settings.enabled"
                                class="relative mx-1 flex min-w-0 flex-1 items-center gap-1 rounded-lg bg-zinc-50 p-1.5 text-xs text-zinc-700 focus-within:ring-2 focus-within:ring-mare-500 max-[455px]:order-last max-[455px]:mx-0 max-[455px]:basis-full"
                                :title="scopeLabel"
                            >
                                <span class="truncate">{{ scopeLabel }}</span
                                ><b
                                    v-if="counts && scope !== 'product' && scope !== 'selected'"
                                    class="shrink-0 tabular-nums"
                                    >· {{ counts.total }}</b
                                >
                                <Icon name="chevron-down" size="sm" />
                                <span v-if="!canMatch" class="ms-1 shrink-0 text-[11px] text-zinc-500"
                                    >· {{ tr('Sola lettura', 'Read only') }}</span
                                >
                                <select
                                    v-model="scope"
                                    @change="backToTools"
                                    :disabled="busy"
                                    :aria-label="tr('Cerca in', 'Search in')"
                                    class="absolute inset-0 w-full cursor-pointer opacity-0"
                                >
                                    <option value="all">{{ tr('Tutto il catalogo', 'Full catalogue') }}</option>
                                    <option v-if="context.list" value="page">
                                        {{ tr('Elenco con i filtri attuali', 'Current filtered list') }}
                                    </option>
                                    <option v-if="currentRows.length" value="currentPage">
                                        {{ tr('Prodotti della pagina corrente', 'Products on the current page') }} ·
                                        {{ currentRows.length }}
                                    </option>
                                    <option v-if="context.list && selection.length" value="selected">
                                        {{ selectionLabel }}
                                    </option>
                                    <option v-if="context.product" value="product">
                                        {{ tr('Prodotto #', 'Product #') }}{{ context.product }}
                                    </option>
                                    <option v-if="previous" value="previous">
                                        {{ previousLabel }}
                                    </option>
                                </select>
                            </label>
                            <span v-else class="grow"></span>
                            <RemoButton icon="center" :label="tr('Ricentra', 'Centre')" @click="center" />
                            <RemoButton
                                v-if="state.settings.enabled && !review && !orders"
                                icon="history"
                                :label="tr('Conversazioni', 'Conversations')"
                                :aria-pressed="historyOpen"
                                :disabled="busy"
                                @click="
                                    searching = false;
                                    historyOpen = !historyOpen;
                                    settingsOpen = false;
                                "
                            />
                            <RemoButton
                                v-if="page.props.admin?.owner && state.settings.enabled && !review"
                                icon="settings"
                                :label="tr('Impostazioni', 'Settings')"
                                :aria-pressed="settingsOpen"
                                :disabled="busy"
                                @click="
                                    searching = false;
                                    settingsOpen = !settingsOpen;
                                    historyOpen = false;
                                "
                            />
                            <RemoButton icon="minus" :label="tr('Minimizza', 'Minimise')" @click="change('mini')" />
                            <RemoButton
                                :icon="mode === 'expanded' ? 'shrink' : 'expand'"
                                :label="mode === 'expanded' ? tr('Riduci', 'Shrink') : tr('Espandi', 'Expand')"
                                @click="change(mode === 'expanded' ? 'talk' : 'expanded')"
                            />
                            <RemoButton icon="close" :label="tr('Chiudi', 'Close')" @click="change('closed')" />
                        </div>
                        <div class="min-h-0 overflow-y-auto overscroll-contain">
                            <RemoMatchReview
                                v-if="review"
                                :key="review.token"
                                v-model="review"
                                :busy="busy"
                                :failed="!!error"
                                :progress="analysisProgress"
                                :analysis-error="analysisError"
                                @analyse="analyseMatches"
                                @pause="pauseAnalysis"
                                @cancel="closeReview"
                                @apply="commitMatches"
                                @retry="previewMatches(batch?.after ?? 0, false, batch?.residual)"
                                @next="previewMatches(review.next)"
                            />
                            <section
                                v-else-if="page.props.admin?.owner && (settingsOpen || !state.settings.enabled)"
                                class="grid gap-3 bg-zinc-50 p-4"
                            >
                                <label class="flex items-center gap-2"
                                    ><input
                                        type="checkbox"
                                        :checked="state.settings.enabled"
                                        :disabled="busy"
                                        @change="configure({ enabled: !state.settings.enabled })"
                                    />
                                    {{ tr('Attiva Remo in amministrazione', 'Enable Remo for administrators') }}</label
                                >
                                <label
                                    >{{ tr('Modello amministrativo', 'Back office model')
                                    }}<select
                                        class="mt-1 w-full rounded-lg border border-zinc-200 bg-white p-2"
                                        :value="state.settings.model"
                                        :disabled="busy"
                                        @change="configure({ model: ($event.target as HTMLSelectElement).value })"
                                    >
                                        <option value="">
                                            {{ tr('Eredita dal modulo AI', 'Use AI module default') }}
                                        </option>
                                        <option v-for="model in models" :key="model.id" :value="model.id">
                                            {{ model.label }}
                                        </option>
                                    </select></label
                                >
                                <RemoInstructionsLink @click="change('closed')" />
                            </section>
                            <div v-else-if="historyOpen" class="grid max-h-56 gap-1 overflow-y-auto p-1">
                                <button
                                    type="button"
                                    class="rounded-lg p-2 text-start font-semibold text-mare-800 hover:bg-zinc-50"
                                    @click="switchThread('')"
                                >
                                    {{ tr('Nuova conversazione', 'New conversation') }}
                                </button>
                                <button
                                    v-for="[id, title] in threads"
                                    :key="id"
                                    type="button"
                                    class="truncate rounded-lg p-2 text-start hover:bg-zinc-50 aria-pressed:bg-mare-500/10"
                                    :aria-pressed="thread === id"
                                    @click="switchThread(id)"
                                >
                                    {{ title }}
                                </button>
                            </div>
                            <template v-else-if="state.settings.enabled">
                                <div
                                    v-if="
                                        !searching && ((!orders && (showingResults || receipt)) || orderResult || busy)
                                    "
                                    ref="chat"
                                    aria-live="polite"
                                    class="chat space-y-3 overflow-y-auto overscroll-contain px-1.5 py-2 wrap-anywhere"
                                >
                                    <template v-if="showingResults && !orders">
                                        <article
                                            v-for="(m, i) in readingHistory ? messages : messages.slice(-1)"
                                            :key="i"
                                        >
                                            <p class="question">{{ m.question }}</p>
                                            <p class="whitespace-pre-line">{{ m.answer }}</p>
                                            <button
                                                v-if="m.filters"
                                                type="button"
                                                class="result"
                                                @click="showResults(m.filters)"
                                            >
                                                {{ tr('Apri elenco prodotti →', 'Open products →') }}
                                            </button>
                                            <div
                                                v-if="
                                                    m.ai_products ||
                                                    (m.remaining && !m.remaining.startsWith('print:')) ||
                                                    m.filters.includes('missing_category=true')
                                                "
                                                class="mt-1 flex flex-wrap items-center gap-2 text-xs"
                                            >
                                                <button
                                                    v-if="m.ai_products && canMatch"
                                                    type="button"
                                                    class="rounded-lg bg-mare-800 px-3 py-2 font-semibold text-white disabled:opacity-50"
                                                    :disabled="busy"
                                                    @click="analyseRemaining(m)"
                                                >
                                                    {{ tr('Analizza con AI locale', 'Analyse with local AI') }} ·
                                                    {{ m.ai_products.split(',').length }}
                                                </button>
                                                <button
                                                    v-else-if="!m.ai_products"
                                                    type="button"
                                                    class="font-semibold text-mare-800 underline disabled:opacity-50"
                                                    :disabled="busy"
                                                    @click="explainRemaining(m)"
                                                >
                                                    {{
                                                        tr(
                                                            'Perché sono senza categoria?',
                                                            'Why are they uncategorised?',
                                                        )
                                                    }}
                                                </button>
                                            </div>
                                        </article>
                                    </template>
                                    <article v-if="orders && orderResult">
                                        <p class="question">{{ orderResult.question }}</p>
                                        <p class="whitespace-pre-line">{{ orderResult.answer }}</p>
                                        <button type="button" class="result" @click="showResults(orderResult.url)">
                                            {{ tr('Mostra ordini', 'Show orders') }} →
                                        </button>
                                    </article>
                                    <div
                                        v-if="canMatch && receipt && !orders"
                                        class="flex flex-wrap items-center gap-2 text-xs"
                                    >
                                        <RemoPassSummary v-if="batch" :session="batch.session" />
                                        <template v-if="receipt.undo">
                                            <button
                                                v-if="!confirmUndo"
                                                type="button"
                                                class="font-semibold text-mare-800 underline"
                                                :disabled="busy"
                                                @click="
                                                    confirmUndo = true;
                                                    scrollChat();
                                                "
                                            >
                                                {{
                                                    tr('Annulla ultimo abbinamento · :n', 'Undo latest match · :n', {
                                                        n: receipt.count,
                                                    })
                                                }}
                                            </button>
                                            <template v-else>
                                                <button
                                                    type="button"
                                                    class="rounded-lg bg-red-700 px-3 py-2 font-semibold text-white"
                                                    :disabled="busy"
                                                    @click="commitMatches()"
                                                >
                                                    {{ tr('Conferma annullamento', 'Confirm undo') }} ·
                                                    {{ receipt.count }}
                                                </button>
                                                <button
                                                    type="button"
                                                    class="p-2"
                                                    :disabled="busy"
                                                    @click="confirmUndo = false"
                                                >
                                                    {{ tr('Indietro', 'Back') }}
                                                </button>
                                            </template>
                                        </template>
                                        <button
                                            v-if="nextBatch"
                                            type="button"
                                            class="font-semibold text-mare-800 underline"
                                            :disabled="busy"
                                            @click="previewMatches(nextBatch)"
                                        >
                                            {{ tr('Lotto successivo', 'Next batch') }}
                                        </button>
                                    </div>
                                    <div v-if="busy" role="status" class="rounded-xl bg-zinc-50 p-3">
                                        {{ working
                                        }}<progress class="mt-1.5 block h-1 w-full accent-mare-600"></progress>
                                    </div>
                                </div>
                                <div
                                    v-if="loadError"
                                    class="flex items-center justify-between gap-2 p-2 text-sm text-amber-900"
                                    role="alert"
                                >
                                    {{ loadError
                                    }}<RemoButton
                                        icon="refresh"
                                        :label="tr('Riprova', 'Try again')"
                                        @click="reload++"
                                    />
                                </div>
                                <template v-if="searching">
                                    <RemoGuidedSearch
                                        v-if="references"
                                        :source="searchQuery"
                                        :references="references"
                                        :total="previewTotal"
                                        :busy="busy"
                                        @preview="searchQuery = $event"
                                        @search="(q, label) => send(label, 'guided_search', q)"
                                        @back="backToTools"
                                    />
                                    <button v-else type="button" class="p-3 text-mare-800" @click="backToTools">
                                        {{ tr('Indietro', 'Back') }} · {{ tr('Cerca prodotti', 'Search products') }}
                                    </button>
                                </template>
                                <div v-else-if="orders" class="space-y-2 p-1.5">
                                    <p
                                        v-if="pendingOrders !== undefined"
                                        class="rounded-xl bg-mare-50 px-3 py-2 font-semibold text-mare-800"
                                    >
                                        {{ tr('Da evadere', 'Awaiting shipment') }} · {{ pendingOrders }}
                                    </p>
                                    <div class="grid grid-cols-2 gap-2">
                                        <button
                                            type="button"
                                            class="tool"
                                            :disabled="busy"
                                            @click="summarizeOrders('shipment')"
                                        >
                                            <Icon name="checklist" />{{ tr('Da evadere', 'Awaiting shipment') }}
                                        </button>
                                        <button
                                            type="button"
                                            class="tool"
                                            :disabled="busy"
                                            @click="summarizeOrders('placed')"
                                        >
                                            <Icon name="shopping-cart" />{{ tr('Totale ordini', 'Order totals') }}
                                        </button>
                                    </div>
                                </div>
                                <div v-else-if="!busy" class="space-y-2.5 px-1.5 pt-1.5 pb-1">
                                    <button
                                        v-if="path === '/admin/catalog/colors' && canMatch && can('products.write')"
                                        type="button"
                                        class="tool w-full"
                                        @click="
                                            change('closed');
                                            emit('colors');
                                        "
                                    >
                                        <Icon name="palette" />{{
                                            tr('Completa colori mancanti', 'Fill missing colours')
                                        }}
                                    </button>
                                    <div
                                        v-if="tools.length"
                                        class="grid grid-cols-[repeat(auto-fit,minmax(min(100%,196px),1fr))] gap-2.5"
                                        aria-live="polite"
                                    >
                                        <button
                                            v-for="tool in tools"
                                            :key="tool.label"
                                            type="button"
                                            class="flex min-w-0 flex-col gap-1 rounded-2xl p-3.5 text-start enabled:hover:ring-1 enabled:hover:ring-current"
                                            :class="
                                                tool.printing
                                                    ? 'bg-mare-500/10 text-mare-800'
                                                    : 'bg-violet-50 text-violet-900'
                                            "
                                            :disabled="!tool.missing"
                                            @click="
                                                tool.match
                                                    ? beginMatching(tool.action, undefined, tool.printing)
                                                    : runQuick(
                                                          tool.printing ? 'print_code_id' : 'missing_category',
                                                          tool.label,
                                                      )
                                            "
                                        >
                                            <span class="flex w-full items-center justify-between gap-2">
                                                <strong
                                                    class="text-[27px] leading-none font-semibold tracking-tight tabular-nums"
                                                    >{{ tool.missing }}</strong
                                                >
                                                <span class="grid size-8 place-items-center rounded-xl bg-white/80"
                                                    ><Icon :name="tool.icon" /></span
                                            ></span>
                                            <span class="text-[13px] text-zinc-800">{{ tool.label }}</span>
                                            <span v-if="mode === 'expanded' && counts" class="text-xs">{{
                                                tr('Già abbinati · :n', 'Already matched · :n', {
                                                    n: counts.total - tool.missing,
                                                })
                                            }}</span>
                                            <span
                                                class="mt-auto inline-flex items-center gap-1.5 pt-2 text-[13px] font-semibold"
                                            >
                                                <template v-if="tool.missing"
                                                    >{{ tool.action }}<Icon name="arrow-right" size="sm"
                                                /></template>
                                                <template v-else>{{
                                                    tr('Tutto assegnato', 'All assigned')
                                                }}</template></span
                                            >
                                        </button>
                                    </div>
                                    <p
                                        v-else-if="!loadError"
                                        role="status"
                                        class="rounded-xl bg-zinc-50 p-3 text-zinc-600"
                                    >
                                        {{
                                            counts
                                                ? tr('Nessun prodotto', 'No products')
                                                : tr('Analisi in corso…', 'Analysing…')
                                        }}
                                    </p>
                                    <div class="grid grid-cols-2 gap-2.5">
                                        <button
                                            v-if="relatedChoice"
                                            type="button"
                                            class="tool"
                                            @click="send(relatedChoice.label, 'guided_search', relatedChoice.params)"
                                        >
                                            <Icon name="layers" />{{ relatedChoice.label }}
                                        </button>
                                        <button v-else type="button" class="tool" @click="search">
                                            <Icon name="search" />{{ tr('Cerca prodotti', 'Search products') }}
                                        </button>
                                        <button
                                            type="button"
                                            class="tool"
                                            :disabled="!counts?.total"
                                            @click="send(analysisLabel, 'analyze_products')"
                                        >
                                            <Icon name="scan" />{{ analysisLabel }}
                                        </button>
                                    </div>
                                    <div v-if="counts" class="flex flex-wrap gap-1.5 pt-0.5">
                                        <button
                                            v-for="control in quick"
                                            :key="control.key"
                                            type="button"
                                            class="inline-flex items-center gap-1.5 rounded-lg bg-zinc-50 px-2.5 py-1.5 text-xs font-medium text-zinc-600 enabled:hover:bg-mare-50 enabled:hover:text-mare-800 disabled:opacity-55"
                                            :disabled="!control.count"
                                            @click="runQuick(control.key, control.label)"
                                        >
                                            <Icon :name="control.icon" size="sm" />{{ control.label }}
                                            <b class="font-semibold text-zinc-900 tabular-nums">{{ control.count }}</b>
                                        </button>
                                        <button
                                            v-if="showingResults || scope === 'previous'"
                                            type="button"
                                            class="ms-auto px-2 text-xs font-semibold text-mare-800"
                                            @click="
                                                scope = context.scope;
                                                backToTools();
                                            "
                                        >
                                            {{ tr('Torna agli strumenti', 'Back to tools') }}
                                        </button>
                                    </div>
                                </div>
                            </template>
                            <Alert v-if="error" tone="error">{{ error }}</Alert>
                        </div>
                    </template>
                </template>
            </section>
        </Teleport>
    </template>
</template>
<style scoped>
.tool {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 8px;
    border: 1px solid var(--color-zinc-200);
    border-radius: 11px;
    padding: 10px 6px;
    font-size: 13px;
    font-weight: 600;
}
.tool:enabled:hover {
    background: var(--color-mare-50);
    border-color: var(--color-mare-500);
}
.tool:disabled {
    opacity: 0.5;
}
.remo {
    width: 548px;
    transform: translate(-50%, -100%);
    box-shadow:
        0 12px 40px #18394a24,
        0 3px 10px #18394a12;
}
.remo[data-mode='expanded'] {
    width: 720px;
}
.remo[data-mode='mini'] {
    width: fit-content;
    padding: 6px;
    border-radius: 32px;
}
.grip {
    position: absolute;
    top: -3px;
    left: calc(50% - 35px);
    width: 70px;
    height: 16px;
    display: grid;
    place-items: center;
    cursor: grab;
    touch-action: none;
    user-select: none;
}
.grip:active {
    cursor: grabbing;
}
.grip::before {
    content: '';
    width: 33px;
    height: 3px;
    border-radius: 8px;
    background: #b7c6ce;
}
.chat {
    max-height: 168px;
}
[data-mode='expanded'] .chat {
    height: min(38dvh, 310px);
    max-height: none;
}
.question {
    width: fit-content;
    max-width: 90%;
    margin: 0 0 10px auto;
    padding: 7px 12px;
    color: var(--color-mare-800);
    background: #e5f4f4;
    border-radius: 13px 13px 3px 13px;
}
.result {
    display: inline-block;
    margin-top: 8px;
    border-radius: 10px;
    padding: 7px 10px;
    background: var(--color-mare-800);
    color: white;
    font-size: 12px;
    font-weight: 600;
}
.result:hover {
    background: var(--color-mare-600);
}
@media (prefers-reduced-motion: no-preference) {
    .remo {
        transition:
            width 0.2s,
            border-radius 0.2s;
        animation: open 0.16s ease-out;
    }
    .chat {
        animation: open 0.16s ease-out;
    }
    @keyframes open {
        from {
            opacity: 0;
            translate: 0 6px;
        }
    }
}
</style>
