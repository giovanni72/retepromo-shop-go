import { usePage } from '@inertiajs/vue3';
import registry from '../../translations/locales/registry.json';
import { computed } from 'vue';
import { translator, type Dictionary } from './translator';

export function adminDirection() {
    const page = usePage();
    return computed(() => page.props.languageRTL);
}
export function useAdminLanguage<A extends Dictionary = Record<never, never>>(area?: A) {
    const page = usePage();
    const locale = computed(() => page.props.adminLocale ?? 'it');
    const { text, choice } = translator(
        () => locale.value,
        area,
        () => page.props.phrases?.admin,
        () => page.props.languageFallback,
    );
    return {
        locale,
        t: text,
        choice,
        languages: computed(() =>
            Object.entries({ ...registry, ...page.props.adminLanguages }).map(([value, label]) => ({ value, label })),
        ),
    };
}
