export type TaxZone = {
    id: number;
    name: string;
    description: string;
    active: boolean;
    revision: number;
    countries: string[];
    rules: { class_id: number; rate_id: number }[];
};

export type TaxCoverageRow = {
    country: string;
    enabled: boolean;
    zone_id: number | null;
    direct_rules: number;
    zone_rules: number;
    fallback: number;
};
