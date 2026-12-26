import { computed, ref, shallowRef, watch, onUnmounted } from 'vue';
import {
    helpTopic,
    productFeatures,
    productReference,
    printIntent,
    printMatch,
    remainingPrints,
    type Supply,
    requestedSizes,
    orderedVariants,
    interpretRequest,
    retryQuery,
    sizeSplit,
    splitWithPrinting,
    quoteTotals,
    type PrintChoice,
} from '../types/remo';
import { transferPrint, type QuoteTransfer, type TransferPrint } from '../types/quoteTransfer';
import { useRemoDock, type AssistantProduct } from './remoDock';
import type { QuotePrices as Quote } from '../../../modules/product-configurator/ui/productQuote';
import { usePage } from '@inertiajs/vue3';
import { jsonRequest } from '../types/requests';
import type { CatalogCard, Swatch } from '../types/catalog';
import { useStoreLanguage } from './storeLanguage';
import { useInterfaceLanguage } from './interfaceLanguage';
import messages from '../../translations/ui/shop.json';

type Search = {
    q: string;
    category: string;
    brand: string;
    color: string;
    available: boolean;
    partial: boolean;
    sizes?: string;
    quantity: number;
    compare: number;
    size: string;
};
type Results = { items: CatalogCard[]; total: number; page: number; last: number };
type Variant = { id: number; sku: string; values: number[]; limit: number };
type Detail = {
    axes: {
        kind: string;
        colorPhotos?: Record<number, string>;
        values: { id: number; name: string; swatch?: Swatch }[];
    }[];
    variants: Variant[];
    colors: { value_id: number; families: string[] }[];
    managed: boolean;
    minimum: number;
    pack: number;
    version: string;
};

type Draft = {
    filter: Search;
    page: number;
    slug: string;
    extras?: TransferPrint[];
    print?: PrintChoice | null;
    supply?: Supply;
    technique?: string;
    position?: string;
    color: number;
    amounts: Record<number, number>;
    target: number;
    compare: number;
};

