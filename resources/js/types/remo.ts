import type { QuotePrices } from './quoteTransfer';
import type { CatalogCard } from './catalog';

export type Advice = { reply: string; search: string; families?: string };
type Exchange = { customer: string; answer: string };
export type Consultation = { locale: string; message: string; history: Exchange[] };
export type ProductEstimate = {
    family: string;
    sku: string;
    variant_id: number;
    variant?: string;
    quantity: number;
    example: boolean;
    managed: boolean;
    net: number;
    gross: number;
    print_net: number;
    print_gross: number;
    technique?: string;
    position?: string;
    combination?: number;
    tier_minimum?: number;
    image?: string;
};

export type Proposal = CatalogCard & { estimate: ProductEstimate; techniques?: ProductEstimate[] };
export type QuoteBudget = { unit?: number; total?: number; net: boolean };

export function budgetBalance(budget: QuoteBudget, quantity: number, net: bigint, gross: bigint) {
    const caps: bigint[] = [];
    if (Number.isSafeInteger(budget.total) && budget.total! >= 0) caps.push(BigInt(budget.total!));
    if (Number.isSafeInteger(budget.unit) && budget.unit! >= 0) caps.push(BigInt(budget.unit!) * BigInt(quantity));
    if (caps.length) return caps.reduce((a, b) => (a < b ? a : b)) - (budget.net ? net : gross);
}

export function selectedProposal(card: Proposal, combination?: number): Proposal {
    const alt = card.techniques?.find((e) => e.combination === combination);
    if (!alt) return card;
    return {
        ...card,
        estimate: alt,
        image: alt.image || card.image,
        price_cents: Math.round(alt.gross / alt.quantity),
        net_cents: Math.round(alt.net / alt.quantity),
    };
}

export function mostPieces(items: Proposal[], net: boolean) {
    return items.reduce<Proposal | undefined>((pick, row) => {
        const a = row.estimate,
            b = pick?.estimate;
        if (!b || a.quantity > b.quantity) return row;
        if (a.quantity === b.quantity && (net ? a.net < b.net : a.gross < b.gross)) return row;
        return pick;
    }, undefined);
}
export type Proposals = {
    items: Proposal[];
    total: number;
    page: number;
    last: number;
    next_pack: number;
    explicit: boolean;
    quantity: number;
    printed: boolean;
    shipping: boolean;
    net_budget: boolean;
    budget: boolean;
    maximize?: boolean;
    needs_total?: boolean;
    recipient?: 'team' | 'clients' | '';
    occasion?: 'event' | 'team' | 'office' | '';
    limits?: { unit?: number; total?: number };
};

// Use exact order totals, including setup. Rounded unit prices are for display only.
export function proposalCosts({ quantity, net_budget, limits }: Proposals, items: Proposal[]) {
    if (!quantity || !items.length || items.some(({ estimate: e }) => e.example || e.quantity !== quantity)) return;
    const amounts = items.map(({ estimate: e }) => (net_budget ? e.net : e.gross));
    const low = Math.min(...amounts);
    const high = Math.max(...amounts);
    const ceiling = Math.min(limits?.total ?? Infinity, (limits?.unit ?? Infinity) * quantity);
    return {
        amounts,
        low,
        high,
        remaining: Number.isSafeInteger(ceiling) && ceiling >= low ? ceiling - low : undefined,
        cheapest: items.filter((_, i) => amounts[i] === low),
    };
}

export function proposalIntent(message: string) {
    const q = message
        .trim()
        .toLowerCase()
        .replace(/[.!?]+$/, '');
    if (
        /^(?:mostrami |vediamo |hai |show me )?(?:altre idee|altri modelli|altre proposte|alternative|altre alternative|more options|alternatives)$/.test(
            q,
        )
    )
        return 'more';
    if (
        /^(?:confronta(?:li|le| questi| questi prodotti| i modelli| le proposte)?|confronto|che differenza c[’']è|quali sono le differenze|compare(?: them| these)?|what[’']s the difference)$/.test(
            q,
        )
    )
        return 'compare';
    if (
        /^(?:qual[ei](?: mi)? (?:consigli|sceglieresti|conviene)|cosa (?:mi )?consigli|qual [eè] (?:il|la) più (?:economic[ao]|conveniente)|(?:il|la) più economic[ao]|qualcosa di più economico|which (?:one )?(?:is cheapest|would you choose)|lequel choisiriez-vous *|welches würden sie wählen|¿cuál elegirías)$/.test(
            q,
        )
    )
        return 'value';
}

