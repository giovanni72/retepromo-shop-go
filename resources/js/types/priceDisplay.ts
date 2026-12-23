import { interfaceText as t } from '../composables/interfaceText.ts';
export const priceDisplayOptions = [
    {
        value: 'inclusive',
        get label() {
            return t('IVA inclusa', 'Including VAT');
        },
    },
    {
        value: 'exclusive',
        get label() {
            return t('Prezzo + IVA', 'Price + VAT');
        },
    },
    {
        value: 'both',
        get label() {
            return t('Entrambi (netto e lordo)', 'Both (net and gross)');
        },
    },
];

export type PricePart = { amount: string; tax: string };

export function displayPrice(
    mode: string,
    english: boolean,
    net: string,
    gross: string,
    labels?: { included: string; excluded: string },
): PricePart[] {
    const excluded = { amount: net, tax: labels?.excluded ?? (english ? '+ VAT' : '+ IVA') };
    const included = { amount: gross, tax: labels?.included ?? (english ? 'incl. VAT' : 'IVA inclusa') };
    if (mode === 'exclusive') return [excluded];
    if (mode === 'both') return [excluded, included];
    return [included];
}
