import common from '../../translations/common.json' with { type: 'json' };

import type { StoreLocale } from './storeLanguage';
import fr from '../../translations/locales/fr.json' with { type: 'json' };
import de from '../../translations/locales/de.json' with { type: 'json' };
import es from '../../translations/locales/es.json' with { type: 'json' };
const extra: Partial<Record<StoreLocale, Record<string, string>>> = { fr, de, es };
type Locale = 'it' | 'en';
type Phrase = string | Record<Locale, string>;
type Plural = Record<Locale, { one: string; other: string }>;
export type Dictionary = Readonly<Record<string, Phrase | Plural>>;
type Keys<T, Value> = { [K in keyof T]: T[K] extends Value ? K : never }[keyof T] & string;
type Parameters = Readonly<Record<string, string | number>>;

function interpolate(template: string, values: Parameters) {
    return template.replace(/:([a-zA-Z_][a-zA-Z_0-9]*)/g, (token: string, key: string) =>
        Object.hasOwn(values, key) ? String(values[key]) : token,
    );
}

export function translator<A extends Dictionary>(
    locale: () => StoreLocale,
    area?: A,
    overrides?: () => Record<string, string> | null | undefined,
) {
    const base = () => (locale() === 'en' ? 'en' : 'it');
    const shared: Dictionary = common;
    function line(key: string) {
        if (area && Object.hasOwn(area, key)) return area[key];
        return Object.hasOwn(shared, key) ? shared[key] : undefined;
    }

    function text(italian: string, english: string): string;
    function text(key: Keys<A, Phrase> | Keys<typeof common, string>, values?: Parameters): string;
    function text(key: string, values: Parameters | string = {}): string {
        if (typeof values === 'string') return locale() === 'en' ? values : key;
        const custom = overrides?.()?.[key] ?? extra[locale()]?.[key];
        if (typeof custom === 'string') return interpolate(custom, values);
        const entry = line(key);
        if (typeof entry === 'object') {
            const phrase = entry[base()];
            if (typeof phrase === 'string') return interpolate(phrase, values);
        }
        return interpolate(base() === 'it' && typeof entry === 'string' ? entry : key, values);
    }

    function choice(key: Keys<A, Plural> | Keys<typeof common, Plural>, count: number, values: Parameters = {}) {
        const custom = overrides?.()?.[key] ?? extra[locale()]?.[key];
        if (typeof custom === 'string') return interpolate(custom, values);
        const entry = line(key);
        const forms = typeof entry === 'object' && typeof entry[base()] === 'object' ? entry[base()] : undefined;
        const template = typeof forms === 'object' ? (count === 1 ? forms.one : forms.other) : key;
        return interpolate(template, { ...values, count });
    }
    return { text, choice };
}
