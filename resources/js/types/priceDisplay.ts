export const priceDisplayOptions = [
    { value: 'inclusive', label: 'IVA inclusa' },
    { value: 'exclusive', label: 'Prezzo + IVA' },
    { value: 'both', label: 'Entrambi (netto e lordo)' },
];

export type PricePart = { amount: string; tax: string };

export function displayPrice(mode: string, english: boolean, net: string, gross: string): PricePart[] {
    const excluded = { amount: net, tax: english ? '+ VAT' : '+ IVA' };
    const included = { amount: gross, tax: english ? 'incl. VAT' : 'IVA inclusa' };
    if (mode === 'exclusive') return [excluded];
    if (mode === 'both') return [excluded, included];
    return [included];
}