// Resolve only unambiguous references in the order currently visible to the shopper.
export function proposalReferences(message: string, rows: Proposal[]) {
    const text = message
        .trim()
        .toLowerCase()
        .replace(/[.!?]+$/, '');
    const pair = text.match(/^(?:confronta|compare) (.+?) (?:e|con|and|with) (.+)$/);
    if (pair) {
        const [left, right] = pair.slice(1).map((s) => productReference(s, rows));
        if (left >= 0 && right >= 0 && left !== right && rows[left] && rows[right]) return [rows[left], rows[right]];
    }
    const question = text.match(/^(?:perch[ée] (?:scegliere |mi consigli )?|cosa (?:ha|offre) |why )(.+)$/);
    if (question) {
        const row = rows[productReference(question[1], rows)];
        if (row) return [row];
    }
    return [];
}

export function productDetail(summary = '') {
    // Supplier print suggestions may differ from the actual offer returned by the configurator.
    const text = summary
        .split(/(?:tecnic(?:a|he) di stampa|stampa consigliata|printing technique| - dimensioni:)/i)[0]
        .replace(/\s+/g, ' ')
        .trim();
    return text.length > 124 ? text.slice(0, 124).replace(/\s+\S*$/, '') + '…' : text;
}

export function comparison(estimates: ProductEstimate[]) {
    if (estimates.length < 2 || !estimates.every((e) => e.quantity === estimates[0].quantity)) return;
    const min = Math.min(...estimates.map((e) => e.gross));
    const max = Math.max(...estimates.map((e) => e.gross));
    return max > min ? { min, difference: max - min } : undefined;
}

// Generic print qualifiers belong to the configurator, not the catalogue query.
export function catalogueQuery(search: string) {
    return search
        .replace(
            /\b(?:(?:con|senza|with|without|avec|sans|mit|ohne|sin) (?:(?:il|la|un|le|el|a) )?)?(?:logo|personalizzat[aeoi]|personalizzazion[ei]|personali[sz]ed|personalizad[aeo]s?)\b/gi,
            '',
        )
        .replace(/\s+/g, ' ')
        .replace(/ +,/g, ',')
        .replace(/,(?: *,)+/g, ',')
        .replace(/^[, ]+|[, ]+$/g, '');
}

// Keep the initial brief and the latest exchanges in this mounted assistant only.
export function createConsultation(
    request: (input: Consultation) => Promise<Advice>,
    searchCatalogue: (query: string, message: string) => Promise<string>,
    recommend?: (input: Consultation, advice: Advice, query: string) => Promise<string | undefined>,
) {
    let history: Exchange[] = [];
    return {
        async ask(message: string, locale: string, refine?: (input: Consultation) => Promise<string | undefined>) {
            const input = { locale, message, history };
            let answer = await refine?.(input);
            if (answer === undefined) {
                const advice = await request(input);
                const query = catalogueQuery(advice.search);
                // Only the catalogue can say whether the search actually found anything.
                const checked = await recommend?.(input, advice, query);
                answer = checked ?? (advice.search ? await searchCatalogue(query, message) : advice.reply);
            }
            if (history.length >= 8) history = [history[0], ...history.slice(-6)];
            history = [...history, { customer: message, answer }];
            return answer;
        },
        reset() {
            history = [];
        },
    };
}

export function helpTopic(text: string) {
    const q = text
        .trim()
        .toLowerCase()
        .replace(/[?!.]+$/, '');
    if (/^(ciao|salve|buongiorno|buonasera|hi|hello|aiuto|help|cosa puoi fare|come funziona|what can you do)$/.test(q))
        return 'guide';
    if (!/^(come |posso |dove |quando |che |cosa |qual[ei] |si pu[oò] |how |can |what |where |when )/.test(q)) return;
    if (/\b(file|grafica|grafiche|logo|artwork)\b/.test(q) && /caric|invi|alleg|upload|attach/.test(q))
        return 'artwork';
    if (
        /\b(neutr[oaie]|personalizzat[oaie]|plain|personalised)\b/.test(q) &&
        /differenz|significa|vuol dire|intende|difference|mean/.test(q)
    )
        return 'supply';
    if (
        /^(come (?:si |posso )?(?:funziona|fare|faccio|ottenere|ottengo|richiedere|richiedo|calcolare|calcolo)(?: per (?:fare|ottenere|richiedere))? (?:un |il )?preventivo|how (?:do i get|to get) a quote)$/.test(
            q,
        )
    )
        return 'quote';
}

