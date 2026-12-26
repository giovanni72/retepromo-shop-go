export type CheckSummary = {
    status: 'ready' | 'limited' | 'blocked' | 'incomplete' | 'unknown';
    checked_at: string | null;
    stale: boolean;
    issues: number;
};
export type Amounts = { net: string; tax: string; gross: string };
export type Finding = { code: string; level: 'blocked' | 'limited' | 'info' | 'ok'; detail?: string };
export type PurchaseCheck = CheckSummary & {
    details?: {
        currency: string;
        findings: Finding[];
        samples: {
            country: string;
            failure?: 'shipping' | 'payment' | 'item';
            code: string;
            quantity: number;
            variant: boolean;
            promotion: boolean;
            goods: string;
            shipping: string;
            fee: string;
            payments: string[];
            total?: Amounts;
        }[];
        probes: {
            country: string;
            method: string;
            kind: 'zero' | 'shipping' | 'minimum' | 'gateway';
            amount: string;
            fee: string;
            allowed: boolean;
        }[];
    };
};
export type Options = {
    countries: string[];
    country: string;
    groups: { id: number; name_it: string; name_en: string }[];
    methods: { id: number; name: string; shipping: boolean; countries: string[] }[];
};
export type Choice = {
    product_id: number;
    variant_id: number;
    name: string;
    code: string;
    minimum: number;
    packs: number;
    stock: number | null;
};
export type Preview = {
    issue: string;
    reason: string;
    closed: boolean;
    currency: string;
    mode: string;
    required: string[];
    lines: { code: string; quantity: number; rate: number; price: string; promo: string; issue: string }[];
    methods: { id: number; name: string; threshold: string; selected: boolean; fee: Amounts | null; reason?: string }[];
    group: string;
    discount: string;
    goods: Amounts;
    total: Amounts | null;
};
