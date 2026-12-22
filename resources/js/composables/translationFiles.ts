export type TranslationRow = { key: string; value: string };
const columns = ['locale', 'area', 'key', 'value'];
const unsafe = /^(?:\s*[=+@-]|['\t\r\n])/;
function cell(s: string) {
    return '"' + (unsafe.test(s) ? "'" : '') + s.replaceAll('"', '""') + '"';
}
export function serialize(locale: string, area: string, rows: TranslationRow[], csv: boolean) {
    if (!csv) return JSON.stringify({ locale, area, rows }, null, 2);
    return [columns, ...rows.map(({ key, value }) => [locale, area, key, value])]
        .map((row) => row.map(cell).join(','))
        .join('\r\n');
}
function readCSV(s: string) {
    const rows: string[][] = [];
    let row: string[] = [],
        field = '',
        quoted = false,
        closed = false;
    for (let i = 0; i <= s.length; i++) {
        const c = s[i];
        if (quoted) {
            if (c === undefined) throw Error('CSV');
            if (c !== '"') field += c;
            else if (s[i + 1] === '"') {
                field += '"';
                i++;
            } else {
                quoted = false;
                closed = true;
            }
        } else if (c === ',' || c === '\n' || c === undefined) {
            row.push(field[0] === "'" && unsafe.test(field.slice(1)) ? field.slice(1) : field);
            closed = false;
            field = '';
            if (c !== ',') {
                if (row.length > 1 || row[0]) rows.push(row);
                row = [];
            }
        } else if (closed) throw Error('CSV');
        else if (c === '"' && !field) quoted = true;
        else field += c;
    }
    if (JSON.stringify(rows.shift()) !== JSON.stringify(columns)) throw Error('CSV');
    return rows;
}
export function parseFile(source: string, locale: string, area: string, keys: string[]): TranslationRow[] {
    const text = source.replace(/^\uFEFF/, '').replaceAll('\r\n', '\n');
    let rows: TranslationRow[];
    if (text.trimStart().startsWith('{')) {
        const parsed = JSON.parse(text);
        if (parsed.locale !== locale || parsed.area !== area || !Array.isArray(parsed.rows)) throw Error('JSON');
        rows = parsed.rows;
    } else {
        rows = readCSV(text).map((row) => {
            if (row.length !== 4 || row[0] !== locale || row[1] !== area) throw Error('CSV');
            return { key: row[2]!, value: row[3]! };
        });
    }
    const available = new Set(keys);
    for (const row of rows) {
        if (!available.delete(row.key) || typeof row.value !== 'string') throw Error('key');
    }
    if (!rows.length) throw Error('empty');
    return rows;
}

export function mergeRows(
    rows: TranslationRow[],
    catalog: Record<string, { legacy?: string }>,
    draft: Record<string, string>,
    published: Record<string, string>,
    standard: (key: string) => string,
    protect: boolean,
) {
    const values = new Map(rows.map((row) => [row.key, row.value]));
    const result = { ...draft };
    let skipped = 0;
    for (const [key, entry] of Object.entries(catalog)) {
        const value = values.get(key) ?? values.get(entry.legacy ?? '');
        if (value === undefined) continue;
        if (protect && (published[key] || Object.hasOwn(draft, key))) {
            skipped++;
            continue;
        }
        result[key] = value === standard(key) ? '' : value;
    }
    return { result, skipped };
}
