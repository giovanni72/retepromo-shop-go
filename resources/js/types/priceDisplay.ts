export const priceDisplayOptions = [
    { value: 'inclusive', label: 'IVA inclusa' },
    { value: 'exclusive', label: 'Prezzo + IVA' },
    { value: 'both', label: 'Entrambi (netto e lordo)' },
];

export function displayPrice(mode: string, english: boolean, net: string, gross: string) {
    const excluded = net + (english ? ' + VAT' : ' + IVA');
    const included = gross + (english ? ' incl. VAT' : ' IVA inclusa');
    if (mode === 'exclusive') return excluded;
    if (mode === 'both') return excluded + ' (' + included + ')';
    return included;
}