export function useCommercialAssistant() {
    const dock = useRemoDock();
    const extras = ref<TransferPrint[]>([]);
    const tr = useInterfaceLanguage(messages);
    const { locale, path } = useStoreLanguage();
    const page = usePage();
    const key = 'commercial-assistant:' + locale.value + ':' + Boolean(page.props.customer);
    const results = shallowRef<Results>();
    const filter = ref<Search>();
    const product = shallowRef<AssistantProduct>();
    const detail = shallowRef<Detail>();
    const color = ref(0);
    const amounts = ref<Record<number, number>>({});
    const target = ref(0);
    const compare = ref(0);
    const quotes = ref<Quote[]>([]);
    const stage = ref(1);
    const print = ref<PrintChoice | null>(null);
    const supply = ref<Supply>('');
    const technique = ref('');
    const position = ref('');
    const hints = ref<ReturnType<typeof productFeatures>>([]);
    const cards = computed(() => results.value?.items ?? []);
    const tags = computed(() => ({
        junior: tr('Children'),
        women: tr('Women'),
        men: tr('Men'),
        adult: tr('Adults'),
        organic: tr('Organic'),
        long: tr('Long sleeves'),
        heavy: tr('Heavyweight'),
    }));
    function traits(card: CatalogCard) {
        return productFeatures(card.name);
    }
    const facets = computed(() =>
        [...new Set(cards.value.flatMap(traits))].filter((k) => !cards.value.every((c) => traits(c).includes(k))),
    );
    const suggestions = computed(() =>
        cards.value.filter((c) => hints.value.length && hints.value.every((h) => traits(c).includes(h))),
    );
    function narrow(key: keyof typeof tags.value) {
        hints.value = [key];
        say(tags.value[key], true);
    }
    const options = computed(() => quotes.value[0]?.options ?? []);
    const match = computed(() =>
        printMatch(
            options.value.filter((o) => !extras.value.some((p) => p.positionId === o.position_id)),
            technique.value,
            position.value,
        ),
    );
    const remaining = computed(() => remainingPrints(options.value, print.value, extras.value));
    function addPrint(id: number) {
        const option = remaining.value.find((o) => o.combination_id === id);
        if (!option || !print.value) return;
        extras.value.push(transferPrint(option, false));
        error.value = '';
    }
    function changePrint(index: number, id: number) {
        const option = options.value.find(
            (o) => o.combination_id === id && o.position_id === extras.value[index]?.positionId,
        );
        if (option) extras.value[index] = transferPrint(option, false);
        error.value = '';
    }
    const plainOnly = computed(() => !!product.value && dock.slug === product.value.slug && !dock.printable);
    let previousSupply: Supply = '';
    watch(plainOnly, (only) => {
        if (only) {
            previousSupply = supply.value;
            setMode('plain');
            if (stage.value === 3) edit();
        }
    });
    function setMode(mode: Supply) {
        if (plainOnly.value) mode = 'plain';
        supply.value = mode;
        if (mode !== 'printed') {
            extras.value = [];
            technique.value = '';
            position.value = '';
            print.value = null;
        }
        if (stage.value === 4) stage.value = 3;
        error.value = '';
    }
    function selectTechnique(value: string) {
        technique.value = value;
        if (position.value && !match.value.choice) position.value = '';
        synchronize();
    }
    function synchronize() {
        const opt = match.value.choice;
        print.value =
            supply.value === 'printed' && opt
                ? { id: opt.combination_id, a3: print.value?.id === opt.combination_id && print.value.a3 }
                : null;
        error.value = '';
    }
    function remember(text: string) {
        const choice = printIntent(text);
        if (choice.mode) setMode(choice.mode);
        if (plainOnly.value) return;
        if (choice.technique) technique.value = choice.technique;
        if (choice.position) position.value = choice.position;
        if (stage.value === 3) synchronize();
    }
    const question = computed(() => {
        if (busy.value || (!product.value && !results.value?.total)) return '';
        if (!product.value) {
            if (suggestions.value.length)
                return (
                    tr('These models match your preference. Which do you prefer?') +
                    ' ' +
                    suggestions.value.map((c) => c.model).join(' · ')
                );
            if (cards.value.length > 1 && !facets.value.length) return tr('Choose an item to check stock and prices.');
            return cards.value.length > 1
                ? tr('Which model suits you? I can help you compare these options.')
                : tr('Does this product suit you?');
        }
        if (!supply.value) return tr('Would you like it plain or personalised?');
        if (stage.value === 2) {
            if (colors.value.length && !color.value) return tr('Which colour would you like?');
            if (!total.value) return tr('How many pieces would you like in each size?');
            if (target.value && target.value !== total.value)
                return tr('Check the split against your requested quantity.');
            return supply.value === 'plain'
                ? tr('Ready to calculate the plain quote?')
                : tr('Continue to see the available printing options.');
        }
        if (stage.value === 3 && supply.value === 'printed') {
            if (!options.value.length) return tr('No printing options for this selection.');
            if (!match.value.type) return tr('Which printing technique would you like?');
            if (!match.value.choice) return tr('Where would you like the design printed?');
            return tr('Check the technique and position before calculating.');
        }
        return '';
    });
    const totals = computed(() =>
        quotes.value.map((price) => ({ price, amount: quoteTotals(price, print.value, extras.value) })),
    );
    const photo = computed(
        () => detail.value?.axes?.find((a) => a.kind === 'color')?.colorPhotos?.[color.value] || product.value?.image,
    );
    function edit() {
        stage.value = product.value ? 2 : 1;
        error.value = '';
    }
    function invalidate() {
        quotes.value = [];
        edit();
    }

    const busy = ref(false);
    const error = ref('');
    const history = ref<{ user: boolean; text: string }[]>([]);
    const say = (text: string, user = false) => {
        history.value = [...history.value.slice(-15), { user, text }];
    };
    const controller = new AbortController();
    onUnmounted(() => controller.abort());
    const endpoint = () => path('/assistant/products');
    const colors = computed(() => detail.value?.axes?.find((a) => a.kind === 'color')?.values ?? []);
    const matches = computed(() =>
        colors.value.filter((c) =>
            detail.value?.colors.some(
                (row) => row.value_id === c.id && row.families?.includes(filter.value?.color ?? ''),
            ),
        ),
    );
    const variants = computed(() => detail.value?.variants ?? []);
    const visible = computed(() =>
        orderedVariants(
            variants.value.filter((v) => !colors.value.length || v.values.includes(color.value)),
            (v) => label(v, false),
        ),
    );
    const lines = computed(() => variants.value.filter((v) => amounts.value[v.id] > 0));
    const total = computed(() => lines.value.reduce((sum, v) => sum + amounts.value[v.id], 0));
    function label(v: Variant, full = true) {
        return (
            detail.value?.axes
                ?.filter((a) => full || a.kind !== 'color')
                .map((a) => a.values?.find((x) => v.values.includes(x.id))?.name)
                .filter(Boolean)
                .join(' · ') || v.sku
        );
    }
    const drafts = new Map<string, Draft>();
    const resumeCard = shallowRef<AssistantProduct>();
    function persist() {
        try {
            if (!filter.value || !results.value) {
                sessionStorage.removeItem(key);
                return;
            }
            const draft: Draft = {
                filter: filter.value,
                page: results.value.page,
                print: print.value,
                extras: extras.value,
                supply: supply.value,
                technique: technique.value,
                position: position.value,
                slug: product.value?.slug ?? '',
                color: color.value,
                amounts: amounts.value,
                target: target.value,
                compare: compare.value,
            };
            if (draft.slug) {
                drafts.set(draft.slug, draft);
                resumeCard.value = product.value;
            }
            sessionStorage.setItem(key, JSON.stringify(draft));
        } catch {
            /* Storage is optional. */
        }
    }
    watch(
        amounts,
        () => {
            invalidate();
            persist();
        },
        { deep: true, flush: 'sync' },
    );
    watch(
        compare,
        () => {
            if (quotes.value.length > 1) quotes.value = quotes.value.slice(0, 1);
            persist();
        },
        { flush: 'sync' },
    );
    watch([extras, print, supply, technique, position], persist, { deep: true });
    watch(() => page.props.cartQuantity, invalidate);
    async function run(action: () => Promise<void>) {
        if (busy.value) return;
        busy.value = true;
        error.value = '';
        try {
            await action();
            persist();
        } catch (e) {
            error.value = e instanceof Error ? e.message : tr('Try again');
        } finally {
            busy.value = false;
        }
    }
    function back() {
        if (plainOnly.value) supply.value = previousSupply;
        stage.value = 1;
        print.value = null;
        extras.value = [];
        product.value = undefined;
        detail.value = undefined;
        color.value = 0;
        amounts.value = {};
        target.value = filter.value?.quantity ?? 0;
        compare.value = filter.value?.compare ?? 0;
        persist();
    }
    function reset() {
        restored = true;
        drafts.clear();
        resumeCard.value = undefined;
        hints.value = [];
        filter.value = undefined;
        results.value = undefined;
        history.value = [];
        back();
        setMode('');
    }
    async function browse(f: Search, n = 1) {
        const params = new URLSearchParams({ page: String(n) });
        for (const name of ['q', 'brand', 'category', 'color'] as const) if (f[name]) params.set(name, f[name]);
        if (f.available) params.set('available', 'true');
        const data = await jsonRequest<Results>(endpoint() + '?' + params, 'get', undefined, controller.signal);
        if (filter.value !== f) {
            drafts.clear();
            resumeCard.value = undefined;
        }
        filter.value = f;
        results.value = data;
        back();
        if (!data.total) say(tr('No matches. What else can I look for?'));
    }
    function pick(id: number) {
        color.value = id;
        if (filter.value?.sizes && !lines.value.length) {
            const split = sizeSplit(
                filter.value.sizes,
                visible.value.map((v) => ({ id: v.id, size: label(v, false) })),
                locale.value,
            );
            if (split) amounts.value = split;
            persist();
            return;
        }
        const size = filter.value?.size?.toLowerCase();
        const found = visible.value.filter((v) => v.limit && label(v, false).toLowerCase() === size);
        if (size && found.length === 1 && target.value && !lines.value.length)
            amounts.value[found[0].id] = target.value;
        persist();
    }
    async function choose(card: AssistantProduct, draft = drafts.get(card.slug)) {
        const data = await jsonRequest<Detail>(
            endpoint() + '/' + encodeURIComponent(card.slug),
            'get',
            undefined,
            controller.signal,
        );
        back();
        product.value = card;
        stage.value = 2;
        detail.value = data;
        if (draft) {
            setMode(draft.supply === 'plain' || draft.supply === 'printed' ? draft.supply : '');
            technique.value = typeof draft.technique === 'string' ? draft.technique : '';
            position.value = typeof draft.position === 'string' ? draft.position : '';
            if (draft.print && Number.isSafeInteger(draft.print.id) && typeof draft.print.a3 === 'boolean')
                print.value = draft.print;
            extras.value = Array.isArray(draft.extras)
                ? draft.extras.filter((p) => p && Number.isSafeInteger(p.id) && Number.isSafeInteger(p.positionId))
                : [];
            target.value = draft.target;
            compare.value = draft.compare;
            amounts.value = Object.fromEntries(
                data.variants.filter((v) => draft.amounts[v.id] > 0).map((v) => [v.id, draft.amounts[v.id]]),
            );
            color.value = colors.value.some((c) => c.id === draft.color) ? draft.color : 0;
        } else {
            say(card.name, true);
            pick(matches.value.length === 1 ? matches.value[0].id : colors.value.length === 1 ? colors.value[0].id : 0);
        }
    }
    let restored = false;
    function restore(slug?: string) {
        if (restored || results.value || busy.value) return;

        let draft: Draft;
        try {
            draft = JSON.parse(sessionStorage.getItem(key) ?? 'null');
        } catch {
            return;
        }
        if (!draft || (slug && draft.slug !== slug)) return;
        restored = true;
        return run(async () => {
            await browse(draft.filter, draft.page);
            const card = results.value?.items?.find((c) => c.slug === draft.slug);
            if (card) await choose(card, draft);
        });
    }
    function split(quantity: number) {
        const current = detail.value!;
        if (!lines.value.length || !Number.isSafeInteger(quantity) || quantity < 1 || quantity > 999999)
            throw new Error(tr('Check the quantities.'));
        return lines.value.map((v) => {
            const count = (amounts.value[v.id] * quantity) / total.value;
            if (!Number.isInteger(count) || count < current.minimum || count % current.pack)
                throw new Error(tr('Adjust the split to respect minimums and pack sizes.'));
            if (count > v.limit) throw new Error(label(v) + ' · ' + tr('Maximum') + ' ' + v.limit);
            return { variant_id: v.id, quantity: count };
        });
    }
    function fetchQuote(lines: ReturnType<typeof split>, signal: AbortSignal) {
        const slug = product.value!.slug;
        return jsonRequest<Quote>(
            path('/products/' + encodeURIComponent(slug) + '/quote'),
            'post',
            { lines, country: dock.slug === slug ? dock.country : '' },
            signal,
            detail.value!.version,
        );
    }

    const estimate = shallowRef<Quote>();
    const estimating = ref(false);
    const estimateError = ref('');
    watch(
        [amounts, product, stage, supply, busy, () => dock.selected, () => dock.country, () => page.props.cartQuantity],
        (_, __, cleanup) => {
            estimate.value = undefined;
            estimating.value = false;
            estimateError.value = '';
            if (
                !product.value ||
                dock.selected !== product.value.slug ||
                stage.value !== 2 ||
                busy.value ||
                !supply.value ||
                !total.value
            )
                return;
            const operation = new AbortController();
            estimating.value = true;
            const timer = setTimeout(async () => {
                try {
                    const price = await fetchQuote(split(total.value), operation.signal);
                    if (!operation.signal.aborted) estimate.value = price;
                } catch (e) {
                    if (!operation.signal.aborted)
                        estimateError.value = e instanceof Error ? e.message : tr('Try again');
                } finally {
                    if (!operation.signal.aborted) estimating.value = false;
                }
            }, 250);
            cleanup(() => {
                clearTimeout(timer);
                operation.abort();
            });
        },
        { deep: true },
    );
    const runningQuote = computed(() => {
        const price = stage.value === 2 ? estimate.value : quotes.value[0];
        if (!price) return;
        const options = price.options.filter((o) => !extras.value.some((p) => p.positionId === o.position_id));
        const first =
            supply.value === 'printed' ? printMatch(options, technique.value, position.value).choice : undefined;
        const choice = first
            ? { id: first.combination_id, a3: print.value?.id === first.combination_id && print.value.a3 }
            : null;
        const amount = supply.value === 'plain' || choice ? quoteTotals(price, choice, extras.value) : null;
        return { price, amount, first };
    });
    async function quote(final = true) {
        if (!supply.value) return;
        if (supply.value === 'printed' && !print.value) final = false;
        const requests = [total.value];
        if (final && compare.value && compare.value !== total.value) requests.push(compare.value);
        const payloads = requests.map(split);
        const cartQuantity = page.props.cartQuantity;
        const prices: Quote[] = [];
        for (const lines of payloads) {
            prices.push(await fetchQuote(lines, controller.signal));
        }
        if (cartQuantity !== page.props.cartQuantity) throw new Error(tr('Try again'));
        if (extras.value.length && prices.some((p) => !quoteTotals(p, null, extras.value)))
            throw new Error(tr('Printing unavailable for this quantity. Choose another option.'));
        if (print.value && prices.some((p) => !quoteTotals(p, print.value, extras.value))) {
            if (final) throw new Error(tr('Printing unavailable for this quantity. Choose another option.'));
            print.value = null;
        }
        quotes.value = prices;
        stage.value = final ? 4 : 3;
        synchronize();
        if (final) say(tr('Your quote is ready.'));
        else if (supply.value === 'plain') say(tr('Without printing'));
    }
    function toClassic(): QuoteTransfer {
        const first = match.value.choice;
        const prints = first && print.value ? [transferPrint(first, print.value.a3)] : [];
        return {
            amounts: { ...amounts.value },
            color: color.value,
            supply: supply.value,
            prints: [...prints, ...extras.value],
            step: stage.value === 4 ? 'review' : stage.value === 3 ? 'print' : supply.value ? 'quantity' : 'supply',
        };
    }
    function fromClassic(draft: QuoteTransfer) {
        const [first, ...others] = draft.prints;
        const unchanged = total.value === Object.values(draft.amounts).reduce((a, b) => a + b, 0);
        const resumeQuote = unchanged && stage.value === 4;
        const keepPending = draft.supply === 'printed' && !first && !print.value && supply.value === 'printed';
        setMode(draft.supply);
        if (!keepPending) {
            technique.value = first?.technique ?? '';
            position.value = first?.position ?? '';
        }
        print.value = first ? { id: first.id, a3: first.a3 } : null;
        extras.value = others;
        color.value = draft.color;
        amounts.value = { ...draft.amounts };
        if (!unchanged && total.value) target.value = total.value;
        persist();
        return resumeQuote || draft.step === 'review';
    }
    async function loadClassic(card: AssistantProduct, draft: QuoteTransfer) {
        if (product.value?.slug !== card.slug) {
            reset();
            await choose(card);
        }
        return fromClassic(draft);
    }
    async function send(q: string) {
        const last = history.value.at(-1);
        if (!last?.user || last.text !== q) say(q, true);
        if (!product.value) {
            const topic = helpTopic(q);
            if (topic) {
                const answers = {
                    guide: tr('I can help you choose an item, compare models and prepare a quote. What do you need?'),
                    quote: tr(
                        'Choose an item first. On its page we will select quantities and any printing, then check the total together.',
                    ),
                    supply: tr(
                        'Plain means without printing. For personalised items you choose the printing technique and position on the product page.',
                    ),
                    artwork: tr(
                        'For a personalised item you can attach your artwork at the confirmation step, after choosing the printing position.',
                    ),
                };
                say(answers[topic]);
                return;
            }
        }
        const intent = printIntent(q);
        const features = productFeatures(q);
        if (
            product.value &&
            print.value &&
            stage.value >= 3 &&
            /\b(aggiungi|anche|inoltre|add|also)\b/i.test(q) &&
            intent.mode === 'printed'
        ) {
            stage.value = 3;
            const choice = printMatch(remaining.value, intent.technique || match.value.type, intent.position).choice;
            if (choice) addPrint(choice.combination_id);
            else error.value = tr('Select another available position and technique.');
            return;
        }
        if (!product.value && cards.value.length) {
            const index = productReference(q, cards.value);
            if (cards.value[index]) {
                await choose(cards.value[index]);
                return;
            }
            if (
                features.length &&
                cards.value.some((c) => features.every((k) => traits(c).includes(k))) &&
                !/\d/.test(q)
            ) {
                hints.value = features;
                remember(q);
                return;
            }
        }
        if (product.value) {
            const splitAmounts = splitWithPrinting(
                q,
                visible.value.map((v) => ({ id: v.id, size: label(v, false) })),
                locale.value,
            );
            if (plainOnly.value && intent.mode === 'printed' && !splitAmounts) {
                say(tr('This item is only available without printing.'));
                return;
            }
            if (splitAmounts) {
                remember(q);
                amounts.value = { ...amounts.value, ...splitAmounts };
                say(tr('Quantities updated. Check your selection.'));
                if (total.value && supply.value === 'printed') await quote(false);
                return;
            }
        }
        if (
            (product.value || results.value?.total) &&
            intent.mode &&
            !/\b(?:magliett\w*|t-shirt|felp\w*|polo|bors\w*|pantalon\w*)\b/i.test(q)
        ) {
            remember(q);
            if (product.value && total.value && intent.mode === 'printed' && stage.value === 2) await quote(false);
            if (!/\b(?:bianc\w*|ner\w*|ross\w*|blu|verd\w*|taglia)\b/i.test(q)) return;
        }
        if (/^(?=.*[a-z])(?=.*[0-9])[a-z0-9-]{5,40}$/i.test(q) && !product.value) {
            await browse({
                q,
                category: '',
                brand: '',
                color: '',
                available: false,
                quantity: 0,
                compare: 0,
                size: '',
                partial: false,
            });
            return;
        }
        if (
            product.value &&
            total.value &&
            supply.value &&
            /^(?:s[iì]|ok|continua|procedi|calcola(?: preventivo)?|preventivo)[.!]?$/i.test(q)
        ) {
            await quote(stage.value === 3 || supply.value === 'plain');
            return;
        }
        const f = await interpretRequest(
            (retry) =>
                jsonRequest<Search>(
                    '/ai-search',
                    'post',
                    {
                        q: retry && !product.value ? retryQuery(q) : q,
                        locale: locale.value,
                        chat: product.value ? 'selected' : 'browse',
                    },
                    controller.signal,
                ),
            controller.signal,
        );
        if (f.q || f.category || f.brand || (!product.value && f.color && !f.partial)) {
            if (results.value?.total) {
                setMode('');
            }
            remember(q);
            hints.value = features;
            f.sizes = requestedSizes(q, locale.value);
            if (f.sizes) f.quantity = f.sizes.split(', ').reduce((n, s) => n + parseInt(s, 10), 0);
            await browse(f);
            return;
        }
        if (!product.value) {
            remember(q);
            say(tr('Which product are you looking for?'));
            return;
        }
        if (f.color || f.size) {
            filter.value = {
                ...filter.value!,
                sizes: f.size ? '' : filter.value?.sizes,
                size: f.size || filter.value?.size || '',
                color: f.color || filter.value!.color,
            };
            if (f.quantity) target.value = f.quantity;
            if (f.color) pick(matches.value.length === 1 ? matches.value[0].id : 0);
            else pick(color.value);
            invalidate();
            say(tr('Check the variant and quantities before calculating.'));
            return;
        }
        if (f.quantity && lines.value.length) {
            if (f.compare) {
                const next = split(f.quantity);
                amounts.value = Object.fromEntries(next.map((l) => [l.variant_id, l.quantity]));
                compare.value = f.compare;
            } else compare.value = f.quantity === total.value ? 0 : f.quantity;
            await quote();
            return;
        }
        if (f.quantity) {
            target.value = f.quantity;
            compare.value = f.compare;
            pick(color.value);
        }
    }
    return {
        tr,
        runningQuote,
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
        error,
        filter,
        results,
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
        stage,
        print,
        totals,
        photo,
        edit,
        say,
    };
}
