import { usePage } from '@inertiajs/vue3';
import { computed } from 'vue';
import { translator, type Dictionary } from './translator';

export function useAdminLanguage<A extends Dictionary = Record<never, never>>(area?: A) {
    const page = usePage();
    const locale = computed(() => page.props.adminLocale ?? 'it');
    const { text, choice } = translator(
        () => locale.value,
        area,
        () => page.props.phrases?.admin,
    );
    return { locale, t: text, choice };
}
