import { interfaceText as t } from './interfaceText.ts';
import type { Issue } from './shopNetwork';

export const periods = {
    get monthly() {
        return t('Mensile', 'Monthly');
    },
    get annual() {
        return t('Annuale', 'Annual');
    },
};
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
    get products() {
        return t('Prodotti', 'Products');
    },
    get admins() {
        return t('Amministratori', 'Administrators');
    },
    get mediaMiB() {
        return t('Spazio privato (MiB)', 'Private storage (MiB)');
    },
};
export const modes: Record<string, string> = {
    get included() {
        return t('Incluso', 'Included');
    },
    get extra() {
        return t('Extra', 'Extra');
    },
    get excluded() {
        return t('Escluso', 'Excluded');
    },
};

export const euro = (cents: number, locale = 'it-IT') =>
    new Intl.NumberFormat(locale, { style: 'currency', currency: 'EUR' }).format(cents / 100);

export function price(rate?: Rate, locale = 'it-IT') {
    if (!rate) return t('Disabilitato', 'Turned off');
    if (rate.mode === 'quote') return t('Su preventivo', 'On request');
    return rate.mode === 'free' ? t('Gratuito', 'Free') : euro(rate.cents, locale);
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
    if (plan.archived)
        return [{ tone: 'info', text: t('Archiviato, non più assegnabile', 'Archived, no longer assignable') }];
    const issues: Issue[] = [];
    if (!plan.current) issues.push({ tone: 'info', text: t('Bozza mai pubblicata', 'Draft never published') });
    else if (plan.draft)
        issues.push({ tone: 'warning', text: t('Modifiche in bozza da pubblicare', 'Draft changes to publish') });
    const missing = Object.entries(shownDraft(plan).terms.modules ?? {})
        .filter(([id, module]) => id in labels && module.mode !== 'excluded' && !available[id])
        .map(([id]) => labels[id]);
    if (missing.length)
        issues.push({
            tone: 'warning',
            text:
                t('Moduli non assegnabili al momento:', 'Modules currently not assignable:') + ' ' + missing.join(', '),
        });
    return issues;
}

const extraPrices = (prices?: Prices, locale = 'it-IT') =>
    Object.entries(prices ?? {})
        .map(([period, cents]) => periods[period as Period] + ' ' + euro(cents, locale))
        .join(' / ');

function rateText(rate?: Rate, locale = 'it-IT') {
    const promotion = rate?.promotion;
    if (!promotion) return price(rate, locale);
    return t(':a · :b per :c periodi, adesione :d – :e', ':a · :b for :c periods, sign-up :d – :e', {
        a: price(rate, locale),
        b: euro(promotion.cents, locale),
        c: promotion.periods,
        d: promotion.from,
        e: promotion.until,
    });
}

function limitText(limit: Limit) {
    if (limit.value === null) return t('Illimitato', 'Unlimited');
    return `${limit.value} · ${limit.blocking ? t('Bloccante', 'Blocking') : t('Informativo', 'Informational')} · ${t('avviso', 'warning at')} ${limit.warningPercent}%`;
}

export type PlanSection = { title: string; rows: Record<string, string> };

export function planSections(draft: Draft, labels: Record<string, string>, locale = 'it-IT'): PlanSection[] {
    const { terms } = draft;
    return [
        {
            title: t('Presentazione', 'Presentation'),
            rows: {
                [t('Nome', 'Name')]: terms.name,
                [t('Descrizione', 'Description')]: terms.description,
                [t('Visibilità', 'Visibility')]: draft.visible ? t('Pubblico', 'Public') : t('Privato', 'Private'),
                [t('Ordine', 'Order')]: String(draft.position),
                [t('Assistenza', 'Support')]: terms.support,
            },
        },
        {
            title: t('Prezzi e prova', 'Prices and trial'),
            rows: {
                [t('Mensile', 'Monthly')]: rateText(terms.rates.monthly, locale),
                [t('Annuale', 'Annual')]: rateText(terms.rates.annual, locale),
                [t('Prova', 'Trial')]: terms.trialDays + ' ' + t('giorni', 'days'),
            },
        },
        {
            title: t('Limiti', 'Limits'),
            rows: Object.fromEntries(
                Object.entries(terms.limits ?? {}).map(([id, limit]) => [resources[id] ?? id, limitText(limit)]),
            ),
        },
        {
            title: t('Moduli', 'Modules'),
            rows: Object.fromEntries(
                Object.entries(labels).map(([id, label]) => {
                    const module = terms.modules?.[id];
                    return [
                        label,
                        module
                            ? (modes[module.mode] + ' ' + extraPrices(module.prices, locale)).trim()
                            : t('Escluso', 'Excluded'),
                    ];
                }),
            ),
        },
        {
            title: t('Pacchetti aggiuntivi', 'Additional packages'),
            rows: Object.fromEntries(
                Object.entries(terms.packs ?? {}).map(([id, pack]) => [
                    t('Extra', 'Extra') + ' ' + id,
                    `${pack.units} ${resources[pack.resource]} · ${extraPrices(pack.prices, locale)}`,
                ]),
            ),
        },
    ].filter((section) => Object.keys(section.rows).length);
}

export const planSummary = (draft: Draft, labels: Record<string, string>, locale = 'it-IT'): Record<string, string> =>
    Object.assign({}, ...planSections(draft, labels, locale).map((section) => section.rows));
