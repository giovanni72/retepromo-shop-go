export type Period = 'monthly' | 'annual';
export type Limit = { value: number | null; blocking: boolean; warningPercent: number };
export type Prices = Partial<Record<Period, number>>;
export type Terms = {
    features?: Record<string, boolean>;
    name: string;
    support: string;
    trialDays: number;
    rates: Partial<
        Record<
            Period,
            { mode: string; cents: number; promotion?: { from: string; until: string; periods: number; cents: number } }
        >
    >;
    modules: Record<string, { mode: string; prices?: Prices }> | null;
    limits: Record<string, Limit> | null;
    packs: Record<string, { resource: string; units: number; prices: Prices }> | null;
};
export type PublishedPlan = { id: number; published: number; code: string; current: { terms: Terms } };
export type Offer = {
    planId: number;
    revision: number;
    trialDays: number;
    reason: string;
    support: string;
    ends: string;
    expected?: number;
    selection: {
        features: Record<string, boolean>;
        period: Period;
        starts: string;
        baseCents?: number;
        totalCents?: number;
        modules: Record<string, boolean>;
        modulePrices: Record<string, number>;
        limits: Record<string, Limit>;
        packs: Record<string, number>;
        packPrices: Record<string, number>;
    };
};
export type Subscription = {
    terms: Terms;
    offer: Offer;
    paidPeriods: number;
    quote: {
        features?: Record<string, boolean>;
        totalCents: number;
        renewalCents: number;
        calculatedCents: number;
        extrasCents: number;
        minimumCents: number;
        promoPeriods: number;
        included: string[] | null;
        limits: Record<string, Limit>;
    };
};
export const money = (cents: number) =>
    new Intl.NumberFormat('it-IT', { style: 'currency', currency: 'EUR' }).format(cents / 100);
