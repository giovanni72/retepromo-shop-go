<script setup lang="ts">
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import quoteMessages from '../../../translations/ui/quote.json';
import { router, usePage } from '@inertiajs/vue3';
import { useRemoDock } from '../../composables/remoDock';
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue';
import { useCommercialAssistant } from '../../composables/commercialAssistant';
import { useStoreMoney } from '../../composables/storeMoney';
import { useRegionalFormat } from '../../composables/regionalFormat';
import PriceAmount from '../PriceAmount.vue';
import CatalogImage from './CatalogImage.vue';
import ColorSwatch from './ColorSwatch.vue';
import AssistantProposals from './AssistantProposals.vue';
import AssistantBrief from './AssistantBrief.vue';
import AssistantAvatar from './AssistantAvatar.vue';
import { assistantIdentity } from '../../types/assistantIdentity';

const {
    tr,
    runningQuote,
    budgetNotice,
    estimating,
    estimateError,
    extras,
    remaining,
    addPrint,
    changePrint,
    toClassic,
    loadClassic,
    path,
    history,
    busy,
    checking,
    error,
    filter,
    results,
    proposals,
    guide,
    alternatives,
    omitted,
    exhausted,
    resumeCard,
    product,
    detail,
    colors,
    matches,
    color,
    visible,
    lines,
    amounts,
    total,
    target,
    compare,
    quotes,
    label,
    run,
    reset,
    restore,
    back,
    browse,
    choose,
    pick,
    send,
    quote,
    stage,
    supply,
    technique,
    position,
    match,
    setMode,
    synchronize,
    selectTechnique,
    question,
    narrow,
    tags,
    facets,
    traits,
    suggestions,
    print,
    totals,
    photo,
    edit,
} = useCommercialAssistant();
const { money } = useRegionalFormat();
const { priceParts, currency } = useStoreMoney();
const dock = useRemoDock();
const page = usePage();
const assistant = computed(() => assistantIdentity(page.props.storeStyle));
const reviewHost = ref<HTMLElement>();
const addingPrint = ref(false);
watch(stage, () => {
    addingPrint.value = false;
});
function chooseExtra(event: Event) {
    addPrint(Number((event.target as HTMLSelectElement).value));
    addingPrint.value = false;
}
const inClassic = ref(false);
const panel = ref<HTMLElement>();
const embedded = computed(
    () => !inClassic.value && !!dock.host && !!detail.value?.variants.length && dock.slug === product.value?.slug,
);
const destination = computed(() => (embedded.value && dock.host ? dock.host : 'body'));
watch(
    [reviewHost, () => dock.classic, () => quotes.value[0], embedded],
    ([host, api, price, active], _, cleanup) => {
        if (!host || !active || !api?.review || !price || stage.value !== 4) return;
        const amount = totals.value[0]?.amount;
        if (!amount) return;
        api.review({
            host,
            draft: toClassic(),
            gross: String(amount.gross),
            revision: price.revision,
            currency: price.currency,
            refresh: () => {
                void run(() => quote());
            },
        });
        cleanup(() => api.review(null));
    },
    { flush: 'post' },
);
function closeDialog() {
    if (panel.value instanceof HTMLDialogElement) panel.value.close();
}
function showDialog() {
    if (panel.value instanceof HTMLDialogElement && !panel.value.open) panel.value.showModal();
}
watch(
    [() => dock.slug, () => dock.host],
    ([slug]) => {
        if (slug && dock.host) void restore(slug);
    },
    { immediate: true },
);
watch([embedded, photo, product], () => {
    dock.selected = embedded.value ? product.value!.slug : '';
    dock.photo = embedded.value ? (photo.value ?? '') : '';
});
onUnmounted(() => {
    dock.assist = undefined;
    dock.showClassic = undefined;
    dock.selected = '';
    dock.photo = '';
});
function revealQuote() {
    requestAnimationFrame(() => {
        if (!embedded.value) return;
        document.getElementById('product-quote')?.scrollIntoView({
            block: 'start',
            behavior: window.matchMedia('(prefers-reduced-motion: reduce)').matches ? 'instant' : 'smooth',
        });
    });
}
async function showSelection() {
    const card = product.value;
    if (!card) {
        await nextTick();
        showDialog();
        return;
    }
    inClassic.value = false;
    if (dock.slug === card.slug) {
        await nextTick();
        revealQuote();
        return;
    }
    router.visit(path('/products/' + encodeURIComponent(card.slug)), {
        onSuccess: () => {
            closeDialog();
            revealQuote();
        },
    });
}
async function selectCard(card: NonNullable<typeof product.value>, resume = false) {
    await run(() => choose(card, proposals.value && !resume ? null : undefined));
    if (product.value?.slug === card.slug) await showSelection();
}
async function otherModels() {
    back();
    inClassic.value = false;
    await nextTick();
    showDialog();
    focusInput();
}
async function classic() {
    if (!dock.classic || busy.value) return;
    if (supply.value === 'printed' && total.value && !quotes.value.length && technique.value && position.value) {
        await run(() => quote(false));
        if (error.value) return;
    }
    if (!embedded.value || !dock.classic) return;
    dock.classic.apply(toClassic());
    dock.error = '';
    inClassic.value = true;
}
onMounted(() => {
    dock.showClassic = classic;
    dock.assist = async (card) => {
        if (busy.value || !dock.classic) return;
        const draft = dock.classic.read();
        if (!draft) {
            dock.error = tr('Wait for the quote and check your selections before switching.');
            return;
        }
        dock.pending = true;
        dock.error = '';
        try {
            await run(async () => {
                const final = await loadClassic(card, draft);
                if (dock.slug !== card.slug) return;
                inClassic.value = false;
                if (total.value && supply.value && (final || draft.prints.length)) await quote(final);
            });
            await nextTick();
            if (!embedded.value) dock.error = error.value || tr('Try again');
        } finally {
            dock.pending = false;
        }
    };
});

const qt = useInterfaceLanguage(quoteMessages, 'configurator');
const phases = computed(() => [
    qt('Supply'),
    qt('Colours and quantities'),
    tr('Printing'),
    qt('Artwork and confirmation'),
]);
const supplyStep = ref(false);
const phase = computed(() => (stage.value === 2 && (!supply.value || supplyStep.value) ? 1 : stage.value));
watch([product, stage], () => {
    supplyStep.value = false;
});
function goPhase(n: number) {
    if (busy.value) return;
    if (n <= 2) {
        edit();
        nextTick(() => {
            supplyStep.value = n === 1;
        });
    } else navigate(n);
}
function chooseSupply(mode: 'plain' | 'printed') {
    setMode(mode);
    supplyStep.value = false;
}
const chat = ref<HTMLElement>();
const body = ref<HTMLElement>();
const message = ref('');
const quiet = ref(false);
const expanded = ref(false);
const workspace = ref<HTMLElement>();
const starters = computed(() => {
    const categories = page.props.catalogNavigation?.categories ?? [];
    const clothing = categories.some((c) => /polo|t-shirt|abbigliamento|magliett|clothing/i.test(c.name));
    const gifts = categories.some((c) => /gadget|borracc|regal|penne|tazze|omagg|gift|mug/i.test(c.name));
    const suggestions = [
        { label: tr('Corporate gifts'), text: tr('Suggest some gifts I can give away with my logo') },
        { label: tr('Trade fair or event'), text: tr('I need ideas for giveaways at a trade fair.') },
    ];
    if (clothing)
        suggestions.push({ label: tr('Team clothing'), text: tr('Help me choose personalised clothing for my team.') });
    if (categories.length && !gifts) {
        const category = categories.find((c) => c.depth > 0) ?? categories[0];
        suggestions.splice(0, 1, {
            label: category.name,
            text: tr('Help me choose from :category.', { category: category.name }),
        });
    }
    return [
        ...suggestions,
        { label: tr('I have a budget'), text: tr('I have a budget to stick to. Can you help me choose?') },
        { label: tr('Compare products'), text: tr('I want to compare products. Where should I start?') },
        { label: tr('How do I get a quote?'), text: tr('How do I get a quote?') },
    ];
});
function editPreference(text: string) {
    message.value = text;
    nextTick(() => {
        const input = panel.value?.querySelector<HTMLInputElement>('form input');
        input?.focus();
        const number = text.match(/[0-9]+(?:[.,][0-9]+)*/);
        if (input && number?.index !== undefined)
            input.setSelectionRange(number.index, number.index + number[0].length);
    });
}
function ask(text: string) {
    if (busy.value) return;
    message.value = text;
    void submit();
}
function compareOffers() {
    if (body.value) body.value.scrollTop = 0;
    if (workspace.value && body.value && workspace.value.scrollHeight > workspace.value.clientHeight)
        workspace.value.scrollTop = body.value.offsetTop;
}
watch(guide.comparing, () => nextTick(compareOffers));
let timer: number;
function welcome() {
    quiet.value = false;
    window.clearTimeout(timer);
    timer = window.setTimeout(() => (quiet.value = true), 9000);
}
onMounted(welcome);
onUnmounted(() => window.clearTimeout(timer));
const intro = computed(() => !product.value && !results.value && !history.value.length);