export type PrintChoice = { id: number; a3: boolean };

function groupedAmounts(text: string, locale: string) {
    return text.replace(
        /(?<![\p{L}\d.,-])([1-9]\d{0,2})([., \u00a0\u202f])(\d{3})(?!\d|[.,]\d)(?=$|\s|[.,;!?+]|(?:[smlx]+|pz)\b)/giu,
        (raw, a, separator, b) => (/\s/.test(separator) || separator === (locale === 'en' ? ',' : '.') ? a + b : raw),
    );
}

// Keep every quantity paired with its actual variant. A single model size field cannot represent a split.
export function sizeSplit(text: string, variants: { id: number; size: string }[], locale = 'it') {
    const parts = groupedAmounts(text, locale)
        .trim()
        .toUpperCase()
        .replace(/[.!?]$/, '')
        .split(/\s*(?:[,;+]|\s+(?:E|AND|ET|UND|Y)\s+)\s*/);
    const amounts: Record<number, number> = {};
    for (const part of parts) {
        const pair = part.match(/^(\d{1,6})\s*(?:(?:PZ|PEZZI|PCS)\s+)?(?:(?:IN |DI )?TAGLIA )?([A-Z0-9/]+)$/);
        if (!pair || /^\d+$/.test(part)) return;
        const found = variants.filter((v) => v.size.toUpperCase() === pair[2]);
        if (found.length !== 1 || found[0].id in amounts) return;
        amounts[found[0].id] = Number(pair[1]);
    }
    return amounts;
}
export function quoteTotals(price: QuotePrices, choice: PrintChoice | null, extra: PrintChoice[] = []) {
    const option = choice ? price.options.find((o) => o.combination_id === choice.id) : undefined;
    let printNet = 0n,
        printGross = 0n;
    const positions = new Set<number>();
    for (const item of choice ? [choice, ...extra] : extra) {
        const row = price.options.find((o) => o.combination_id === item.id);
        const net = item.a3 ? row?.a3_net : row?.net;
        const gross = item.a3 ? row?.a3_gross : row?.gross;
        if (!row || net == null || gross == null || positions.has(row.position_id)) return null;
        positions.add(row.position_id);
        printNet += BigInt(net);
        printGross += BigInt(gross);
    }
    const net = BigInt(price.goods_net) + printNet;
    const gross = BigInt(price.goods_gross) + printGross;
    const n = BigInt(price.quantity);
    return {
        option,
        net,
        gross,
        vat: gross - net,
        average: (net * 2n + n) / (2n * n),
        printNet,
    };
}

const sizeOrder = ['XXXS', 'XXS', 'XS', 'S', 'M', 'L', 'XL', 'XXL', '2XL', '3XL', '4XL', '5XL', '6XL'];
export function orderedVariants<T>(variants: T[], name: (v: T) => string) {
    const rank = (v: T) => sizeOrder.indexOf(name(v).toUpperCase());
    return variants.every((v) => rank(v) >= 0) ? [...variants].sort((a, b) => rank(a) - rank(b)) : variants;
}

export function retryQuery(q: string) {
    return q.replace(/^(?:cerco|vorrei|mi servono|sto cercando|avrei bisogno di)\s+(?=\S)/i, '');
}

export async function interpretRequest<T>(request: (retry: boolean) => Promise<T>, signal: AbortSignal) {
    try {
        return await request(false);
    } catch (e) {
        if (signal.aborted || !(e instanceof Error) || e.cause !== 503) throw e;
        return request(true);
    }
}

export type Supply = 'plain' | 'printed' | '';
export function printIntent(text: string) {
    const q = text
        .toLowerCase()
        .replace(/\bdue\b/g, '2')
        .replace(/\btre\b/g, '3')
        .replace(/\b(?:un|uno) colore\b/g, '1 colore')
        .replace(/\ba (\d) color/g, '$1 color');
    const plain =
        /\b(neutr[aeoi]|(?:senza|niente|togli|rinuncio a(?:l|lla)?) (?:(?:il|la) )?(?:stampa|personalizzazion[ei]|logo)|non personalizzat[aeoi]|unprinted|plain|without printing|sans impression|ohne druck|sin impresión)\b/.test(
            q,
        );
    const technique =
        q.match(
            /\b(serigrafia(?: [1-9] color[ei])?|ricamo|stampa digitale|(?:stampa )?dtf(?: quadricromia)?)\b/,
        )?.[0] ?? '';
    const pos =
        q.match(
            /\b(lato cuore|cuore|lato destro|fronte|davanti|petto|schiena|retro|dietro|manica (?:sinistra|destra)|sottocollo|etichetta)\b/,
        )?.[0] ?? '';
    const aliases: Record<string, string> = {
        cuore: 'lato cuore',
        schiena: 'retro',
        dietro: 'retro',
        davanti: 'fronte',
        petto: 'fronte',
    };
    const printed =
        technique ||
        pos ||
        /\b(personalizz\w*|stamp[ae]|stampat[aeoi]|logo|printed|printing|personalised|impression|druck|impresión)\b/.test(
            q,
        );
    const mode: Supply = plain ? 'plain' : printed ? 'printed' : '';
    return { mode, technique: plain ? '' : technique, position: plain ? '' : (aliases[pos] ?? pos) };
}

