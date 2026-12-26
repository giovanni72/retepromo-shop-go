<script setup lang="ts">
import { usePage, router } from '@inertiajs/vue3';
import { computed, ref, onMounted, nextTick, watch } from 'vue';
import Alert from '../Alert.vue';
import AssistantAvatar from '../catalog/AssistantAvatar.vue';
import { assistantIdentity } from '../../types/assistantIdentity';
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import models from '../../../../internal/shopmodules/ai_models.json';

type Message = { thread: string; question: string; answer: string; filters: string };
type Settings = { enabled: boolean; model: string };
type History = { settings: Settings; messages: Message[] | null; tools: string[] };
const emit = defineEmits<{ available: [enabled: boolean] }>();
const props = defineProps<{ selection: number[] }>();
const page = usePage();
const tr = useInterfaceLanguage({});
const drawer = ref<HTMLDialogElement>();
const end = ref<HTMLElement>();
const input = ref<HTMLInputElement>();
const state = ref<History>();
const settingsOpen = ref(false);
const busy = ref(false);
const error = ref('');
const text = ref('');
const thread = ref('');
const scope = ref('all');
const messages = computed(() => (state.value?.messages ?? []).filter((m) => m.thread === thread.value).reverse());
const threads = computed(() => Array.from(new Map((state.value?.messages ?? []).map((m) => [m.thread, m.question]))));
const list = '/admin/catalog/products';
const current = computed(() => page.url.split('?')[0]);
const product = computed(() => current.value.match(/^\/admin\/catalog\/products\/(\d+)(?:\/|$)/)?.[1]);
const previous = computed(() => messages.value.findLast((m) => m.filters)?.filters);
const examples = [
    'Mostrami i prodotti senza categoria',
    'Trova le bozze senza immagine',
    'Cerca prodotti con almeno 500 pezzi',
];
const context = computed(() =>
    props.selection.length ? 'selected' : product.value ? 'product' : current.value === list ? 'page' : 'all',
);
watch(context, (v) => (scope.value = v), { immediate: true });
async function api<T>(path: string, body?: unknown, method = body ? 'POST' : 'GET'): Promise<T> {
    const response = await fetch('/admin/remo/' + path, {
        method,
        headers: {
            Accept: 'application/json',
            'Content-Type': 'application/json',
            'X-CSRF-TOKEN': page.props.adminCsrfToken ?? '',
        },
        body: body ? JSON.stringify(body) : undefined,
        cache: 'no-store',
        redirect: 'error',
    });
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
async function scroll() {
    await nextTick();
    end.value?.scrollIntoView({ block: 'end' });
    input.value?.focus();
}
function switchThread(value: string) {
    thread.value = value;
    error.value = '';
    text.value = '';
    scope.value = value && previous.value ? 'previous' : context.value;
    void scroll();
}
function params() {
    const url = scope.value === 'previous' ? previous.value : scope.value === 'page' ? page.url : '';
    const query = new URLSearchParams(url?.split('?')[1] ?? '');
    query.delete('page');
    if (scope.value === 'selected') query.set('selection', props.selection.join(','));
    if (scope.value === 'product' && product.value) query.set('id', product.value);
    return query.toString();
}
async function send(question: string) {
    question = question.trim();
    if (!question || !state.value || busy.value) return;
    busy.value = true;
    error.value = '';
    try {
        const filters = params();
        const plan = await api<{ tool: string }>('interpret', { question });
        if (!state.value.tools.includes(plan.tool))
            throw new Error('Richiesta non supportata. Prova una ricerca prodotti.');
        const m = await api<Message>('messages?' + filters, { thread: thread.value, question, plan });
        state.value.messages = [m, ...(state.value.messages ?? [])];
        thread.value = m.thread;
        text.value = '';
        if (m.filters) scope.value = 'previous';
    } catch (e) {
        error.value = (e as Error).message;
    } finally {
        busy.value = false;
        void scroll();
    }
}
async function configure(changes: Partial<Settings>) {
    if (!state.value || busy.value) return;
    busy.value = true;
    error.value = '';
    try {
        await api('settings', { ...state.value.settings, ...changes }, 'PUT');
        await load();
        switchThread('');
    } catch (e) {
        error.value = (e as Error).message;
    } finally {
        busy.value = false;
    }
}
function showResults(url: string) {
    if (!url.startsWith(list + '?')) return;
    drawer.value?.close();
    router.visit(url);
}
</script>
<template>
    <template v-if="state">
        <button
            type="button"
            class="inline-flex shrink-0 items-center gap-1.5 rounded-full border border-zinc-200 p-1 text-sm font-semibold text-mare-900 sm:pe-3"
            :aria-label="tr('Apri Remo', 'Open Remo')"
            @click="
                drawer?.showModal();
                scroll();
            "
        >
            <AssistantAvatar class="size-8" :avatar="assistantIdentity()" /><span class="max-sm:hidden">Remo</span>
        </button>
        <dialog
            ref="drawer"
            :aria-label="tr('Remo amministrazione', 'Remo back office')"
            class="fixed inset-y-0 right-0 left-auto m-0 h-dvh max-h-dvh w-full max-w-[27rem] bg-white text-sm text-zinc-800 shadow-2xl backdrop:bg-zinc-950/20"
        >
            <div class="flex h-full flex-col">
                <header class="flex items-center gap-3 border-b border-zinc-200 p-4">
                    <AssistantAvatar class="size-11" :avatar="assistantIdentity()" />
                    <div class="grow">
                        <strong class="text-lg">Remo</strong>
                        <p class="text-xs text-zinc-500">
                            {{
                                page.props.managedShop
                                    ? tr('Negozio', 'Shop')
                                    : tr('Catalogo centrale', 'Central catalogue')
                            }}
                            · {{ tr('Sola lettura', 'Read only') }}
                        </p>
                    </div>
                    <button
                        v-if="page.props.admin?.owner"
                        type="button"
                        class="text-mare-800"
                        @click="settingsOpen = !settingsOpen"
                    >
                        {{ tr('Impostazioni', 'Settings') }}
                    </button>
                    <button
                        type="button"
                        :aria-label="tr('Chiudi', 'Close')"
                        class="size-8 rounded-full bg-zinc-100 text-xl"
                        @click="drawer?.close()"
                    >
                        ×
                    </button>
                </header>
                <section
                    v-if="page.props.admin?.owner && (settingsOpen || !state.settings.enabled)"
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
                            <option value="">{{ tr('Eredita dal modulo AI', 'Use AI module default') }}</option>
                            <option v-for="model in models" :key="model.id" :value="model.id">{{ model.label }}</option>
                        </select></label
                    >
                </section>
                <template v-if="state.settings.enabled">
                    <div class="flex gap-2 border-b border-zinc-100 p-3">
                        <select
                            :aria-label="tr('Conversazioni', 'Conversations')"
                            class="min-w-0 flex-1 truncate rounded-lg bg-zinc-50 p-2"
                            :disabled="busy"
                            :value="thread"
                            @change="switchThread(($event.target as HTMLSelectElement).value)"
                        >
                            <option value="">{{ tr('Nuova conversazione', 'New conversation') }}</option>
                            <option v-for="[id, title] in threads" :key="id" :value="id">{{ title }}</option>
                        </select>
                        <button
                            type="button"
                            class="px-2 font-semibold text-mare-800"
                            :disabled="busy"
                            @click="switchThread('')"
                        >
                            {{ tr('+ Nuova', '+ New') }}
                        </button>
                    </div>
                    <div class="min-h-0 flex-1 space-y-4 overflow-auto p-5" aria-live="polite">
                        <template v-if="!messages.length">
                            <h2 class="mt-5 text-xl font-semibold">
                                {{ tr('Quali prodotti cerchiamo?', 'Which products are you looking for?') }}
                            </h2>
                            <p class="text-zinc-600">
                                {{
                                    tr(
                                        'Cerca per nome, codice, prezzo o disponibilità. Puoi restringere la ricerca ai risultati precedenti.',
                                        'Search by name, code, price or stock. Refine the previous results.',
                                    )
                                }}
                            </p>
                            <button
                                v-for="example in examples"
                                :key="example"
                                type="button"
                                :disabled="busy"
                                class="block w-full rounded-xl border border-zinc-200 p-3 text-left text-mare-900 hover:bg-mare-50"
                                @click="send(example)"
                            >
                                {{ example }}
                            </button>
                        </template>
                        <article v-for="(m, i) in messages" :key="i" class="space-y-3 wrap-anywhere">
                            <p class="ms-8 rounded-2xl rounded-br-sm bg-mare-800 p-3 text-white">{{ m.question }}</p>
                            <div class="me-4 rounded-2xl rounded-bl-sm bg-zinc-100 p-3">
                                <p class="whitespace-pre-line">{{ m.answer }}</p>
                                <button
                                    v-if="m.filters"
                                    type="button"
                                    class="mt-3 font-semibold text-mare-800"
                                    @click="showResults(m.filters)"
                                >
                                    {{ tr('Apri elenco prodotti →', 'Open products →') }}
                                </button>
                            </div>
                        </article>
                        <p v-if="busy" role="status">{{ tr('Elaborazione in corso…', 'Working…') }}</p>
                        <div ref="end"></div>
                    </div>
                    <form class="space-y-3 border-t border-zinc-200 p-4" @submit.prevent="send(text)">
                        <label class="flex items-center gap-2 text-xs text-zinc-600"
                            >{{ tr('Cerca in', 'Search in') }}
                            <select v-model="scope" :disabled="busy" class="min-w-0 flex-1 rounded-lg bg-zinc-50 p-2">
                                <option value="all">{{ tr('Tutto il catalogo', 'Full catalogue') }}</option>
                                <option v-if="current === list" value="page">
                                    {{ tr('Elenco con i filtri attuali', 'Current filtered list') }}
                                </option>
                                <option v-if="selection.length" value="selected">
                                    {{ selection.length }} {{ tr('prodotti selezionati', 'selected products') }}
                                </option>
                                <option v-if="product" value="product">
                                    {{ tr('Prodotto #', 'Product #') }}{{ product }}
                                </option>
                                <option v-if="previous" value="previous">
                                    {{ tr('Risultati precedenti', 'Previous results') }}
                                </option>
                            </select></label
                        >
                        <div class="flex gap-2">
                            <input
                                ref="input"
                                v-model="text"
                                :aria-label="tr('Richiesta a Remo', 'Ask Remo')"
                                maxlength="300"
                                :placeholder="tr('Scrivi a Remo…', 'Write to Remo…')"
                                :disabled="busy"
                                class="min-w-0 flex-1 rounded-xl border border-zinc-300 p-3"
                            />
                            <button
                                class="rounded-xl bg-mare-800 px-4 font-semibold text-white disabled:opacity-50"
                                :disabled="busy || !text.trim()"
                            >
                                {{ tr('Invia', 'Send') }}
                            </button>
                        </div>
                    </form>
                </template>
                <Alert v-if="error" tone="error">{{ error }}</Alert>
            </div>
        </dialog>
    </template>
</template>
