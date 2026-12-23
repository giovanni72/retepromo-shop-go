import pairs from '../../translations/locales/pairs.json' with { type: 'json' };
const bilingual: Record<string, string> = pairs;
import common from '../../translations/common.json' with { type: 'json' };

import type { StoreLocale } from './storeLanguage';
import { phrase as builtin } from './bundledPhrases.ts';
type Locale = 'it' | 'en';
type Phrase = string | (Record<Locale, string> & { id?: string });
import plurals from '../../translations/locales/plurals.json' with { type: 'json' };
const rules: Record<string, Record<string, Record<string, string>>> = plurals;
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
    fallbackLanguage?: () => string | undefined,
) {
    const base = () => (locale() === 'en' || fallbackLanguage?.() === 'en' ? 'en' : 'it');
    const shared: Dictionary = common;
    function line(key: string) {
        if (area && Object.hasOwn(area, key)) return area[key];
        return Object.hasOwn(shared, key) ? shared[key] : undefined;
    }

    function text(italian: string, english: string, values?: Parameters): string;
    function text(key: Keys<A, Phrase> | Keys<typeof common, string>, values?: Parameters): string;
    function text(key: string, values: Parameters | string = {}, parameters: Parameters = {}): string {
        if (typeof values === 'string') {
            if (bilingual[values] === key) {
                const translated = overrides?.()?.[values] ?? builtin(locale(), values);
                if (typeof translated === 'string') return interpolate(translated, parameters);
            }
            return interpolate(base() === 'en' ? values : key, parameters);
        }
        const entry = line(key);
        const id = typeof entry === 'object' && 'id' in entry && entry.id ? entry.id : key;
        const custom = overrides?.()?.[id] ?? builtin(locale(), id);
        if (typeof custom === 'string') return interpolate(custom, values);
        if (typeof entry === 'object') {
            const phrase = entry[base()];
            if (typeof phrase === 'string') return interpolate(phrase, values);
        }
        return interpolate(base() === 'it' && typeof entry === 'string' ? entry : key, values);
    }

    function choice(key: Keys<A, Plural> | Keys<typeof common, Plural>, count: number, values: Parameters = {}) {
        const entry = line(key);
        const local = rules[locale()]?.[key];
        const fallback = typeof entry === 'object' ? entry[base()] : undefined;
        const forms: Record<string, string> | undefined =
            local ?? (typeof fallback === 'object' ? fallback : undefined);
        const custom = overrides?.();
        const category = new Intl.PluralRules(locale()).select(count);
        const selected = custom?.[key + ' [' + category + ']'];
        const legacy = key === ':count products' ? custom?.[count === 1 ? 'product' : 'products'] : undefined;
        const fallbackCategory = local ? category : new Intl.PluralRules(base()).select(count);
        const template =
            selected ??
            (category !== 'one' ? custom?.[key + ' [other]'] : undefined) ??
            (legacy ? ':count ' + legacy : undefined) ??
            forms?.[fallbackCategory] ??
            forms?.other ??
            key;
        return interpolate(template, { ...values, count });
    }
    return { text, choice };
}