const currentColor = computed(() => colors.value.find((c) => c.id === color.value));
const options = computed(() => quotes.value[0]?.options ?? []);
const selected = computed(() => match.value.choice);
watch(question, () =>
    nextTick(() => {
        if (chat.value) chat.value.scrollTop = chat.value.scrollHeight;
    }),
);
function scroll() {
    if (chat.value) chat.value.scrollTop = chat.value.scrollHeight;
    if (body.value) body.value.scrollTop = 0;
    if (
        workspace.value &&
        chat.value &&
        !product.value &&
        workspace.value.scrollHeight > workspace.value.clientHeight
    ) {
        const last = chat.value.querySelector<HTMLElement>('.msg:last-of-type');
        workspace.value.scrollTop = Math.max(0, (last?.offsetTop ?? 0) - 12);
    }
}
watch([stage, history, results], () => nextTick(scroll));
function focusInput() {
    panel.value?.querySelector<HTMLInputElement>('form input')?.focus();
}
async function open() {
    showDialog();
    if (!window.matchMedia('(pointer:coarse)').matches) focusInput();
    await restore();
    if (product.value && !embedded.value) back();
    await nextTick();
    scroll();
}
function startOver() {
    reset();
    message.value = '';
    nextTick(focusInput);
}
async function submit() {
    const q = message.value.trim();
    if (!q || busy.value) return;
    message.value = '';
    supplyStep.value = false;
    const previous = product.value;
    await run(() => send(q));
    if (previous !== product.value) await showSelection();
    if (error.value && !message.value) message.value = q;
    await nextTick();
    if (!window.matchMedia('(pointer:coarse)').matches) focusInput();
}
function navigate(n: number) {
    if (busy.value || n === stage.value) return;
    if (n === 1) void otherModels();
    if (n === 2) edit();
    if (n === 3) void run(() => quote(false));
    if (n === 4) void run(() => quote());
}
function updateComparison(e: Event) {
    compare.value = Number((e.target as HTMLInputElement).value);

    error.value = '';
}
</script>
<template>
    <Teleport :to="destination">
        <div class="remo">
            <button
                v-if="!embedded"
                id="launch"
                type="button"
                :class="{ quiet }"
                aria-haspopup="dialog"
                :aria-label="assistant.name + ' · ' + tr('AI assistant')"
                @click="open"
            >
                <span
                    ><b>{{ tr('Need help?') }}</b><small>{{ assistant.name }} · {{ tr('AI assistant') }} ↗</small></span
                ><AssistantAvatar :avatar="assistant" />
            </button>
            <component
                :is="embedded ? 'section' : 'dialog'"
                ref="panel"
                class="remo-panel"
                :class="{
                    intro,
                    expanded,
                    shopping: !intro && !product && !!results?.total,
                    embedded,
                    consulting: !intro && !product && !results?.total,
                    happy: stage === 4,
                    thinking: busy,
                }"
                :aria-label="assistant.name + ' · ' + tr('AI assistant')"
                @close="welcome"
            >
                <header v-if="!embedded">
                    <div class="mark">
                        <AssistantAvatar :avatar="assistant" /> {{ assistant.name }}
                        <small>{{ tr('AI assistant') }}</small>
                    </div>
                    <div class="row">
                        <button v-if="!intro" id="reset" :disabled="busy" @click="startOver">
                            {{ tr('Start over') }}
                        </button>
                        <button
                            class="round expand"
                            :aria-label="expanded ? tr('Reduce window') : tr('Expand window')"
                            :aria-pressed="expanded"
                            @click="expanded = !expanded"
                        >
                            <svg
                                viewBox="0 0 24 24"
                                fill="none"
                                stroke="currentColor"
                                stroke-width="1.8"
                                aria-hidden="true"
                            >
                                <path
                                    :d="
                                        expanded
                                            ? 'M9 3v6H3m12 12v-6h6M3 9l6-6m6 18 6-6'
                                            : 'M9 3H3v6m12 12h6v-6M3 3l7 7m11 11-7-7'
                                    "
                                />
                            </svg></button
                        ><button class="round" :aria-label="tr('Close')" @click="closeDialog">×</button>
                    </div>
                </header>
                <AssistantBrief
                    v-if="proposals && !product"
                    :data="proposals"
                    :supply="supply"
                    :busy="busy"
                    @ask="ask"
                    @edit="editPreference"
                />
                <div v-if="intro" id="welcome">
                    <span class="spark" aria-hidden="true">✦</span
                    ><span class="spark second" aria-hidden="true">✦</span>
                    <AssistantAvatar :avatar="assistant" />
                    <h1>{{ tr('Hi, I’m') }} <em>{{ assistant.name }}!</em></h1>
                    <p>
                        {{
                            tr(
                                'Tell me what you have in mind. We can choose a product, compare prices and prepare a quote together.',
                            )
                        }}
                    </p>
                    <div class="starters">
                        <button
                            v-for="suggestion in starters"
                            :key="suggestion.label"
                            :disabled="busy"
                            @click="ask(suggestion.text)"
                        >
                            {{ suggestion.label }} <span aria-hidden="true">↗</span>
                        </button>
                    </div>
                    <form @submit.prevent="submit">
                        <input
                            v-model="message"
                            maxlength="500"
                            :aria-label="
                                tr('Tell me about your project. I can suggest ideas or help you find an item.')
                            "
                            :placeholder="tr('Tell me what you need…')"
                            autocomplete="off"
                        /><button :aria-label="tr('Send')" :disabled="busy">↑</button>
                    </form>
                </div>
                <div v-else id="workspace" ref="workspace">
                    <aside>
                        <div class="identity">
                            <AssistantAvatar :avatar="assistant" /><strong>{{ assistant.name }}</strong
                            ><small>{{ tr('AI assistant') }}</small>
                        </div>
                        <div id="messages" ref="chat" role="log">
                            <p
                                v-for="(m, i) in embedded ? history.slice(-3) : history"
                                :key="i"
                                class="msg"
                                :class="{ user: m.user }"
                            >
                                {{ m.text }}
                            </p>
                            <p v-if="question && (!product || embedded)" class="msg guide">{{ question }}</p>
                            <button
                                v-if="!product && results?.next_pack"
                                type="button"
                                class="link"
                                :disabled="busy"
                                @click="
                                    message = tr('Check :count pieces', { count: results.next_pack });
                                    submit();
                                "
                            >
                                {{ tr('Check :count pieces', { count: results.next_pack }) }}
                            </button>
                            <div v-if="busy && !embedded" class="progress" role="status">
                                <i aria-hidden="true"></i
                                >{{ checking ? tr('Checking the catalogue and prices…') : tr('Reading your request…') }}
                            </div>
                            <div v-else-if="proposals && !product && !results?.next_pack" class="replies">
                                <button
                                    v-if="proposals.quantity && proposals.limits?.total != null && !proposals.shipping"
                                    @click="ask(tr('Maximum quantity'))"
                                >
                                    {{ tr('Maximum quantity') }}
                                </button>
                                <template v-if="!proposals.quantity && !proposals.maximize && !proposals.needs_total">
                                    <button
                                        v-for="qty in [100, 200, 500]"
                                        :key="qty"
                                        @click="ask(tr('Check :count pieces', { count: qty }))"
                                    >
                                        {{ tr(':count pieces', { count: qty }) }}
                                    </button>
                                </template>
                                <button v-if="!proposals.occasion" @click="ask(tr('For a trade fair'))">
                                    {{ tr('For a trade fair') }}
                                </button>
                                <button v-if="proposals.total > 1" @click="ask(tr('Which one would you choose?'))">
                                    {{ tr('Which one would you choose?') }}
                                </button>
                                <button v-if="proposals.shipping" @click="ask(tr('Shipping excluded.'))">
                                    {{ tr('Shipping excluded.') }}
                                </button>
                                <button
                                    v-if="!proposals.total && proposals.budget"
                                    @click="ask(tr('Remove the budget'))"
                                >
                                    {{ tr('Remove the budget') }}
                                </button>
                            </div>
                        </div>
                        <form @submit.prevent="submit">
                            <input
                                v-model="message"
                                :maxlength="product ? 120 : 500"
                                :aria-label="tr('Write a message')"
                                :placeholder="tr('Write a message')"
                                autocomplete="off"
                            /><button :disabled="busy || !message.trim()" :aria-label="tr('Send')">↑</button>
                        </form>
                        <button v-if="embedded && results" class="link" :disabled="busy" @click="otherModels">
                            {{ tr('Other models') }} ↗
                        </button>
                    </aside>
                    <div v-if="product || results?.total" class="content" ref="body" :aria-busy="busy">
                        <nav v-if="embedded" class="phases" :aria-label="tr('Quote')">
                            <button
                                v-for="(name, i) in phases"
                                v-show="dock.printable || i === 1 || i === 3"
                                :key="i"
                                :aria-current="phase === i + 1 ? 'step' : undefined"
                                :disabled="
                                    busy ||
                                    (i === 1 && !supply) ||
                                    (i === 2 && (supply !== 'printed' || !total)) ||
                                    (i === 3 && (!total || !supply || (supply === 'printed' && !runningQuote?.amount)))
                                "
                                @click="goPhase(i + 1)"
                            >
                                <span>{{
                                    phase > i + 1 && !(i === 2 && supply === 'plain')
                                        ? '✓'
                                        : dock.printable
                                          ? i + 1
                                          : i === 1
                                            ? 1
                                            : 2
                                }}</span
                                >{{ name }}
                            </button>
                        </nav>
                        <fieldset :disabled="busy" class="min-w-0">
                            <p
                                v-for="extra in embedded || stage === 3 ? [] : extras"
                                :key="extra.id"
                                class="line text-sm"
                            >
                                + {{ extra.position }} · {{ extra.technique }} {{ extra.a3 ? 'A3' : '' }}
                            </p>
                            <section v-if="stage === 1">
                                <template v-if="results">
                                    <div v-if="!proposals || resumeCard" class="between">
                                        <button v-if="resumeCard" class="link" @click="selectCard(resumeCard, true)">
                                            ← {{ tr('Resume quote') }} · {{ resumeCard.model }}
                                        </button>
                                        <h2 v-if="!proposals">{{ results.total + ' ' + tr('Items') }}</h2>
                                        <strong v-if="target">{{ target }} {{ tr('pcs') }}</strong>
                                    </div>
                                    <p v-if="filter?.partial" class="error">
                                        {{ tr('Some criteria were not applied. Check the selection.') }}
                                    </p>
                                    <AssistantProposals
                                        v-if="proposals"
                                        :data="proposals"
                                        :name="assistant.name"
                                        :guide="guide"
                                        :has-previous="!!omitted.length"
                                        :exhausted="exhausted"
                                        @choose="selectCard"
                                        @alternatives="(first) => run(() => alternatives(first))"
                                    />
                                    <template v-else>
                                        <div v-if="facets.length" class="facets">
                                            <button v-for="k in facets" :key="k" @click="narrow(k)">
                                                {{ tags[k] }}
                                            </button>
                                        </div>
                                        <div class="cards">
                                            <button
                                                v-for="card in results.items"
                                                :key="card.slug"
                                                class="card"
                                                :class="{ suggested: suggestions.includes(card) }"
                                                @click="selectCard(card)"
                                            >
                                                <div class="pic">
                                                    <CatalogImage
                                                        v-if="card.image"
                                                        :url="card.image"
                                                        :photo="card.photo"
                                                        slot-size="tile"
                                                        alt=""
                                                    />
                                                </div>
                                                <small
                                                    >{{ card.brand_name ? card.brand_name + ' · ' : ''
                                                    }}{{ card.model }}</small
                                                ><b>{{ card.name }}</b>
                                                <small v-if="traits(card).length">{{
                                                    traits(card)
                                                        .map((k) => tags[k])
                                                        .join(' · ')
                                                }}</small>
                                                <strong
                                                    >{{ tr('From') }}
                                                    <PriceAmount
                                                        :parts="priceParts(card.net_cents, card.price_cents)"
                                                    />
                                                    ↗</strong
                                                >
                                            </button>
                                        </div>
                                        <div v-if="results.last > 1" class="between pagination">
                                            <button
                                                class="secondary"
                                                :disabled="results.page <= 1"
                                                @click="run(() => browse(filter!, results!.page - 1))"
                                            >
                                                ← {{ tr('Previous') }}</button
                                            >{{ results.page }} / {{ results.last }}
                                            <button
                                                class="secondary"
                                                :disabled="results.page >= results.last"
                                                @click="run(() => browse(filter!, results!.page + 1))"
                                            >
                                                {{ tr('Next') }} →
                                            </button>
                                        </div>
                                    </template>
                                </template>
                            </section>
                            <section v-else-if="product && detail && !embedded && detail.variants.length">
                                <h2>{{ product.name }}</h2>
                                <a :href="path('/products/' + encodeURIComponent(product.slug))">{{
                                    tr('Open the product page for this item.')
                                }}</a>
                            </section>
                            <section v-else-if="product && detail && stage === 2">
                                <p v-if="embedded && !dock.printable">
                                    {{ tr('This item is only available without printing.') }}
                                </p>
                                <h2 v-if="!embedded">{{ product.name }}</h2>
                                <small v-if="!embedded">{{ product.brand_name }} · {{ product.model }}</small>
                                <h2 v-if="embedded && phase === 1">{{ qt('Supply') }}</h2>
                                <div v-if="embedded && dock.printable && phase === 1" class="supply">
                                    <button
                                        class="secondary"
                                        :aria-pressed="supply === 'plain'"
                                        @click="chooseSupply('plain')"
                                    >
                                        {{ tr('Plain') }}
                                    </button>
                                    <button
                                        class="secondary"
                                        :aria-pressed="supply === 'printed'"
                                        @click="chooseSupply('printed')"
                                    >
                                        {{ tr('Personalised') }}
                                    </button>
                                </div>
                                <div v-if="detail.variants.length && (phase === 2 || !embedded)" class="config">
                                    <div class="pic">
                                        <CatalogImage v-if="photo" :url="photo" slot-size="tile" :alt="product.name" />
                                    </div>
                                    <div>
                                        <template v-if="colors.length">
                                            <b
                                                >{{ tr('Colour') }} ·
                                                {{ currentColor?.name || tr('Choose a colour') }}</b
                                            >
                                            <div class="swatches">
                                                <button
                                                    v-for="c in colors"
                                                    :key="c.id"
                                                    :class="{ chosen: color === c.id }"
                                                    :title="c.name"
                                                    :aria-label="c.name"
                                                    :aria-pressed="color === c.id"
                                                    @click="pick(c.id)"
                                                >
                                                    <ColorSwatch
                                                        v-if="c.swatch?.image || c.swatch?.hex_codes?.length"
                                                        :swatch="c.swatch"
                                                    /><span v-else>{{ c.name.slice(0, 2) }}</span>
                                                </button>
                                            </div>
                                            <div v-if="matches.length > 1" class="row flex-wrap">
                                                <button
                                                    v-for="c in matches"
                                                    :key="c.id"
                                                    class="link"
                                                    @click="pick(c.id)"
                                                >
                                                    {{ c.name }}
                                                </button>
                                            </div>
                                        </template>
                                        <b v-if="visible.length">{{ tr('Quantity') }}</b>
                                        <p v-if="detail.minimum > 1 || detail.pack > 1">
                                            {{ tr('Minimum') }} {{ detail.minimum }} · {{ tr('Pack size') }}
                                            {{ detail.pack }}
                                        </p>
                                        <div class="sizes">
                                            <label v-for="v in visible" :key="v.id"
                                                >{{ label(v, false) }}
                                                <input
                                                    type="number"
                                                    min="0"
                                                    :step="detail.pack"
                                                    :max="v.limit"
                                                    :disabled="!v.limit"
                                                    :aria-label="label(v)"
                                                    placeholder="0"
                                                    :value="amounts[v.id] || ''"
                                                    @input="
                                                        amounts[v.id] = Math.max(
                                                            0,
                                                            Number(($event.target as HTMLInputElement).value),
                                                        )
                                                    "
                                                />
                                                <small v-if="detail.managed">{{ v.limit }} {{ tr('available') }}</small>
                                            </label>
                                        </div>
                                    </div>
                                </div>
                                <a
                                    v-else-if="!detail.variants.length"
                                    class="link"
                                    :href="path('/products/' + encodeURIComponent(product.slug))"
                                    >{{ tr('Open the product page for this item.') }}</a
                                >
                                <div v-for="v in embedded ? [] : lines" :key="v.id" class="line">
                                    <span>{{ label(v) }} × {{ amounts[v.id] }}</span
                                    ><button
                                        class="round"
                                        :aria-label="tr('Remove') + ' ' + label(v)"
                                        @click="delete amounts[v.id]"
                                    >
                                        ×
                                    </button>
                                </div>
                                <div v-if="!embedded" class="summary between">
                                    <h3>{{ total }} {{ tr('pcs') }}</h3>
                                    <span v-if="target && target !== total"
                                        >{{ tr('Requested') }} · {{ target }} {{ tr('pcs') }}</span
                                    >
                                </div>
                                <div v-if="!embedded || phase === 2" class="actions">
                                    <button v-if="embedded && dock.printable" class="secondary" @click="goPhase(1)">
                                        ← {{ qt('Supply') }}
                                    </button>
                                    <button v-if="!embedded" class="secondary" @click="navigate(1)">
                                        ← {{ tr('Products') }}</button
                                    ><button
                                        class="primary"
                                        :disabled="!total || !supply"
                                        @click="navigate(supply === 'plain' ? 4 : 3)"
                                    >
                                        {{ supply === 'plain' ? tr('Calculate quote') : tr('Continue') }} →
                                    </button>
                                </div>
                            </section>
                            <section v-else-if="product && stage === 3 && quotes[0]">
                                <h2>{{ tr('Printing') }}</h2>
                                <small>{{ product.name }} · {{ total }} {{ tr('pcs') }}</small>
                                <div class="config">
                                    <div class="pic">
                                        <CatalogImage v-if="photo" :url="photo" slot-size="tile" :alt="product.name" />
                                    </div>
                                    <div>
                                        <label class="choice" :class="{ selected: supply === 'plain' }"
                                            ><input
                                                type="radio"
                                                name="print"
                                                :checked="supply === 'plain'"
                                                @change="setMode('plain')"
                                            /><b>{{ tr('Without printing') }}</b></label
                                        >
                                        <label
                                            v-if="options.length"
                                            class="choice"
                                            :class="{ selected: supply === 'printed' }"
                                            ><input
                                                type="radio"
                                                name="print"
                                                :checked="supply === 'printed'"
                                                @change="setMode('printed')"
                                            /><b>{{ tr('Add printing') }}</b></label
                                        >
                                        <p v-else class="muted">{{ tr('No printing options for this selection.') }}</p>
                                        <template v-if="supply === 'printed' && options.length">
                                            <label class="line"
                                                >{{ tr('Technique')
                                                }}<select
                                                    :value="match.type"
                                                    @change="
                                                        selectTechnique(($event.target as HTMLSelectElement).value)
                                                    "
                                                >
                                                    <option disabled value="">{{ tr('Choose') }}</option>
                                                    <option v-for="name in match.types" :key="name" :value="name">
                                                        {{ name }}
                                                    </option>
                                                </select></label
                                            >
                                            <label v-if="match.type" class="line"
                                                >{{ tr('Position')
                                                }}<select
                                                    :value="selected?.position ?? ''"
                                                    @change="
                                                        position = ($event.target as HTMLSelectElement).value;
                                                        synchronize();
                                                    "
                                                >
                                                    <option disabled value="">{{ tr('Choose') }}</option>
                                                    <option
                                                        v-for="o in match.positions"
                                                        :key="o.combination_id"
                                                        :value="o.position"
                                                    >
                                                        {{ o.position }}
                                                    </option>
                                                </select></label
                                            >
                                            <label
                                                v-if="
                                                    print &&
                                                    selected &&
                                                    selected.a3_net != null &&
                                                    selected.a3_gross != null
                                                "
                                                class="line"
                                                >{{ tr('Format')
                                                }}<select v-model="print.a3">
                                                    <option :value="false">A4</option>
                                                    <option :value="true">A3</option>
                                                </select></label
                                            >
                                            <div
                                                v-for="(extra, index) in extras"
                                                :key="extra.positionId"
                                                class="extra-print"
                                            >
                                                <div class="between">
                                                    <b>{{ extra.position }}</b>
                                                    <button
                                                        type="button"
                                                        class="round"
                                                        :aria-label="tr('Remove') + ' ' + extra.position"
                                                        @click="extras.splice(index, 1)"
                                                    >
                                                        ×
                                                    </button>
                                                </div>
                                                <select
                                                    :aria-label="tr('Technique') + ' · ' + extra.position"
                                                    :value="extra.id"
                                                    @change="
                                                        changePrint(
                                                            index,
                                                            Number(($event.target as HTMLSelectElement).value),
                                                        )
                                                    "
                                                >
                                                    <option
                                                        v-for="o in options.filter(
                                                            (o) => o.position_id === extra.positionId,
                                                        )"
                                                        :key="o.combination_id"
                                                        :value="o.combination_id"
                                                    >
                                                        {{ o.technique }}
                                                    </option>
                                                </select>
                                                <label
                                                    v-if="
                                                        options.some(
                                                            (o) =>
                                                                o.combination_id === extra.id &&
                                                                o.a3_gross != null &&
                                                                o.a3_net != null,
                                                        )
                                                    "
                                                    class="line"
                                                    >{{ tr('Format') }}
                                                    <select v-model="extra.a3">
                                                        <option :value="false">A4</option>
                                                        <option :value="true">A3</option>
                                                    </select>
                                                </label>
                                            </div>
                                            <div v-if="print && remaining.length" class="extra-print">
                                                <button
                                                    class="link"
                                                    :aria-expanded="addingPrint"
                                                    @click="addingPrint = !addingPrint"
                                                >
                                                    {{ addingPrint ? '−' : '+' }} {{ tr('Add another print') }}
                                                </button>
                                                <select
                                                    v-if="addingPrint"
                                                    :aria-label="tr('Position and technique')"
                                                    @change="chooseExtra"
                                                >
                                                    <option value="" disabled selected>
                                                        {{ tr('Position and technique') }}
                                                    </option>
                                                    <option
                                                        v-for="o in remaining"
                                                        :key="o.combination_id"
                                                        :value="o.combination_id"
                                                    >
                                                        {{ o.position }} · {{ o.technique }}
                                                    </option>
                                                </select>
                                            </div>
                                        </template>
                                    </div>
                                </div>
                                <div v-if="!embedded" class="summary">
                                    <div class="line">
                                        {{ tr('Goods') }}<b>{{ money(quotes[0].goods_net, quotes[0].currency) }}</b>
                                    </div>
                                    <div v-if="print && selected" class="line">
                                        {{ tr('Printing incl. setup')
                                        }}<b>{{ money(totals[0].amount!.printNet, quotes[0].currency) }}</b>
                                    </div>
                                    <div v-if="print || supply === 'plain'" class="line">
                                        {{ tr('Net') }}
                                        <h3>{{ money(totals[0].amount!.net, quotes[0].currency) }}</h3>
                                    </div>
                                </div>
                                <label v-if="compare" class="line"
                                    >{{ tr('Compare with (pcs)')
                                    }}<input
                                        type="number"
                                        class="number"
                                        min="0"
                                        max="999999"
                                        :value="compare"
                                        @change="updateComparison"
                                /></label>
                                <div class="actions">
                                    <button class="secondary" @click="navigate(2)">← {{ tr('Quantity') }}</button
                                    ><button
                                        class="primary"
                                        :disabled="supply === 'printed' && !print"
                                        @click="navigate(4)"
                                    >
                                        {{ tr('Calculate quote') }} →
                                    </button>
                                </div>
                            </section>
                            <section v-else-if="product && stage === 4">
                                <h2>{{ tr('Your quote') }}</h2>
                                <div v-if="!embedded" class="row my-4">
                                    <div class="pic mini">
                                        <CatalogImage v-if="photo" :url="photo" slot-size="preview" alt="" />
                                    </div>
                                    <div>
                                        <b>{{ product.name }}</b><br /><small
                                            >{{ product.model }} ·
                                            {{
                                                selected
                                                    ? selected.position + ' · ' + selected.technique
                                                    : tr('Without printing')
                                            }}
                                            {{ selected?.a3_net != null ? (print?.a3 ? 'A3' : 'A4') : '' }}</small
                                        >
                                    </div>
                                </div>
                                <div class="between flex-wrap">
                                    <label
                                        >{{ tr('Compare with (pcs)') }}
                                        <input
                                            type="number"
                                            class="number"
                                            min="1"
                                            max="999999"
                                            :value="compare || ''"
                                            @input="updateComparison"
                                            @keydown.enter.prevent="run(() => quote())" /></label
                                    ><button class="primary" @click="run(() => quote())">{{ tr('Compare') }}</button>
                                </div>
                                <div v-if="!embedded || totals.length > 1" class="bill">
                                    <template v-for="{ price, amount } in totals" :key="price.quantity">
                                        <article v-if="amount">
                                            <strong>{{ price.quantity }} {{ tr('pcs') }}</strong>
                                            <h2>{{ money(amount.gross, price.currency) }}</h2>
                                            <small>{{ tr('incl. VAT') }}</small>
                                            <div class="line">
                                                {{ tr('Goods')
                                                }}<span>{{ money(price.goods_net, price.currency) }}</span>
                                            </div>
                                            <div v-if="amount.option" class="line">
                                                {{ tr('Printing incl. setup')
                                                }}<span>{{ money(amount.printNet, price.currency) }}</span>
                                            </div>
                                            <div class="line">
                                                {{ tr('Net') }}<span>{{ money(amount.net, price.currency) }}</span>
                                            </div>
                                            <div class="line">
                                                {{ tr('VAT') }}<span>{{ money(amount.vat, price.currency) }}</span>
                                            </div>
                                            <div class="line">
                                                {{ tr('Average net per item')
                                                }}<span>{{ money(amount.average, price.currency) }}</span>
                                            </div>
                                            <small>{{
                                                lines
                                                    .map(
                                                        (v) =>
                                                            label(v) + ' × ' + (amounts[v.id] * price.quantity) / total,
                                                    )
                                                    .join(' · ')
                                            }}</small>
                                        </article></template
                                    >
                                </div>
                                <small>{{ tr('Shipping excluded.') }}</small>
                                <div v-if="embedded && !page.props.catalogOperator" class="checkout">
                                    <b>{{ tr('Add to cart') }} · {{ total }} {{ tr('pcs') }}</b>
                                    <div ref="reviewHost"></div>
                                </div>
                                <div class="actions">
                                    <button class="secondary" @click="navigate(2)">{{ tr('Edit quantities') }}</button
                                    ><button class="primary" @click="navigate(3)">{{ tr('Edit printing') }}</button>
                                </div>
                            </section>
                        </fieldset>
                    </div>
                    <section v-if="embedded && product" class="estimate" aria-live="polite">
                        <h2>{{ tr('Your quote') }}</h2>
                        <div class="item">
                            <div class="pic mini">
                                <CatalogImage v-if="photo" :url="photo" slot-size="preview" alt="" />
                            </div>
                            <div>
                                <small>{{ product.brand_name }}</small><b>{{ product.name }}</b
                                ><small>{{ product.model }}</small>
                            </div>
                        </div>
                        <div class="line"><b>{{ tr('Quantity') }}</b><b>{{ total }} {{ tr('pcs') }}</b></div>
                        <small v-if="target && target !== total"
                            >{{ tr('Requested') }} · {{ target }} {{ tr('pcs') }}</small
                        >
                        <div v-for="v in lines" :key="v.id" class="line">
                            <span>{{ label(v) }}</span
                            ><span
                                >{{ amounts[v.id] }}
                                <button
                                    :disabled="busy"
                                    class="erase"
                                    :aria-label="tr('Remove') + ' ' + label(v)"
                                    @click="delete amounts[v.id]"
                                >
                                    ×
                                </button></span
                            >
                        </div>
                        <div v-if="estimating" role="status">{{ tr('Checking…') }}</div>
                        <p v-else-if="estimateError" role="alert" class="error">{{ estimateError }}</p>
                        <template v-else-if="runningQuote">
                            <p
                                v-if="budgetNotice"
                                class="budget-notice"
                                :class="{ over: budgetNotice.over }"
                                role="status"
                            >
                                {{ budgetNotice.text }}
                            </p>
                            <div class="line subtotal">
                                {{ tr('Goods')
                                }}<b>{{ money(runningQuote.price.goods_net, runningQuote.price.currency) }}</b>
                            </div>
                            <template v-if="runningQuote.first">
                                <p>
                                    {{ runningQuote.first.position }} · {{ runningQuote.first.technique }}
                                    {{ print?.a3 ? 'A3' : '' }}
                                </p>
                                <p v-for="extra in extras" :key="extra.id">
                                    {{ extra.position }} · {{ extra.technique }} {{ extra.a3 ? 'A3' : '' }}
                                </p>
                            </template>
                            <template v-if="runningQuote.amount">
                                <div v-if="runningQuote.first" class="line">
                                    {{ tr('Printing incl. setup')
                                    }}<b>{{ money(runningQuote.amount.printNet, runningQuote.price.currency) }}</b>
                                </div>
                                <div class="line">
                                    {{ tr('Net')
                                    }}<b>{{ money(runningQuote.amount.net, runningQuote.price.currency) }}</b>
                                </div>
                                <div class="line">
                                    {{ tr('VAT')
                                    }}<b>{{ money(runningQuote.amount.vat, runningQuote.price.currency) }}</b>
                                </div>
                                <div class="due">
                                    <small>{{ tr('incl. VAT') }}</small
                                    ><strong>{{
                                        money(runningQuote.amount.gross, runningQuote.price.currency)
                                    }}</strong>
                                    <small
                                        >{{ tr('Average net per item') }} ·
                                        {{ money(runningQuote.amount.average, runningQuote.price.currency) }}</small
                                    >
                                </div>
                                <button
                                    v-if="stage !== 4"
                                    class="link"
                                    :disabled="busy"
                                    @click="navigate(supply === 'printed' && !print ? 3 : 4)"
                                >
                                    {{ tr('Calculate quote') }} →
                                </button>
                            </template>
                            <p v-else-if="supply === 'printed'">
                                {{ tr('Continue to see the available printing options.') }}
                            </p>
                        </template>
                        <small>{{ tr('Shipping excluded.') }}</small>
                    </section>
                </div>
                <div v-if="error" class="feedback" role="alert">{{ error }}</div>
                <div v-if="busy && embedded" class="note status" role="status">{{ tr('Checking…') }}</div>
            </component>
        </div></Teleport
    >
