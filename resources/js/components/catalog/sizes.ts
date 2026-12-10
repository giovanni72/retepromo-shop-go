import type { OptionValue } from '../../types/catalog';

const ladder = ['XXXS', 'XXS', 'XS', 'S', 'M', 'L', 'XL', 'XXL', '3XL', '4XL', '5XL', '6XL'];
const aliases: Record<string, string> = { '3XS': 'XXXS', '2XS': 'XXS', '2XL': 'XXL', XXXL: '3XL' };

// Supplier sizes rarely carry a sort order, and alphabetical order puts 3XL before S.
export function sizeRank(name = '') {
    const key = name.trim().toUpperCase();
    const index = ladder.indexOf(aliases[key] ?? key);
    return index < 0 ? Number.MAX_SAFE_INTEGER : index;
}

export function compareValues(left: OptionValue | undefined, right: OptionValue | undefined, locale: string) {
    return (
        (left?.sort_order ?? 0) - (right?.sort_order ?? 0) ||
        sizeRank(left?.name) - sizeRank(right?.name) ||
        (left?.name ?? '').localeCompare(right?.name ?? '', locale, { numeric: true })
    );
}
