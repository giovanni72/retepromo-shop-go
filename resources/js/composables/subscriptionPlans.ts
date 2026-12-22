import type { Issue } from './shopNetwork';

export const periods = { monthly: 'Mensile', annual: 'Annuale' };
export type Period = keyof typeof periods;
export type Prices = Record<Period, number>;
export type Rate = {
    mode: string;
    cents: number;
    promotion?: { from: string; until: string; periods: number; cents: number };
};
export type Limit = { value: number | null; blocking: boolean; warningPercent: number };
export type Pack = { resource: string; units: number; prices: Prices };
export type Terms = {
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
export type Draft = { terms: Terms; visible: boolean; position: number };
export type Plan = {
    id: number;
    code: string;
    version: number;
    published: number;
    archived: boolean;
    current: Draft | null;
    draft: Draft | null;
};
export type Revision = Draft & { stores: number; revision: number; publishedAt: string; publishedBy: number };
export type PlanSettings = { minimumCents: number; defaultPlan: number | null; version: number };
export type PlanFilter = 'active' | 'draft' | 'published' | 'archived';

export const resources: Record<string, string> = {
    products: 'Prodotti',
    admins: 'Amministratori',
    mediaMiB: 'Spazio privato (MiB)',
};
export const modes: Record<string, string> = { included: 'Incluso', extra: 'Extra', excluded: 'Escluso' };

export const euro = (cents: number, locale = 'it-IT') =>
    new Intl.NumberFormat(locale, { style: 'currency', currency: 'EUR' }).format(cents / 100);

export function price(rate?: Rate, locale = 'it-IT') {
    if (!rate) return 'Disabilitato';
    if (rate.mode === 'quote') return 'Su preventivo';
    return rate.mode === 'free' ? 'Gratuito' : euro(rate.cents, locale);
}

/** The conditions in force, or the draft of a plan never published. */
export const shownDraft = (plan: Plan) => (plan.current ?? plan.draft)!;

export const planFilters: Record<PlanFilter, (plan: Plan) => boolean> = {
    active: (plan) => !plan.archived,
    draft: (plan) => !plan.archived && !!plan.draft,
    published: (plan) => !plan.archived && !!plan.current,
    archived: (plan) => plan.archived,
};

export function planIssues(plan: Plan, labels: Record<string, string>, available: Record<string, boolean>): Issue[] {
    if (plan.archived) return [{ tone: 'info', text: 'Archiviato, non più assegnabile' }];
    const issues: Issue[] = [];
    if (!plan.current) issues.push({ tone: 'info', text: 'Bozza mai pubblicata' });
    else if (plan.draft) issues.push({ tone: 'warning', text: 'Modifiche in bozza da pubblicare' });
    const missing = Object.entries(shownDraft(plan).terms.modules ?? {})
        .filter(([id, module]) => id in labels && module.mode !== 'excluded' && !available[id])
        .map(([id]) => labels[id]);
    if (missing.length)
        issues.push({ tone: 'warning', text: 'Moduli non assegnabili al momento: ' + missing.join(', ') });
    return issues;
}

const extraPrices = (prices?: Prices, locale = 'it-IT') =>
    Object.entries(prices ?? {})
        .map(([period, cents]) => periods[period as Period] + ' ' + euro(cents, locale))
        .join(' / ');

function rateText(rate?: Rate, locale = 'it-IT') {
    const promotion = rate?.promotion;
    if (!promotion) return price(rate, locale);
    return `${price(rate, locale)} · ${euro(promotion.cents, locale)} per ${promotion.periods} periodi, adesione ${promotion.from} – ${promotion.until}`;
}

function limitText(limit: Limit) {
    if (limit.value === null) return 'Illimitato';
    return `${limit.value} · ${limit.blocking ? 'Bloccante' : 'Informativo'} · avviso ${limit.warningPercent}%`;
}

export type PlanSection = { title: string; rows: Record<string, string> };

export function planSections(draft: Draft, labels: Record<string, string>, locale = 'it-IT'): PlanSection[] {
    const { terms } = draft;
    return [
        {
            title: 'Presentazione',
            rows: {
                Nome: terms.name,
                Descrizione: terms.description,
                Visibilità: draft.visible ? 'Pubblico' : 'Privato',
                Ordine: String(draft.position),
                Assistenza: terms.support,
            },
        },
        {
            title: 'Prezzi e prova',
            rows: {
                Mensile: rateText(terms.rates.monthly, locale),
                Annuale: rateText(terms.rates.annual, locale),
                Prova: terms.trialDays + ' giorni',
            },
        },
        {
            title: 'Limiti',
            rows: Object.fromEntries(
                Object.entries(terms.limits ?? {}).map(([id, limit]) => [resources[id] ?? id, limitText(limit)]),
            ),
        },
        {
            title: 'Moduli',
            rows: Object.fromEntries(
                Object.entries(labels).map(([id, label]) => {
                    const module = terms.modules?.[id];
                    return [
                        label,
                        module ? (modes[module.mode] + ' ' + extraPrices(module.prices, locale)).trim() : 'Escluso',
                    ];
                }),
            ),
        },
        {
            title: 'Pacchetti aggiuntivi',
            rows: Object.fromEntries(
                Object.entries(terms.packs ?? {}).map(([id, pack]) => [
                    'Extra ' + id,
                    `${pack.units} ${resources[pack.resource]} · ${extraPrices(pack.prices, locale)}`,
                ]),
            ),
        },
    ].filter((section) => Object.keys(section.rows).length);
}

export const planSummary = (draft: Draft, labels: Record<string, string>, locale = 'it-IT'): Record<string, string> =>
    Object.assign({}, ...planSections(draft, labels, locale).map((section) => section.rows));