</template>
<style scoped>
.budget-notice {
    border-left: 3px solid #08786d;
    background: #eaf6f3;
    color: #145850;
    font-weight: 600;
    padding: 8px 12px;
}
.budget-notice.over {
    color: #874105;
    background: #fff5e6;
    border-color: #b95d08;
}
* {
    box-sizing: border-box;
}
.remo {
    display: contents;
    --ink: #112f36;
    --a: #006d63;
    --line: #dce7e6;
    --p: #e0f7ed;
    margin: 0;
    color: var(--ink);
    font:
        15px/1.45 Avenir Next,
        Trebuchet MS,
        sans-serif;
    background: #f7f8f6;
}
button,
input,
select {
    font: inherit;
    color: inherit;
}
button {
    border: 0;
    background: none;
    cursor: pointer;
    padding: 0;
    transition: 0.2s;
}
button:disabled {
    opacity: 0.42;
    cursor: default;
}
button:hover:enabled {
    color: var(--a);
}
input:focus-visible,
button:focus-visible,
select:focus-visible {
    outline: 3px solid #17bfad;
    outline-offset: 3px;
}
h1,
h2,
h3,
p {
    margin: 0;
}
h1,
h2,
h3 {
    letter-spacing: -0.045em;
    line-height: 1.13;
}
h1 {
    font-size: clamp(34px, 4vw, 60px);
}
h2 {
    font-size: 28px;
}
h3 {
    font-size: 20px;
}
small,
.muted {
    color: #576e74;
}
small {
    font-size: 13px;
}
.row,
header,
nav,
.between,
.actions,
.step,
.choice,
.line,
form {
    display: flex;
    align-items: center;
    gap: 12px;
}
.between,
.line,
header,
.actions {
    justify-content: space-between;
}
em {
    color: var(--a);
}
em {
    font-family: Georgia;
    font-weight: normal;
}
.tag {
    font-weight: 700;
    font-size: 11px;
    letter-spacing: 0.14em;
    text-transform: uppercase;
}
.primary,
.secondary,
.round {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 10px;
    font-weight: 600;
    min-height: 44px;
    background: var(--a);
    color: white;
    border-radius: 14px;
    padding: 10px 19px;
}
.primary:hover:enabled,
form button:hover:enabled {
    background: #084c47;
    color: white;
    transform: translateY(-1px);
}
.secondary,
.round {
    background: white;
    border: 1px solid var(--line);
    color: var(--ink);
}
.round {
    border-radius: 50%;
    width: 40px;
    height: 40px;
    min-height: 40px;
    padding: 0;
    font-size: 24px;
}
.cards {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 15px;
    margin-top: 18px;
}

