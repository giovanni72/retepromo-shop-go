<script setup lang="ts">
import { usePage, router } from '@inertiajs/vue3';
import { computed, ref, onMounted, nextTick, onBeforeUnmount, watch } from 'vue';
import Alert from '../Alert.vue';
import Icon from '../Icon.vue';
import type { IconName } from '../icons';
import RemoMatchReview from './RemoMatchReview.vue';
import RemoButton from './RemoButton.vue';
import AssistantAvatar from '../catalog/AssistantAvatar.vue';
import { assistantIdentity } from '../../types/assistantIdentity';
import {
    categoryIntent,
    printIntent,
    categorySelection,
    conversationScope,
    attachAnalysis,
    type MatchAnalysis,
    needsAnalysis,
    prepareReview,
    type MatchReview,
    type MatchDecision,
    type MatchPreview,
    productList,
    productContext,
    productParams,
    type Scope,
} from '../../types/adminRemo';
import { formatLocale, minorMoney, type ProductChoice } from '../../types/catalog';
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
type Plan = {
    tool: string;
    missing_category?: boolean;
    missing_image?: boolean;
    status?: string;
    stock?: string;
    stock_op?: string;
};
type Suggestion = { label: string; icon: IconName; plan?: Plan; params?: string; orders?: 'shipment' | 'placed' };
type OrderSummary = { total: number; cents: string; currency: string };
const emit = defineEmits<{ available: [enabled: boolean] }>();
const props = defineProps<{ selection: number[] }>();
const page = usePage();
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
const text = ref('');
const thread = ref('');
const scope = ref<Scope>('all');
const messages = computed(() => (state.value?.messages ?? []).filter((m) => m.thread === thread.value).reverse());
const threads = computed(() => Array.from(new Map((state.value?.messages ?? []).map((m) => [m.thread, m.question]))));
const recentlyClosed = ref('');
const previousMessage = computed(() => messages.value.findLast((m) => m.filters));
const previous = computed(() => recentlyClosed.value || conversationScope(previousMessage.value));
const remainingScope = computed(() => !!recentlyClosed.value || !!previousMessage.value?.remaining);
const params = computed(() => productParams(scope.value, page.url, props.selection, previous.value));
const context = computed(() => productContext(page.url, props.selection));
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
        case 'product':
            return tr('Prodotto #', 'Product #') + context.value.product;
        case 'previous':
            return previousLabel.value;
        default:
            return page.props.managedShop ? tr('Negozio', 'Shop') : tr('Catalogo centrale', 'Central catalogue');
    }
});
const placeholder = computed(() => {
    if (busy.value || unread.value) return status.value;
    if (scope.value === 'selected') return tr('Chiedi sulla selezione…', 'Ask about the selection…');
    if (scope.value === 'product') return tr('Chiedi di questo prodotto…', 'Ask about this product…');
    if (scope.value === 'previous') return tr('Chiedi sui risultati…', 'Ask about the results…');
    return tr('Chiedi a Remo…', 'Ask Remo…');
});
const suggestions = computed<Suggestion[]>(() => {
    if (orders.value)
        return [
            { label: tr('Da evadere', 'Awaiting shipment'), icon: 'checklist', orders: 'shipment' },
            { label: tr('Totale ordini', 'Order totals'), icon: 'shopping-cart', orders: 'placed' },
        ];
    const analyze: Suggestion = { label: tr('Analizza', 'Analyse'), icon: 'scan', plan: { tool: 'analyze_products' } };
    if (scope.value === 'product') {
        analyze.label = tr('Verifica scheda', 'Check product');
        const choices = [analyze];
        const related = page.props.related as ProductChoice[] | undefined;
        const category = (page.props.categoryIds as number[] | undefined)?.[0];
        const brand = (page.props.product as { brand_id?: number } | undefined)?.brand_id;
        if (related?.length)
            choices.push({
                label: tr('Prodotti correlati', 'Related products'),
                icon: 'layers',
                plan: { tool: 'search_products' },
                params: 'selection=' + related.map((p) => p.id).join(','),
            });
        else if (category)
            choices.push({
                label: tr('Stessa categoria', 'Same category'),
                icon: 'folder',
                plan: { tool: 'search_products' },
                params: 'category_id=' + category,
            });
        else if (brand)
            choices.push({
                label: tr('Stessa marca', 'Same brand'),
                icon: 'tag',
                plan: { tool: 'search_products' },
                params: 'brand_id=' + brand,
            });
        return choices;
    }
    const active = new URLSearchParams(params.value);
    const categoryFiltered = Number(active.get('category_id')) > 0 || active.get('missing_category') === 'true';
    const choices: Suggestion[] = [
        categoryFiltered
            ? {
                  label: tr('Senza immagine', 'Missing image'),
                  icon: 'image',
                  plan: { tool: 'search_products', missing_image: true },
              }
            : {
                  label: tr('Senza categoria', 'Uncategorised'),
                  icon: 'folder',
                  plan: { tool: 'search_products', missing_category: true },
              },
        {
            label: tr('Solo bozze', 'Drafts only'),
            icon: 'document',
            plan: { tool: 'search_products', status: 'draft' },
        },
    ];
    if (scope.value === 'selected') {
        analyze.label = tr('Verifica selezione', 'Check selection');
        return [analyze, ...choices];
    }
    choices.push(
        {
            label: tr('Almeno 500 pezzi', 'At least 500 units'),
            icon: 'box',
            plan: { tool: 'search_products', stock: '500', stock_op: 'gte' },
        },
        analyze,
    );
    return choices;
});
let contextVersion = 0;
watch(
    [() => page.url, () => props.selection.join(','), canReadOrders],
    () => {
        contextVersion++;
        scope.value = context.value.scope;
        if (!canReadOrders.value) orderResult.value = undefined;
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
    if (mode.value !== 'closed' && mode.value !== 'mini') change('closed');
    else change(review.value ? 'expanded' : unread.value || !state.value?.settings.enabled ? 'talk' : 'bar');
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
    if (path === 'messages' && response.status === 422) {
        const issue = await response.json().catch(() => null);
        if (issue?.code === 'brand_not_unique')
            throw new Error(
                tr(
                    'Non trovo un marchio univoco. Controlla il nome o seleziona il marchio nei filtri prodotti.',
                    'No unique brand found. Check the name or select the brand in the product filters.',
                ),
            );
    }
    if (path.endsWith('-analysis') && response.status === 412)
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
                  ? 'Filtro non riconosciuto o ambiguo. Prova a precisare la richiesta.'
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
    text.value = '';
    historyOpen.value = false;
    settingsOpen.value = false;
    orderResult.value = undefined;
    scope.value = value && previous.value ? 'previous' : context.value.scope;
    scrollChat();
}
async function summarizeOrders(question: string, work: 'shipment' | 'placed') {
    const query = work === 'shipment' ? '?work=shipment' : '';
    const totals = await api<OrderSummary[] | null>('orders' + query);
    if (!canReadOrders.value) return;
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
}
const canMatch = computed(() => can('products.bulk') && state.value?.settings.enabled);
const canPrint = computed(
    () =>
        canMatch.value &&
        can('products.write') &&
        page.props.configuratorState === 'ready' &&
        !!page.props.configuratorViews?.digest,
);
const review = ref<MatchReview>();
const batch = ref<{ printing: boolean; filters: string; question: string; label: string; after: number }>();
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
            if (!row || row.blocked || !needsAnalysis(row)) continue;
            working.value = analysisProgress.value = tr(
                'AI locale · :current di :total',
                'Local AI · :current of :total',
                { current: index + 1, total: products.length },
            );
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
    const remaining = review.value?.rows
        .filter((row) => !row.selected)
        .map((row) => row.id)
        .join(',');
    const query = remaining && categorySelection(remaining, review.value?.printing);
    discardReview();
    if (query) {
        recentlyClosed.value = productList + '?' + query;
        scope.value = 'previous';
    }
}
async function previewMatches(after: number, analyse = false) {
    if (!canMatch.value || !batch.value || busy.value) return;
    const source = batch.value;
    working.value = source.printing
        ? tr('Cerco i codici stampa…', 'Matching print codes…')
        : tr('Cerco le categorie…', 'Matching categories…');
    error.value = '';
    try {
        const data = await api<MatchPreview>(
            (source.printing ? 'print-matches?' : 'category-matches?') + source.filters,
            {
                after,
                question: source.question,
                thread: thread.value,
            },
        );
        if (!canMatch.value || batch.value !== source) return;
        source.after = after;
        review.value = prepareReview(data, source.printing);
        if (analyse) for (const row of review.value.rows) row.selected = false;
        analysisError.value = '';
        receipt.value = undefined;
        confirmUndo.value = false;
        if (conversation.value) change('expanded');
        else {
            if (mode.value === 'bar') change('mini');
            unread.value = true;
        }
    } catch (e) {
        error.value = (e as Error).message;
        unread.value = !conversation.value;
    } finally {
        working.value = '';
        scrollChat();
    }
    if (analyse && review.value && batch.value === source && !error.value) {
        await analyseMatches(review.value.rows.filter(needsAnalysis).map((row) => row.id));
    }
}
async function commitMatches(selected?: MatchDecision[]) {
    if (!canMatch.value || busy.value || !state.value) return;
    const token = selected ? review.value?.token : receipt.value?.undo;
    if (!token || (!selected && !confirmUndo.value)) return;
    working.value = tr('Elaborazione in corso…', 'Working…');
    error.value = '';
    try {
        const result = await api<Receipt>(
            batch.value?.printing ? 'print-matches' : 'category-matches',
            { token, confirm: true, selected },
            selected ? 'PUT' : 'DELETE',
        );
        if (!canMatch.value) return;
        if (review.value) nextBatch.value = review.value.next;
        receipt.value = result;
        review.value = undefined;
        recentlyClosed.value = '';
        thread.value = result.message.thread;
        scope.value = 'previous';
        state.value.messages = [result.message, ...(state.value.messages ?? [])].slice(0, 100);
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
    return send(label, { label, icon: 'folder', params: query, plan: { tool: 'explain_categories' } });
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
    historyOpen.value = settingsOpen.value = false;
    orderResult.value = undefined;
    nextBatch.value = 0;
    batch.value = {
        printing,
        filters: analysisQuery ?? params.value,
        question,
        label: analysisQuery ? tr('Da verificare', 'Needs review') : scopeLabel.value,
        after: 0,
    };
    return previewMatches(0, !!analysisQuery);
}
function composerKey(event: KeyboardEvent) {
    if (event.isComposing || event.shiftKey) return;
    event.preventDefault();
    if (!event.repeat) void send(text.value);
}
async function send(question: string, shortcut?: Suggestion) {
    question = question.replace(/[\r\n\t]+/g, ' ').trim();
    if (!state.value?.settings.enabled || busy.value || review.value) return;
    if (!question) {
        historyOpen.value = settingsOpen.value = false;
        return change('talk', true);
    }
    const version = contextVersion;
    const currentThread = thread.value;
    const action = shortcut ?? suggestions.value.find((item) => item.label.toLowerCase() === question.toLowerCase());
    const filters = action?.params ?? params.value;
    const analysis = /^(analizza|verifica|controlla)( (la selezione|il catalogo|i prodotti|la scheda))?[.!]?$/i.test(
        question,
    );
    error.value = '';
    orderResult.value = undefined;
    historyOpen.value = settingsOpen.value = false;
    if (!conversation.value) change('talk');
    if (!shortcut && printIntent(question)) {
        await beginMatching(question, undefined, true);
        if (review.value) text.value = '';
        return;
    }
    if (!shortcut && categoryIntent(question)) {
        if (!canMatch.value) {
            error.value = tr(
                'Per abbinare le categorie serve il permesso di modifica multipla prodotti.',
                'Bulk product permission is required to match categories.',
            );
            return;
        }
        await beginMatching(question);
        if (review.value) text.value = '';
        return;
    }
    working.value = tr('Elaborazione in corso…', 'Working…');
    scrollChat();
    try {
        if (action?.orders && orders.value) {
            await summarizeOrders(question, action.orders);
        } else {
            const plan =
                action?.plan ?? (analysis ? { tool: 'analyze_products' } : await api<Plan>('interpret', { question }));
            if (!state.value.tools.includes(plan.tool))
                throw new Error('Richiesta non supportata. Prova una ricerca prodotti.');
            working.value =
                plan.tool === 'analyze_products'
                    ? tr('Analisi in corso…', 'Analysing…')
                    : tr('Ricerca in corso…', 'Searching…');
            const m = await api<Message>('messages?' + filters, {
                thread: currentThread,
                question,
                plan,
            });
            state.value.messages = [m, ...(state.value.messages ?? [])].slice(0, 100);
            recentlyClosed.value = '';
            thread.value = m.thread;
            if (m.filters && version === contextVersion) scope.value = 'previous';
        }
        if (!shortcut) text.value = '';
    } catch (e) {
        error.value = (e as Error).message;
    } finally {
        working.value = '';
        unread.value = !conversation.value && (!action?.orders || !!orderResult.value || !!error.value);
        scrollChat();
    }
}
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
    change('bar');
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
                    @click="change('talk')"
                >
                    <AssistantAvatar class="size-8 shrink-0" :avatar="assistantIdentity()" />
                    <span role="status" class="min-w-0 truncate"
                        >{{ status }}<progress v-if="busy" class="mt-1 block h-1 w-full accent-mare-600"></progress
                    ></span>
                    <Icon name="chevron-down" size="md" class="rotate-180" />
                </button>
                <template v-else>
                    <template v-if="conversation">
                        <div class="flex items-center gap-0.5 pt-1 pb-1.5 ps-1.5 max-[455px]:flex-wrap">
                            <strong class="text-[15px] text-mare-800 max-[455px]:grow">Remo</strong>
                            <span v-if="review" class="min-w-0 flex-1 truncate px-1 text-xs text-zinc-600"
                                >{{ batch?.label }} · {{ tr('Anteprima', 'Preview') }}</span
                            >
                            <label
                                v-else-if="state.settings.enabled"
                                class="relative mx-1 flex min-w-0 flex-1 items-center gap-0.5 rounded text-xs text-zinc-500 focus-within:ring-2 focus-within:ring-mare-500 max-[455px]:order-last max-[455px]:mx-0 max-[455px]:basis-full"
                                :title="scopeLabel"
                            >
                                <span class="truncate">{{ scopeLabel }}</span>
                                <Icon name="chevron-down" size="sm" />
                                <span v-if="!canMatch" class="ms-1 shrink-0 text-[11px] text-zinc-500"
                                    >· {{ tr('Sola lettura', 'Read only') }}</span
                                >
                                <select
                                    v-model="scope"
                                    :disabled="busy"
                                    :aria-label="tr('Cerca in', 'Search in')"
                                    class="absolute inset-0 w-full cursor-pointer opacity-0"
                                >
                                    <option value="all">{{ tr('Tutto il catalogo', 'Full catalogue') }}</option>
                                    <option v-if="context.list" value="page">
                                        {{ tr('Elenco con i filtri attuali', 'Current filtered list') }}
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
                                v-if="state.settings.enabled && !review"
                                icon="history"
                                :label="tr('Conversazioni', 'Conversations')"
                                :aria-pressed="historyOpen"
                                :disabled="busy"
                                @click="
                                    historyOpen = !historyOpen;
                                    settingsOpen = false;
                                "
                            />
                            <RemoButton
                                v-if="state.settings.enabled && !review"
                                icon="plus"
                                :label="tr('Nuova conversazione', 'New conversation')"
                                :disabled="busy"
                                @click="switchThread('')"
                            />
                            <RemoButton
                                v-if="page.props.admin?.owner && state.settings.enabled && !review"
                                icon="settings"
                                :label="tr('Impostazioni', 'Settings')"
                                :aria-pressed="settingsOpen"
                                :disabled="busy"
                                @click="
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
                                @retry="previewMatches(batch?.after ?? 0)"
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
                                    ref="chat"
                                    aria-live="polite"
                                    class="chat space-y-3 overflow-y-auto overscroll-contain px-1.5 py-2 wrap-anywhere"
                                >
                                    <div v-if="!messages.length && !orderResult && !busy" class="leading-relaxed">
                                        <strong>{{ tr('Come posso aiutarti?', 'How can I help?') }}</strong>
                                        <p class="text-zinc-600">
                                            {{
                                                orders
                                                    ? tr(
                                                          'Scegli un riepilogo ordini o cerca nel catalogo.',
                                                          'Choose an order summary or search the catalogue.',
                                                      )
                                                    : tr(
                                                          'Cerca per nome, codice, prezzo o disponibilità. Puoi restringere la ricerca ai risultati precedenti.',
                                                          'Search by name, code, price or stock. Refine the previous results.',
                                                      )
                                            }}
                                        </p>
                                    </div>
                                    <article v-for="(m, i) in messages" :key="i">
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
                                                {{ tr('Perché sono senza categoria?', 'Why are they uncategorised?') }}
                                            </button>
                                        </div>
                                    </article>
                                    <article v-if="canReadOrders && orderResult">
                                        <p class="question">{{ orderResult.question }}</p>
                                        <p class="whitespace-pre-line">{{ orderResult.answer }}</p>
                                        <button type="button" class="result" @click="showResults(orderResult.url)">
                                            {{ tr('Mostra ordini', 'Show orders') }} →
                                        </button>
                                    </article>
                                    <div v-if="canMatch && receipt" class="flex flex-wrap items-center gap-2 text-xs">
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
                                <div class="tips flex flex-wrap gap-1.5 px-0.5 pt-1.5 pb-2.5">
                                    <button
                                        v-if="canMatch && !orders"
                                        type="button"
                                        :disabled="busy"
                                        class="inline-flex items-center gap-1 rounded-full border border-mare-600/30 bg-mare-500/10 px-2 py-1.5 text-xs font-semibold text-mare-800 disabled:opacity-50"
                                        @click="beginMatching(tr('Abbina categorie', 'Match categories'))"
                                    >
                                        <Icon name="layers" size="sm" />{{ tr('Abbina categorie', 'Match categories') }}
                                    </button>
                                    <button
                                        v-if="canPrint && !orders"
                                        type="button"
                                        :disabled="busy"
                                        class="inline-flex items-center gap-1 rounded-full border border-mare-600/30 bg-mare-500/10 px-2 py-1.5 text-xs font-semibold text-mare-800 disabled:opacity-50"
                                        @click="
                                            beginMatching(
                                                tr('Abbina codici stampa', 'Match print codes'),
                                                undefined,
                                                true,
                                            )
                                        "
                                    >
                                        <Icon name="tag" size="sm" />{{
                                            tr('Abbina codici stampa', 'Match print codes')
                                        }}
                                    </button>
                                    <button
                                        v-for="tip in suggestions"
                                        :key="tip.label"
                                        type="button"
                                        class="inline-flex items-center gap-1 rounded-full border border-zinc-200 px-2 py-1.5 text-xs font-medium text-mare-800 hover:bg-mare-500/10 disabled:opacity-50"
                                        :disabled="busy"
                                        @click="send(tip.label, tip)"
                                    >
                                        <Icon :name="tip.icon" size="sm" class="max-sm:hidden" />{{ tip.label }}
                                    </button>
                                </div>
                            </template>
                            <Alert v-if="error" tone="error">{{ error }}</Alert>
                        </div>
                    </template>
                    <form
                        v-if="state.settings.enabled && !review"
                        class="flex items-center gap-1.5"
                        :class="conversation && 'border-t border-zinc-200 pt-2'"
                        @submit.prevent="send(text)"
                    >
                        <button
                            type="button"
                            class="relative shrink-0 rounded-full p-0.5"
                            :aria-label="
                                conversation
                                    ? tr('Riduci a barra', 'Collapse to bar')
                                    : tr('Apri conversazione', 'Open conversation')
                            "
                            @click="change(conversation ? 'bar' : 'talk')"
                        >
                            <AssistantAvatar class="size-10 max-sm:size-8" :avatar="assistantIdentity()" />
                            <span
                                class="absolute right-0.5 bottom-0.5 size-3.5 rounded-full border-2 border-white bg-emerald-500"
                            ></span>
                        </button>
                        <textarea
                            ref="input"
                            rows="2"
                            @keydown.enter="composerKey"
                            v-model="text"
                            :aria-label="tr('Richiesta a Remo', 'Ask Remo')"
                            maxlength="300"
                            autocomplete="off"
                            :placeholder="placeholder"
                            :readonly="busy"
                            class="composer min-w-0 flex-1 resize-none rounded-xl border border-zinc-200 bg-zinc-50 px-3 py-2.5 text-base leading-6 outline-none placeholder:text-zinc-500 focus:border-mare-600 focus:bg-white focus:ring-2 focus:ring-mare-500/15"
                            @focus="mode === 'bar' && change('talk')"
                            @click="mode === 'bar' && change('talk')"
                        />
                        <template v-if="!conversation">
                            <RemoButton icon="minus" :label="tr('Minimizza', 'Minimise')" @click="change('mini')" />
                            <RemoButton
                                icon="chevron-down"
                                class="rotate-180"
                                :label="tr('Apri conversazione', 'Open conversation')"
                                @click="change('talk')"
                            />
                        </template>
                        <button
                            type="submit"
                            class="grid size-[37px] shrink-0 place-items-center rounded-full bg-mare-800 text-white hover:bg-mare-600 disabled:opacity-50"
                            :disabled="busy"
                            :aria-label="tr('Invia', 'Send')"
                        >
                            <Icon class="-rotate-90" name="arrow-right" />
                        </button>
                    </form>
                </template>
            </section>
        </Teleport>
    </template>
</template>
<style scoped>
.remo {
    width: 568px;
    transform: translate(-50%, -100%);
    box-shadow:
        0 12px 40px #18394a24,
        0 3px 10px #18394a12;
}
.composer {
    field-sizing: content;
    min-height: 70px;
    max-height: 142px;
}
.remo[data-mode='bar'] .composer {
    min-height: 58px;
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
