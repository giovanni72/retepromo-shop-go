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
export type PrintCombination = {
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
export type PrintPrice = { combination_id: number; tier_id: number; unit_cents: number; setup_cents: number };

export function printCodeChoices(entries: PrintEntry[]) {
    return entries.map((entry) => ({
        value: String(entry.id),
        label: entry.code + ' · ' + entry.name + (entry.active ? '' : ' (inattivo)'),
    }));
}
