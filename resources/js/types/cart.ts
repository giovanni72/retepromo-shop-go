export type CartTotals = { net: string; tax: string; gross: string };

export const freeShippingKind = 'free_shipping';
export const shippingKinds = ['courier', 'pickup', freeShippingKind];

export type CartPrint = {
    filename?: string;
    combination_id: number;
    technique: string;
    position: string;
    format?: string;
    gross: string;
};
export type CartLine = {
    prints?: CartPrint[];
    id: number;
    name: string;
    name_en?: string;
    code: string;
    slug: string;
    image?: string;
    value_ids?: number[];
    quantity: number;
    first_quantity: number;
    packs: number;
    issue: string;
    unit_cents: number;
    price_mode: 'inclusive' | 'exclusive';
    totals: CartTotals | null;
};

export type CartQuote = {
    lines: CartLine[];
    country: string;
    changed_price_ids?: number[];
    totals: CartTotals;
    group_name: string;
    group_discount: string;
    coupon_code: string | null;
    coupon_error: string;
    coupon: { code: string; discount: string } | null;
};

export type PendingGuestCart = { revision: number; lines: CartLine[] };

export function cartProductPath(line: CartLine, country: string) {
    const query = new URLSearchParams();
    line.value_ids?.forEach((value, index) => query.set(`value_${index + 1}`, String(value)));
    if (country) query.set('country', country);
    return '/products/' + encodeURIComponent(line.slug) + (query.size ? '?' + query.toString() : '');
}