.card {
    display: block;
    text-align: left;
    background: white;
    border: 1px solid var(--line);
    padding: 9px;
    border-radius: 18px;
    min-width: 0;
}
.card:hover {
    transform: translateY(-3px);
    box-shadow: 0 8px 18px #20464212;
    border-color: #76b9ac;
}
.pic {
    display: grid;
    place-items: center;
    overflow: hidden;
    background: #f2f4f3;
    border-radius: 12px;
    position: relative;
}
.pic img {
    display: block;
    width: 100%;
    height: 100%;
    min-height: 0;
    object-fit: contain;
    mix-blend-mode: multiply;
}
.card .pic {
    height: clamp(108px, 17vh, 190px);
}
.card b,
.card small,
.card strong {
    display: block;
    margin: 6px 6px 0;
}
.card b {
    line-height: 1.2;
}
.card strong {
    color: var(--a);
    font-size: 14px;
}
.card small {
    font-size: 11px;
}
#launch {
    position: fixed;
    right: 3vw;
    bottom: 22px;
    z-index: 35;
    display: flex;
    align-items: center;
    gap: 4px;
}
#launch.quiet span {
    position: absolute;
    right: 100%;
    width: max-content;
    max-width: 60vw;
}
#launch span,
.mark,
.identity strong,
#welcome h1 {
    overflow-wrap: anywhere;
    min-width: 0;
}
#launch span {
    max-width: 60vw;
}
#launch .bot {
    width: clamp(94px, 13vh, 118px);
    height: clamp(128px, 18vh, 164px);
    filter: drop-shadow(0 7px 8px #132f4829);
    flex-shrink: 0;
    pointer-events: auto;
}
#launch span {
    position: relative;
    text-align: left;
    border-radius: 23px 23px 3px 23px;
    background: white;
    padding: 16px 20px;
    box-shadow: 0 8px 35px #0c303528;
    transition: 0.35s;
    transform-origin: bottom right;
}
#launch small {
    display: block;
    color: var(--a);
    font-weight: 600;
    margin-top: 3px;
}
#launch.quiet:not(:hover, :focus) span {
    opacity: 0;
    transform: scale(0.3);
    pointer-events: none;
}
dialog {
    margin: auto;
    inset: 0;
    background: white;
    padding: 0;
    border: 0;
    border-radius: 30px;
    width: min(1240px, 91vw);
    height: min(820px, 90dvh);
    max-height: 100dvh;
    max-width: 100vw;
    color: inherit;
    box-shadow: 0 30px 90px #0828344a;
    overflow: hidden;
}
dialog[open] {
    display: flex;
    flex-direction: column;
    animation: enter 0.35s ease-out;
}
dialog::backdrop {
    background: #0b283c77;
    backdrop-filter: blur(8px);
}
:global(body:has(dialog.remo-panel[open])) {
    overflow: hidden;
}
@keyframes enter {
    from {
        opacity: 0;
        transform: translateY(12px) scale(0.99);
    }
}
dialog header {
    position: static;
    padding: 17px 26px;
    flex-shrink: 0;
    z-index: 1;
}
.mark {
    display: flex;
    align-items: center;
    gap: 9px;
    font-size: 19px;
    font-weight: 700;
    letter-spacing: -0.04em;
}
.mark .bot {
    width: 32px;
    height: 44px;
}
.expand svg {
    width: 18px;
    height: 18px;
}
dialog.expanded {
    width: 100vw;
    height: 100dvh;
    border-radius: 0;
}
.mark small {
    background: var(--p);
    color: #11685a;
    border-radius: 20px;
    font-size: 11px;
    letter-spacing: 0.04em;
    padding: 4px 10px;
}
.intro {
    background: radial-gradient(ellipse at 50% 49%, #ddf8ef 0%, #f4fcf9 44%, #fff 77%);
}
#welcome {
    margin: auto;
    display: flex;
    flex-direction: column;
    align-items: center;
    text-align: center;
    padding: 0 20px 24px;
    overflow-y: auto;
    width: 100%;
    position: relative;
}
#welcome .bot {
    height: clamp(85px, 18dvh, 165px);
    width: auto;
    margin-bottom: 22px;
}
#welcome h1 {
    font-size: clamp(34px, 4vw, 55px);
}
#welcome p {
    font-size: 18px;
    margin: 12px 0 22px;
    max-width: 540px;
}
.intro #workspace,
.intro #steps,
.intro #reset,
dialog:not(.intro) #welcome {
    display: none;
}
form {
    background: white;
    padding: 8px 9px 8px 18px;
    border: 1px solid #bfd8d4;
    border-radius: 20px;
    box-shadow: 0 8px 24px #0a524a0e;
}
form:focus-within {
    border-color: #168e80;
    box-shadow:
        0 0 0 4px #1fb99218,
        0 10px 32px #0a524a11;
}
form input {
    flex: 1;
    min-width: 0;
    outline: none !important;
    border: 0;
    background: none;
    font-size: 16px;
}
form button {
    background: var(--a);
    color: white;
    font-size: 25px;
    border-radius: 14px;
    width: 44px;
    height: 44px;
}
#welcome form {
    max-width: 670px;
    width: 100%;
    padding: 12px 13px 12px 24px;
}
#welcome input {
    font-size: 18px;
}
.note {
    font-size: 12px;
    color: #597071;
    text-align: center;
    margin: 15px auto 18px;
    padding: 0 14px;
}
.spark {
    position: absolute;
    top: 17%;
    left: calc(50% - 170px);
    font-size: 38px;
    color: #ff945f;
    transform: rotate(-14deg);
}
.spark.second {
    left: calc(50% + 128px);
    top: 7%;
    font-size: 25px;
    color: #16a794;
}
#steps {
    display: flex;
    align-items: center;
    gap: 10px;
}
#steps:before {
    display: none;
}
.step {
    gap: 7px;
    font-size: 13px;
    font-weight: 600;
}
.step i {
    font-style: normal;
    width: 27px;
    height: 27px;
    display: grid;
    place-items: center;
    background: #eff3f2;
    border-radius: 50%;
}
.step.active {
    color: var(--a);
}
.step.active i {
    background: var(--a);
    color: white;
}
.step.done i {
    background: var(--p);
    color: var(--a);
}
.sep {
    width: 18px;
    height: 1px;
    background: #d2dfdc;
}
#workspace {
    display: grid;
    grid-template-columns: 30% 70%;
    min-height: 0;
    flex: 1;
    border-top: 1px solid var(--line);
}
aside {
    background: linear-gradient(165deg, #e1f6ee, #f3faf7 70%);
    display: flex;
    flex-direction: column;
    padding: 22px 18px;
    min-height: 0;
}
aside .bot {
    width: 88px;
    aspect-ratio: 4 / 5;
    margin: auto;
}
.identity {
    text-align: center;
}
.identity strong {
    display: block;
    margin-top: 5px;
}
.identity small {
    font-size: 12px;
}
#messages {
    flex: 1;
    overflow: auto;
    padding: 12px 0;
    scrollbar-width: thin;
}
.msg {
    padding: 12px 15px;
    border-radius: 17px 17px 17px 3px;
    background: white;
    margin: 10px 0;
    width: fit-content;
    max-width: 95%;
    overflow-wrap: anywhere;
    font-size: 14px;
}
.user {
    margin-left: auto;
    background: #134b49;
    color: white;
    border-radius: 17px 17px 3px 17px;
}
aside form {
    padding: 6px 6px 6px 12px;
    border-radius: 16px;
}
aside form button {
    width: 36px;
    height: 36px;
    font-size: 20px;
    border-radius: 11px;
}
aside input {
    font-size: 14px;
}
.content {
    overflow: auto;
    padding: 26px 30px;
    scrollbar-width: thin;
}
.content > section {
    animation: enter 0.3s ease;
}
.content h2 {
    margin-bottom: 5px;
}
.actions {
    padding-top: 18px;
    margin-top: 18px;
    border-top: 1px solid var(--line);
    flex-wrap: wrap;
}
.config {
    display: grid;
    grid-template-columns: 36% 1fr;
    gap: 24px;
    margin-top: 22px;
}
.config .pic {
    height: clamp(175px, 30vh, 320px);
}
.swatches {
    display: flex;
    gap: 11px;
    margin: 12px 3px 22px;
    flex-wrap: wrap;
}
.swatches button {
    width: 28px;
    height: 28px;
    border-radius: 50%;
    border: 1px solid #112f3620;
}
.chosen {
    outline: 2px solid var(--a);
    outline-offset: 3px;
}
.sizes {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(90px, 1fr));
    gap: 12px 8px;
    margin: 10px 0;
}
.sizes label {
    text-align: center;
    font-size: 13px;
    font-weight: 600;
}
.sizes input,
select,
.number {
    border: 1px solid #c9d9d7;
    border-radius: 10px;
    background: white;
    padding: 9px 8px;
}
.sizes input {
    display: block;
    text-align: center;
    width: 100%;
    font-size: 16px;
    margin: 4px 0;
}
.sizes small {
    font-weight: 400;
    font-size: 11px;
}
.sizes input:invalid,
.number:invalid {
    border-color: #bd4424;
}
.line {
    padding: 10px 0;
    border-bottom: 1px solid var(--line);
    font-size: 14px;
}
.line span:last-child {
    text-align: right;
}
.summary {
    background: #eff8f5;
    padding: 16px 19px;
    border-radius: 16px;
    margin-top: 20px;
}
.summary .line {
    border: 0;
    padding: 4px 0;
}
.error {
    color: #ae3c22;
    font-size: 14px;
    margin-top: 8px;
}
.choice {
    padding: 15px;
    border: 1px solid var(--line);
    border-radius: 14px;
    width: 100%;
    margin: 12px 0;
    text-align: left;
}
.choice.selected {
    border-color: var(--a);
    background: #effaf6;
}
.choice i {
    border-radius: 50%;
    border: 1px solid #bbcecb;
    min-width: 20px;
    height: 20px;
}
.choice.selected i {
    border: 6px solid var(--a);
    background: white;
}
.choice small {
    display: block;
}
.number {
    width: 95px;
}
.bill {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 14px;
    margin: 16px 0;
}
.bill article {
    padding: 18px;
    background: #f3f6f5;
    border-radius: 19px;
}
.bill article:first-child {
    background: #123d3e;
    color: white;
}
.bill article:first-child small {
    color: #b4e7da;
}
.bill .line {
    border: 0;
    padding: 5px 0;
}
.bill h2 {
    margin: 8px 0;
}
.mini {
    width: 68px;
    height: 76px;
}
.link {
    font-weight: 600;
    color: var(--a);
    text-decoration: underline;
    text-underline-offset: 4px;
}
@media (max-width: 980px) {
    #steps {
        order: 3;
        justify-content: center;
        width: 100%;
    }
    dialog header {
        flex-wrap: wrap;
        padding: 12px 18px;
    }
    .cards {
        grid-template-columns: repeat(2, minmax(0, 1fr));
    }
    .content {
        padding: 20px;
    }
    #workspace {
        grid-template-columns: 34% 66%;
    }
    .config {
        gap: 15px;
        grid-template-columns: 30% 1fr;
    }
    .bill {
        grid-template-columns: 1fr;
    }
    .bill article {
        padding: 14px;
    }
    .identity .bot {
        width: 65px;
    }
}
@media (max-width: 720px) {
    dialog {
        height: 100dvh;
        width: 100%;
        border-radius: 0;
    }
    .spark,
    .sep,
    .identity strong,
    .identity small,
    aside .msg:not(:last-child) {
        display: none;
    }
    #workspace {
        display: flex;
        flex-direction: column;
        position: relative;
        padding-bottom: 72px;
    }
    aside {
        padding: 6px 12px;
        flex-direction: row;
        align-items: center;
        flex-shrink: 0;
        gap: 8px;
    }
    .identity .bot {
        width: 52px;
    }
    #messages {
        max-height: 93px;
        padding: 0;
    }
    .msg {
        background: transparent;
        color: var(--ink);
        font-size: 13px;
        padding: 4px 0;
        margin: 0;
    }
    aside form {
        position: absolute;
        bottom: 12px;
        left: 12px;
        right: 12px;
    }
    #steps {
        gap: 10px;
        justify-content: space-between;
    }
    .step {
        font-size: 11px;
        gap: 3px;
    }
    .step i {
        height: 20px;
        width: 20px;
    }
    .content {
        padding: 16px;
        flex: 1;
    }
    h2 {
        font-size: 23px;
    }
    .config {
        display: block;
        margin-top: 12px;
    }
    .config .pic {
        height: 155px;
        margin-bottom: 14px;
    }
    .cards {
        gap: 8px;
    }
    .card {
        font-size: 13px;
        padding: 5px;
    }
    .card small {
        font-size: 10px;
    }
    #launch {
        bottom: 12px;
    }
    .note {
        font-size: 11px;
        margin: 4px auto 9px;
    }
    #welcome p,
    #welcome input {
        font-size: 16px;
    }
    #welcome form {
        padding: 8px 8px 8px 14px;
    }
    .mark {
        font-size: 16px;
    }
    .actions {
        gap: 8px;
    }
    .actions button {
        font-size: 13px;
        padding: 10px 12px;
    }
    #reset {
        font-size: 12px;
    }
    .mark small {
        font-size: 10px;
        padding: 4px 6px;
    }
    .row {
        gap: 7px;
    }
}
@media (max-width: 720px), (max-height: 570px) {
    #launch .bot {
        width: 76px;
        height: 100px;
    }
}
@media (max-height: 570px) {
    #welcome .bot {
        height: 85px;
        margin-bottom: 6px;
    }
    #welcome p {
        margin: 5px 0 12px;
    }
    #welcome {
        overflow: auto;
    }
    #welcome h1 {
        font-size: 28px;
    }
    .identity {
        display: none;
    }
}
@media (prefers-reduced-motion: no-preference) {
    #launch .bot,
    #welcome .bot {
        animation: float-avatar 4s ease-in-out infinite;
    }
    .thinking .identity .bot {
        animation: float-avatar 1.2s ease-in-out infinite;
    }
    .happy .identity .bot {
        animation: float-avatar 0.6s ease-in-out 2;
    }
}
@keyframes float-avatar {
    50% {
        translate: 0 -4px;
    }
}
@media (prefers-reduced-motion: reduce) {
    * {
        animation: none !important;
        transition: none !important;
    }
}

