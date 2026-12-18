import type { CustomerFieldSettings } from '../types/customer-fields';

type Values = Record<string, string | undefined>;

const line = (...parts: (string | undefined)[]) => parts.filter(Boolean).join(' ');

function place(values: Values, scope: 'shipping' | 'billing') {
    const value = (name: string) => values[`${scope}_${name}`];
    return [
        line(value('street'), value('number'), value('extra')),
        line(value('postal'), value('city'), value('region'), value('country')),
    ];
}

export function addressLines(values: Values) {
    return [
        line(values.recipient_first_name, values.recipient_last_name),
        values.shipping_company,
        ...place(values, 'shipping'),
        values.phone,
    ].filter((entry): entry is string => Boolean(entry));
}

export function billingLines(values: Values) {
    return [
        values.billing_company || line(values.billing_first_name, values.billing_last_name),
        ...place(values, 'billing'),
        values.vat_id,
        values.tax_id,
    ].filter((entry): entry is string => Boolean(entry));
}

// The recipient's phone reads better next to the name than before it.
export function recipientFirst<T extends Pick<CustomerFieldSettings, 'fields'>>(settings: T): T {
    const names = settings.fields.filter((field) => field.name.startsWith('recipient_'));
    return { ...settings, fields: [...names, ...settings.fields.filter((field) => !names.includes(field))] };
}
