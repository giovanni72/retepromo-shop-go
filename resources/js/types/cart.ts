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
export type CartLine = ConfigurationLine & {
    id: number;
    name: string;
    name_en?: string;
    slug: string;
    image?: string;
    value_ids?: number[];
    minimum_quantity: number;
    maximum_quantity?: number;
    first_quantity: number;
    packs: number;
    issue: string;
    unit_cents: number;
    price_mode: 'inclusive' | 'exclusive';
};

export type CartQuote = {
    lines: CartLine[];
    country: string;
    changed_price_ids?: number[];
    totals: CartTotals;
    group_name: string;
    group_discount: string;
    group_markup: string;
    group_markup_net: string;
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

export type ConfigurationLine = {
    configuration_id?: string;
    configuration_locked?: boolean;
    personalized?: boolean;
    product_code?: string;
    product_image?: string;
    variant_values?: { axis: string; axis_en?: string; name: string; name_en?: string }[];
    prints?: CartPrint[];
    quantity: number;
    code: string;
    issue?: string;
    totals: CartTotals | null;
};

export function variantDescription(line: ConfigurationLine, locale: string) {
    return line.variant_values
        ?.map((value) => {
            const axis = locale === 'en' ? value.axis_en || value.axis : value.axis;
            const name = locale === 'en' ? value.name_en || value.name : value.name;
            return axis + ' ' + name;
        })
        .join(' · ');
}

export function averageGross(gross: string, quantity: number) {
    return String((BigInt(gross) + BigInt(Math.floor(quantity / 2))) / BigInt(quantity));
}

export function groupCartLines<T extends ConfigurationLine>(lines: T[]) {
    const groups = new Map<string, { line: T; index: number }[]>();
    lines.forEach((line, index) => {
        const key = line.configuration_id || 'single-' + index;
        const members = groups.get(key) ?? [];
        members.push({ line, index });
        groups.set(key, members);
    });
    return Array.from(groups.values(), (members) => {
        const first = members[0]!.line;
        const product = members.find(({ line }) => line.product_code)?.line ?? first;
        const quantity = members.reduce((sum, { line }) => sum + line.quantity, 0);
        const issue = members.find(({ line }) => line.issue)?.line.issue;
        const gross =
            issue || members.some(({ line }) => !line.totals)
                ? null
                : String(members.reduce((sum, { line }) => sum + BigInt(line.totals!.gross), 0n));
        const net =
            gross === null ? null : String(members.reduce((sum, { line }) => sum + BigInt(line.totals!.net), 0n));
        return {
            net,
            unitNet: net !== null && quantity > 0 ? averageGross(net, quantity) : null,
            first,
            members,
            personalized: Boolean(first.personalized || first.prints?.length),
            quantity,
            issue,
            gross,
            code: product.product_code || first.code,
            image: product.product_image,
            unit: gross !== null && quantity > 0 ? averageGross(gross, quantity) : null,
        };
    });
}
