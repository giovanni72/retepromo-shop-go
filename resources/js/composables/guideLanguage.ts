import { usePage } from '@inertiajs/vue3';
import { guides } from './guideCatalog';

export function useGuideLanguage() {
    const page = usePage();
    function localize<T>(source: T): T {
        const code = page.props.adminLocale ?? 'it';
        const lines = guides[code] ?? (page.props.languageFallback === 'en' ? guides.en : undefined);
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
