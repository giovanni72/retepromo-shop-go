export type Directory = 'types' | 'positions' | 'codes' | 'tiers';
export type PrintEntry = {
    image?: string;
    id: number;
    name: string;
    code: string;
    sort_order: number;
    active: boolean;
    revision: number;
    minimum: number;
    a3_percent_bp: number | null;
    allows_upload: boolean;
    supports_format: boolean;
};
export type PrintList = {
    id: number;
    code: string;
    name: string;
    revision: number;
    guaranteed_quantity: number;
    guaranteed_cents: number;
    prices: Omit<PrintPrice, 'combination_id'>[];
    links: { id: number; label: string }[];
};
export type PrintCombination = {
    list_id: number | null;
    id: number;
    code_id: number;
    position_id: number;
    position: string;
    type_id: number;
    technique: string;
    revision: number;
    active: boolean;
    guaranteed_quantity: number;
    guaranteed_cents: number;
};
export type CodeLink = Pick<PrintCombination, 'id' | 'code_id' | 'position_id' | 'type_id' | 'active' | 'revision'>;
export type PrintPrice = { combination_id: number; tier_id: number; unit_cents: number; setup_cents: number };

export function printCodeChoices(entries: PrintEntry[]) {
    return entries.map((entry) => ({
        value: String(entry.id),
        label: entry.code + ' · ' + entry.name + (entry.active ? '' : ' (inattivo)'),
    }));
}

export function tierRanges(tiers: PrintEntry[]) {
    const active = tiers.filter((t) => t.active).sort((a, b) => a.minimum - b.minimum);
    const ranges = new Map<number, string>();
    active.forEach((tier, i) => {
        const next = active[i + 1];
        ranges.set(
            tier.id,
            !next
                ? tier.minimum + ' e oltre'
                : next.minimum - 1 === tier.minimum
                  ? 'solo ' + tier.minimum
                  : tier.minimum + '–' + (next.minimum - 1),
        );
    });
    for (const tier of tiers) if (!ranges.has(tier.id)) ranges.set(tier.id, 'da ' + tier.minimum);
    return ranges;
}

export type ListTarget = { id: number; revision: number };
export type ListMatch = { id: number; revision: number; label: string };
export type DuplicateGroup = Pick<PrintList, 'guaranteed_quantity' | 'guaranteed_cents' | 'prices'> & {
    rows: ListMatch[];
    lists: ListMatch[];
};

export function lostCombinations(
    tiers: PrintEntry[],
    prices: { tier_id: number }[],
    available: number[],
    targets: { id: number }[],
) {
    const filled = new Set(prices.map((p) => p.tier_id));
    if (tiers.every((t) => !t.active || filled.has(t.id))) return 0;
    const active = new Set(available);
    return targets.filter((t) => active.has(t.id)).length;
}

export function lossWarning(count: number) {
    return count ? `\n\nLavorazioni che diventeranno indisponibili per tutte le quantità: ${count}. Continuare?` : '';
}
