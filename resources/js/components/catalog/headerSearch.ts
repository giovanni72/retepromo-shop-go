export type SuggestionResult = { term: string; found: boolean };

export function headerSearchMode(term: string, suggestions?: SuggestionResult) {
    if (!term) return 'direct';
    // A phrase can also be an exact model or SKU with spaces.
    if (/\s/u.test(term)) return 'probe';
    if (!/^[\p{L}\p{M}]+(?:[-’'][\p{L}\p{M}]+)*$/u.test(term)) return 'direct';
    if (suggestions?.term !== term) return 'probe';
    return suggestions.found ? 'direct' : 'interpret';
}

export function recentQueries(value: unknown, term = '') {
    const saved: unknown[] = Array.isArray(value) ? value : [];
    const recent: string[] = [];
    for (const raw of [term, ...saved]) {
        if (typeof raw !== 'string') continue;
        const text = raw.trim().replace(/\s+/gu, ' ');
        if (!/^[\p{L}\p{N}][\p{L}\p{N} &'’-]{1,63}$/u.test(text) || (text.match(/\p{N}/gu)?.length ?? 0) > 5) continue;
        if (!recent.some((q) => q.toLowerCase() === text.toLowerCase())) recent.push(text);
        if (recent.length === 5) break;
    }
    return recent;
}

export function searchHighlights(text: string, query: string) {
    const words = query.match(/[\p{L}\p{N}]{2,}/gu)?.sort((a, b) => b.length - a.length);
    if (!words?.length) return [text];
    return text.split(new RegExp('(' + words.join('|') + ')', 'giu'));
}
