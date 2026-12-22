import { usePage } from '@inertiajs/vue3';
import translations from './guides.json';

export function useGuideLanguage() {
    const page = usePage();
    const dictionaries: Record<string, Record<string, string>> = translations;
    function localize<T>(source: T): T {
        const code = page.props.adminLocale ?? 'it';
        const lines = dictionaries[code] ?? (page.props.languageFallback === 'en' ? dictionaries.en : undefined);
        if (!lines) return source;
        function visit(value: unknown): unknown {
            if (typeof value === 'string') return Object.hasOwn(lines!, value) ? lines![value] : value;
            if (Array.isArray(value)) return value.map(visit);
            if (value && typeof value === 'object')
                return Object.fromEntries(
                    Object.entries(value).map(([k, v]) => [
                        k,
                        ['id', 'key', 'href', 'action'].includes(k) ? v : visit(v),
                    ]),
                );
            return value;
        }
        return visit(source) as T;
    }
    return localize;
}
