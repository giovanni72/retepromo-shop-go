import { usePage } from '@inertiajs/vue3';
import { computed } from 'vue';

import { displayPrice } from '../types/priceDisplay';
import { minorMoney } from '../types/catalog';

export function useStoreMoney() {
    const page = usePage<{ storeCurrency?: string; priceDisplay?: string }>();
    const currency = computed(() => page.props.storeCurrency ?? 'EUR');
    const priceParts = (net: string | number | bigint, gross: string | number | bigint, code = currency.value) => {
        const english = page.props.storeLocale === 'en';
        const format = (value: string | number | bigint) =>
            minorMoney(String(value), code, english ? 'en-GB' : 'it-IT');
        return displayPrice(page.props.priceDisplay ?? 'inclusive', english, format(net), format(gross));
    };
    return {
        priceParts,
        currency,
        money: (value: string | number) =>
            minorMoney(value, currency.value, page.props.storeLocale === 'en' ? 'en-GB' : 'it-IT'),
    };
}