export function printMatch(options: QuotePrices['options'], technique: string, position: string) {
    const types = [...new Set(options.map((o) => o.technique))];
    const requested = technique.toLowerCase();
    const found = types.filter((t) => t.toLowerCase().includes(requested));
    const type = types.find((t) => t.toLowerCase() === requested) ?? (requested && found.length === 1 ? found[0] : '');
    const positions = options.filter((o) => o.technique === type);
    const choices = positions.filter((o) => o.position.toLowerCase() === position.toLowerCase());
    return { types, type, positions, choice: choices.length === 1 ? choices[0] : undefined };
}

const features = {
    junior: /\b(?:child(?:ren)?|kids?|junior|youth|bambin[oaie]|ragazz[oi])\b/i,
    women: /\b(?:ladies|women|woman|donn[ae])\b/i,
    men: /\b(?:men|man|uomo|uomini)\b/i,
    adult: /\b(?:adults?|adult[oi]|unisex)\b/i,
    organic: /\b(?:organic|biologic[oaie])\b/i,
    long: /\b(?:long\s*sleeve[s]?|manic[ah]e? lung[ah]e?)\b/i,
    heavy: /\b(?:heavyweight|pesant[ei])\b/i,
};
export function productFeatures(text: string) {
    return (Object.keys(features) as (keyof typeof features)[]).filter((key) => features[key].test(text));
}
export function productReference(q: string, cards: { model: string; name: string }[]) {
    const query = q.toLowerCase().trim();
    const direct = cards.filter((c) =>
        [c.model, c.model.split('-').at(-1)!, c.name].some((v) => v.length >= 3 && v.toLowerCase() === query),
    );
    if (direct.length === 1) return cards.indexOf(direct[0]);
    const ord = query.match(
        /^(?:(?:scelgo|prendo|preferisco|vorrei) )?(?:(?:la|il|lo|l’|l') ?)?(prim|second|terz|quart|quint|sest)[ao](?: modello)?[.!]?$/,
    );
    return ord ? ['prim', 'second', 'terz', 'quart', 'quint', 'sest'].indexOf(ord[1]) : -1;
}

// Retain only explicit size/count pairs, never the customer's original message.
export function requestedSizes(text: string, locale = 'it') {
    text = groupedAmounts(text, locale);
    if (/\d[.,]\d/.test(text)) return '';
    const pairs = Array.from(
        text.toUpperCase().matchAll(/\b(\d{1,6})\s*(?:TAGLIA )?(XXXS|XXS|XS|S|M|L|XL|XXL|[2-6]XL)\b/g),
    );
    if (!pairs.length || new Set(pairs.map((m) => m[2])).size !== pairs.length) return '';
    return pairs.map((m) => m[1] + ' ' + m[2]).join(', ');
}

export function splitWithPrinting(text: string, variants: { id: number; size: string }[], locale = 'it') {
    const direct = sizeSplit(text, variants, locale);
    if (direct) return direct;
    const match = text.match(/^(.+?)\s+(?:con|senza|with|without)\s+(.+)$/i);
    if (!match || !printIntent(text).mode || /\d+\s*(?:taglia|[smlx]+)\b/i.test(match[2])) return;
    return sizeSplit(match[1], variants, locale);
}

export function remainingPrints(options: QuotePrices['options'], primary: PrintChoice | null, extras: PrintChoice[]) {
    const ids = new Set(extras.map((p) => p.id));
    if (primary) ids.add(primary.id);
    const used = new Set(options.filter((o) => ids.has(o.combination_id)).map((o) => o.position_id));
    return options.filter((o) => !used.has(o.position_id));
}