h1,
h2,
h3 {
    font-weight: 700;
}
.remo-panel {
    font: inherit;
    color: var(--ink);
}
.remo-panel .pic :deep(img) {
    width: 100%;
    height: 100%;
    object-fit: contain;
    mix-blend-mode: multiply;
    min-height: 0;
}
.remo-panel .choice input {
    accent-color: var(--a);
}
.remo-panel :disabled {
    cursor: default;
}
.remo-panel select {
    min-width: 0;
    max-width: 65%;
}
.remo-panel .card {
    overflow-wrap: anywhere;
}
.remo-panel .card .pic {
    grid-template-rows: minmax(0, 1fr);
}
.remo-panel .swatches button {
    display: grid;
    place-items: center;
}
.remo-panel .swatches button :deep(span) {
    width: 100%;
    height: 100%;
}
.remo-panel .sizes input {
    padding: 7px 2px;
}
.remo-panel .bill h2 {
    overflow-wrap: anywhere;
}
.remo-panel .status {
    color: var(--a);
    font-size: 13px;
    font-weight: 600;
}
.remo-panel .feedback {
    padding: 8px 18px;
    background: #fff2e9;
    color: #913412;
    text-align: center;
}
.remo-panel .steps-label {
    white-space: nowrap;
}
.remo-panel .pagination {
    margin-top: 14px;
}
.remo-panel .config .pic {
    grid-template-rows: minmax(0, 1fr);
}
@media (max-width: 720px) {
    .remo-panel .config .pic {
        height: 150px;
    }
    .remo-panel form input {
        font-size: 16px;
    }
    .remo-panel .step {
        gap: 4px;
    }
    .remo-panel #steps {
        gap: 4px;
        overflow-x: auto;
    }
    .remo-panel .identity .bot {
        width: 48px;
    }
    .remo-panel .swatches button {
        width: 30px;
        height: 30px;
    }
}
@media (max-width: 420px) {
    .remo-panel #steps .step:not(.active) .steps-label {
        display: none;
    }
    .remo-panel .mark {
        gap: 5px;
    }
}
@media print {
    #launch {
        display: none;
    }
}
.facets,
.supply {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    margin-top: 12px;
}
.facets button {
    border: 1px solid #bbd5ce;
    border-radius: 20px;
    padding: 5px 12px;
    color: var(--a);
    font-size: 13px;
    font-weight: 600;
}
.facets button:hover,
.supply button[aria-pressed='true'] {
    background: var(--p);
    border-color: var(--a);
}
.card.suggested {
    border-color: var(--a);
    box-shadow: 0 0 0 1px var(--a);
}
.guide {
    font-weight: 600;
}
.embedded {
    container-type: inline-size;
    font: inherit;
    display: block;
}
.embedded .config {
    display: block;
}
.embedded .config .pic {
    display: none;
}
.embedded aside {
    display: grid;
    grid-template-columns: 74px minmax(0, 1fr);
    align-items: center;
    gap: 10px 14px;
    padding: 16px 20px;
}
.embedded .identity {
    display: grid;
    justify-items: center;
    gap: 0;
}
.embedded .identity .bot {
    width: 68px;
}
.embedded .identity strong {
    margin: 0;
    font-size: 14px;
}
.embedded .identity small {
    font-size: 11px;
}
.embedded #messages {
    padding: 0;
    max-height: 140px;
}
.embedded .msg {
    margin: 4px 0;
    max-width: 100%;
    padding: 8px 12px;
}
.embedded .user {
    margin-left: auto;
}
.embedded aside form {
    grid-column: 1/-1;
    background: white;
    margin: 0;
}
.embedded .content {
    padding: 18px 20px;
    overflow: visible;
}
.embedded .supply {
    margin: 0;
}
.embedded .supply button {
    flex: 1;
}
.embedded .config {
    margin-top: 16px;
}
.embedded .sizes {
    grid-template-columns: repeat(auto-fit, minmax(78px, 1fr));
}
.embedded .bill {
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 230px), 1fr));
}

