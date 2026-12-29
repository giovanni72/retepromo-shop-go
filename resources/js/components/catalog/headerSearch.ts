export type SuggestionResult = { term: string; found: boolean };

export function headerSearchMode(term: string, suggestions?: SuggestionResult) {
    if (!term) return 'direct';
    // A phrase can also be an exact model or SKU with spaces.
    if (/\s/u.test(term)) return 'probe';
    if (!/^[\p{L}\p{M}]+(?:[-’'][\p{L}\p{M}]+)*$/u.test(term)) return 'direct';
    if (suggestions?.term !== term) return 'probe';
    return suggestions.found ? 'direct' : 'interpret';
}
