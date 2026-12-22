import { usePage } from '@inertiajs/vue3';
import { computed } from 'vue';
import { formatLocale, minorMoney } from '../types/catalog';

export function useRegionalFormat() {
    const page = usePage();
    const locale = computed(() =>
        formatLocale(page.props.adminLocale ?? page.props.storeLocale, page.props.languageFallback),
    );
    const zone = computed(() => page.props.storeRegional?.time_zone ?? 'Europe/Rome');
    const money = (value: string | number | bigint, currency = 'EUR') =>
        minorMoney(String(value), currency, locale.value);
    return { locale, zone, money };
}
