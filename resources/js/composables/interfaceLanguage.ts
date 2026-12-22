import { usePage } from '@inertiajs/vue3';
import { translator, type Dictionary } from './translator';

export function useInterfaceLanguage<A extends Dictionary>(messages: A, area?: string) {
    const page = usePage();
    return translator(
        () => page.props.adminLocale ?? page.props.storeLocale ?? 'it',
        messages,
        () => page.props.phrases?.[area ?? (page.props.adminLocale ? 'admin' : 'shop')],
        () => page.props.languageFallback,
    ).text;
}