.embedded .line {
    flex-wrap: wrap;
    gap: 6px;
}
.embedded select {
    max-width: 100%;
}
.embedded .actions {
    gap: 8px;
}
.embedded .primary {
    flex: 1;
}
@container (max-width:420px) {
    .embedded aside,
    .embedded .content {
        padding: 12px;
    }
    .embedded aside {
        grid-template-columns: 54px minmax(0, 1fr);
        gap: 8px;
    }
    .embedded .identity .bot {
        width: 52px;
    }
    .embedded .identity small {
        display: none;
    }

    .embedded .actions button {
        width: 100%;
        flex: auto;
    }
}
.extra-print,
.checkout {
    display: grid;
    min-width: 0;
    gap: 10px;
    margin-top: 16px;
    padding: 14px;
    border: 1px solid var(--line);
    border-radius: 16px;
    background: #f7fbfa;
}
.extra-print select {
    width: 100%;
    min-width: 0;
}
.checkout {
    background: white;
}
.checkout :deep(button) {
    cursor: pointer;
}
.checkout :deep(button:disabled) {
    opacity: 0.5;
    cursor: not-allowed;
}
.embedded #workspace {
    display: grid;
    grid-template-columns: minmax(0, 1.05fr) minmax(0, 2fr) minmax(0, 1.1fr);
    gap: 14px;
    align-items: start;
    padding: 14px;
    border: 1px solid #e4e6e9;
    border-radius: 24px;
    background: #f6f7f8;
    font-family: var(--font-sans, sans-serif);
    color: #24272c;
    font-size: 14px;
}
.embedded #workspace > * {
    min-width: 0;
    border: 1px solid #dfe4e6;
    border-radius: 18px;
    background: white;
}
.embedded #workspace aside {
    background: radial-gradient(ellipse at 30% 4%, #cdeee4, transparent 58%), linear-gradient(160deg, #e1f6ef, #f3faf9);
    border-color: #cfe7de;
    color: #113f3d;
    display: flex;
    flex-direction: column;
    align-items: stretch;
    gap: 12px;
    padding: 18px 15px;
    position: sticky;
    top: calc(var(--quote-top, 8rem) + 110px);
}
.embedded .identity .bot {
    width: 102px;
    margin-bottom: 8px;
}
.embedded .identity strong {
    font-size: 20px;
    letter-spacing: -0.03em;
}
.embedded .identity small {
    font-size: 12px;
}
.embedded #messages {
    max-height: 210px;
    min-height: 80px;
    flex: auto;
}
.embedded .msg {
    font-size: 13px;
    line-height: 1.45;
    margin: 7px 0;
}
.embedded aside form {
    position: static;
    min-width: 0;
    margin-top: auto;
}
.embedded aside input {
    width: 100%;
    min-width: 0;
}
.embedded aside form button {
    flex: none;
}
.embedded aside .link {
    font-size: 13px;
    align-self: center;
}
.embedded .content {
    min-height: 470px;
    padding: 0 20px 20px;
    display: flex;
    flex-direction: column;
}
.embedded fieldset {
    margin: 0;
    padding: 0;
    border: none;
}
.embedded .supply {
    margin-top: 16px;
}
.embedded .supply button {
    padding: 18px 6px;
}
.embedded .config {
    margin-top: 0;
}
.embedded .sizes {
    grid-template-columns: repeat(4, minmax(0, 1fr));
    gap: 12px 8px;
}
.embedded .sizes input {
    padding: 9px 3px;
    text-align: center;
    width: 100%;
    min-width: 0;
    appearance: textfield;
}
.embedded .sizes input::-webkit-inner-spin-button {
    appearance: none;
}
.embedded .swatches {
    gap: 9px;
    margin: 12px 2px 20px;
}
.embedded .swatches button {
    width: 26px;
    height: 26px;
}
.embedded .primary {
    background: #096b75;
    color: white;
}
.embedded .phases {
    display: flex;
    align-items: flex-start;
    margin: 0 -20px 18px;
    padding: 19px 8px 14px;
    border-bottom: 1px solid #eee;
}
.phases button {
    flex: 1;
    display: grid;
    justify-items: center;
    gap: 6px;
    font-size: 12px;
    font-weight: 600;
    position: relative;
}
.phases button:not(:first-child)::before {
    content: '';
    position: absolute;
    top: 14px;
    left: -50%;
    width: 100%;
    height: 1px;
    background: #d9e3e3;
}
.phases span {
    position: relative;
    z-index: 1;
    display: grid;
    place-items: center;
    width: 29px;
    height: 29px;
    background: #e6f4f1;
    color: #106a69;
    border-radius: 50%;
    box-shadow: 0 0 0 5px white;
}
.phases button:disabled span {
    background: #ecedee;
    color: #555;
}
.phases button[aria-current] {
    color: #026972;
}
.phases button[aria-current] span {
    background: #086a74;
    color: white;
}
.estimate {
    padding: 18px;
    position: sticky;
    top: calc(var(--quote-top, 8rem) + 110px);
    overflow-wrap: anywhere;
}
.estimate h2,
.embedded .content h2 {
    font-size: 18px;
    letter-spacing: -0.03em;
}
.estimate .item {
    display: flex;
    gap: 12px;
    align-items: center;
    margin: 15px 0;
}
.estimate .item b,
.estimate small {
    display: block;
}
.estimate .pic.mini {
    flex: none;
    width: 66px;
    height: 78px;
    border: 1px solid #eee;
    border-radius: 10px;
    background: white;
}
.estimate .line {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding: 5px 0;
    font-size: 13px;
    border: none;
    margin: 0;
}
.estimate .line span:last-child {
    font-weight: 600;
    white-space: nowrap;
}
.estimate .erase {
    font-size: 19px;
    color: #686875;
    padding: 0 4px;
    line-height: 1;
}
.estimate .line.subtotal,
.estimate .due {
    border-top: 1px solid #e5e7e8;
    margin: 10px 0;
    padding-top: 10px;
}
.estimate small,
.estimate p {
    font-size: 12px;
    color: #62646f;
}
.estimate .due strong {
    display: block;
    font-size: 28px;
    color: #0b4948;
    letter-spacing: -0.04em;
}
.estimate .link {
    margin: 6px 0;
}
@container (max-width:930px) {
    .embedded #workspace {
        grid-template-columns: minmax(0, 1fr) 240px;
        gap: 10px;
        padding: 9px;
    }
    .embedded #workspace aside {
        position: static;
        grid-column: 1/-1;
        display: grid;
        grid-template-columns: 72px minmax(0, 1fr);
        align-items: center;
        gap: 6px 12px;
        padding: 12px;
    }
    .embedded .identity .bot {
        width: 62px;
        margin-bottom: 0;
    }
    .embedded .identity strong {
        font-size: 14px;
    }
    .embedded #messages {
        min-height: 0;
        max-height: 108px;
    }
    .embedded aside form,
    .embedded aside .link {
        grid-column: 1/-1;
    }
    .embedded .msg:not(:last-child) {
        display: none;
    }
}
@container (max-width:700px) {
    .embedded #workspace {
        grid-template-columns: minmax(0, 1fr);
        padding: 6px;
    }
    .embedded .content {
        min-height: 0;
        padding: 0 12px 12px;
    }
    .embedded .phases {
        margin: 0 -12px 14px;
        padding: 13px 3px;
    }
    .embedded .phases button {
        font-size: 11px;
    }
    .embedded .sizes {
        gap: 6px;
        grid-template-columns: repeat(auto-fit, minmax(66px, 1fr));
    }
    .embedded .estimate {
        position: static;
        padding: 14px;
    }
    .embedded aside input {
        font-size: 16px;
    }
    .embedded .user {
        color: #113f3d;
    }
}
dialog.consulting {
    width: min(760px, 100%);
}
.consulting #workspace {
    display: flex;
    padding-bottom: 0;
}
.consulting aside {
    flex: 1;
    min-width: 0;
    flex-direction: column;
    align-items: stretch;
    padding: clamp(12px, 3vw, 26px);
}
.consulting .identity {
    display: none;
}
.consulting #messages {
    min-height: 0;
    max-height: none;
    padding: 0 0 12px;
}
.consulting aside .msg {
    display: block;
    background: white;
    margin: 10px 0;
    font-size: 15px;
    padding: 12px 15px;
    line-height: 1.55;
    max-width: min(92%, 60ch);
}
.consulting aside .user {
    background: #134b49;
    color: white;
    margin-left: auto;
}
.consulting aside form {
    position: static;
    flex-shrink: 0;
}
.consulting aside input {
    font-size: 16px;
}

