export type Rate = { tier_id: number; unit: string; setup: string };
function cents(value: string, allowZero = false) {
    const text = value.trim().replace(',', '.');
    if (!/^\d{1,6}(\.\d{1,2})?$/.test(text))
        throw Error('Usa importi senza separatore delle migliaia, con al massimo due decimali.');
    const [whole, fraction = ''] = text.split('.');
    const n = Number(whole) * 100 + Number(fraction.padEnd(2, '0'));
    if (!allowZero && n === 0) throw Error('Il prezzo per pezzo deve essere positivo.');
    return n;
}
function format(n: number) {
    if (n < 1 || n > 99999999) throw Error('Il risultato deve essere compreso tra 0,01 e 999999,99.');
    return (n / 100).toFixed(2);
}
export function adjustRates(rows: Rate[], percent: string) {
    if (!/^[+-]?\d{1,4}([.,]\d{1,2})?$/.test(percent.trim()))
        throw Error('Indica una variazione percentuale con massimo due decimali.');
    const bp = Math.round(Number(percent.replace(',', '.')) * 100);
    if (bp <= -10000) throw Error('La riduzione deve essere inferiore al 100%.');
    return rows.map((row) =>
        row.unit ? { ...row, unit: format(Math.floor((cents(row.unit) * (10000 + bp) + 5000) / 10000)) } : row,
    );
}
export function pasteRates(rows: Rate[], input: string) {
    const lines = input.replace(/\r\n?/g, '\n').replace(/\n+$/, '').split('\n');
    if (lines.length > rows.length) throw Error('Ci sono più righe che scaglioni.');
    const width = lines[0].split('\t').length;
    return rows.map((row, i) => {
        if (i >= lines.length) return row;
        const cells = lines[i].split('\t');
        if (cells.length !== width || width > 2 || !cells[0].trim())
            throw Error('Incolla una o due colonne uniformi, senza intestazioni o righe vuote.');
        const setup = width === 1 ? row.setup : cells[1].trim() ? (cents(cells[1], true) / 100).toFixed(2) : '';
        return { ...row, unit: format(cents(cells[0])), setup };
    });
}
export function copySetup(rows: Rate[], value: string) {
    const setup = (cents(value, true) / 100).toFixed(2);
    return rows.map((row) => (row.unit ? { ...row, setup } : row));
}
