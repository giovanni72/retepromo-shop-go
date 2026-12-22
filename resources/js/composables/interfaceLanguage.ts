import { usePage } from '@inertiajs/vue3';
import { translator, type Dictionary } from './translator';

export function useInterfaceLanguage<A extends Dictionary>(messages: A) {
    const page = usePage();
    return translator(() => page.props.adminLocale ?? page.props.storeLocale ?? 'it', messages).text;
}