.starters,
.replies {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
}
.starters {
    justify-content: center;
    max-width: 620px;
    margin: 0 auto 24px;
}
.starters button,
.replies button {
    padding: 9px 14px;
    border: 1px solid #bfd9d3;
    border-radius: 20px;
    line-height: 1.35;
    font-size: 14px;
    font-weight: 600;
    background: white;
    color: #0d534d;
}
.starters span {
    color: #168474;
    margin-left: 4px;
}
.starters button:hover,
.replies button:hover {
    border-color: var(--a);
    background: #f3fffb;
}
.replies button {
    font-size: 13px;
    padding: 8px 11px;
}
.progress {
    display: flex;
    gap: 9px;
    align-items: center;
    color: #0a6057;
    font-size: 14px;
    margin: 12px 0;
}
.progress i {
    width: 9px;
    height: 9px;
    border-radius: 50%;
    background: #128479;
}
.shopping .identity {
    display: none;
}
.shopping aside {
    padding: 16px;
    min-width: 0;
}
.shopping #messages {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 14px;
    padding: 8px 2px 18px;
}
.shopping .msg {
    font-size: 15px;
    line-height: 1.5;
    margin: 0;
}
.shopping .user {
    margin-left: auto;
}
.shopping #workspace {
    grid-template-columns: minmax(316px, 30%) minmax(0, 1fr);
}
.shopping .content {
    min-width: 0;
    padding: 20px 22px 24px;
}
.shopping aside input {
    font-size: 16px;
}
dialog header {
    padding: 10px 24px;
}
@media (prefers-reduced-motion: no-preference) {
    .progress i {
        animation: pulse 1s ease-in-out infinite alternate;
    }
    .shopping .msg:last-of-type {
        animation: enter 0.2s ease-out;
    }
}
@keyframes pulse {
    to {
        opacity: 0.35;
        transform: scale(0.7);
    }
}
@media (max-width: 720px) {
    dialog header {
        padding: 7px 12px;
    }
    .expand,
    .shopping .mark small,
    .consulting .mark small {
        display: none;
    }
    .mark .bot {
        height: 39px;
        width: 28px;
    }
    #welcome .bot {
        height: clamp(74px, 16dvh, 135px);
        margin-bottom: 12px;
    }
    #welcome {
        padding-inline: 14px;
    }
    #welcome p {
        font-size: 16px;
        line-height: 1.4;
        margin-bottom: 16px;
    }
    .starters {
        gap: 6px;
        margin-bottom: 18px;
    }
    .starters button {
        font-size: 13px;
        padding: 9px 11px;
    }
    #welcome form {
        position: sticky;
        bottom: 0;
    }
    .shopping #workspace {
        display: block;
        position: relative;
        overflow-y: auto;
        overscroll-behavior: contain;
        padding: 0 0 84px;
        background: #eff9f6;
    }
    .shopping aside {
        display: contents;
    }
    .shopping #messages {
        padding: 16px 12px;
        max-height: none;
        overflow: visible;
    }
    .shopping #messages .msg {
        display: block;
        max-width: 96%;
        padding: 10px 12px;
        background: white;
        font-size: 14px;
    }
    .shopping #messages .user {
        color: #fff;
        background: #134b49;
    }
    .shopping .content {
        padding: 16px 12px 22px;
        overflow: visible;
        background: white;
    }
    .shopping aside form {
        position: fixed;
        z-index: 2;
        bottom: max(10px, env(safe-area-inset-bottom));
        box-shadow:
            0 0 0 14px white,
            0 -10px 26px #0e493529;
    }
    .shopping .content .between {
        flex-wrap: wrap;
    }
}
</style>
