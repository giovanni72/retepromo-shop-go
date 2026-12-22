import { usePage } from '@inertiajs/vue3';
import { computed } from 'vue';
import { translator, type Dictionary } from './translator';

import registry from '../../translations/locales/registry.json';
export type StoreLocale = string;
export function useRegistry() {
    const page = usePage();
    const languageNames: Record<string, string> = { ...registry, ...page.props.languageNames };
    return { languageNames, codes: Object.keys(languageNames) };
}
export type StoreLanguages = {
    primary: StoreLocale;
    italian: boolean;
    english: boolean;
    revision: number;
    order?: string;
};

export function ordered(l: StoreLanguages) {
    const order = (l.order ?? '').split(',');
    return [...new Set([...order, 'it', 'en'])].filter(
        (c): c is StoreLocale =>
            /^[a-z]{2}(-[a-z]{2})?$/.test(c) && (c === 'it' ? l.italian : c === 'en' ? l.english : true),
    );
}
const prefix = new RegExp('^/(' + Object.keys(registry).join('|') + '|l/[a-z]{2}(?:-[a-z]{2})?)(?=/|[?#]|$)');
export function withoutLanguage(path: string) {
    const local = path.replace(prefix, '');
    return local.startsWith('/') ? local : '/' + local;
}

export function useStoreLanguage<A extends Dictionary = Record<never, never>>(area?: A) {
    const page = usePage();
    const locale = computed(() => page.props.storeLocale ?? 'it');
    const policy = computed<StoreLanguages>(
        () => page.props.storeLanguages ?? { primary: 'it', italian: true, english: true, revision: 0 },
    );
    const primary = computed(() => policy.value.primary);
    const enabled = computed(() => ordered(policy.value));
    const { text, choice } = translator(
        () => locale.value,
        area,
        () => page.props.phrases?.shop,
        () => page.props.languageFallback,
    );
    const path = (value: string, language = locale.value) => {
        const local = withoutLanguage(value);
        const code = enabled.value.includes(language) ? language : primary.value;
        if (code === primary.value) return local;
        return (Object.hasOwn(registry, code) ? '/' : '/l/') + code + local.replace(/^\/(?=[?#]|$)/, '');
    };
    const bannerPath = (href: string) => {
        const base = withoutLanguage(href).split(/[?#]/, 1)[0]!;
        return href.startsWith('/') &&
            /^(\/|\/(products|catalog|brands|cart|checkout|promotions|register|login|account)|\/(products|catalog|brands|pages)\/[^/]+)$/.test(
                base,
            )
            ? path(href)
            : href;
    };
    return { locale, primary, enabled, text, choice, path, bannerPath };
}
