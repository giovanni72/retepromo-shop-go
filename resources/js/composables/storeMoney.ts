import { usePage } from '@inertiajs/vue3';
import { computed } from 'vue';

import { minorMoney } from '../types/catalog';

export function useStoreMoney() {
    const page = usePage<{ storeCurrency?: string }>();
    const currency = computed(() => page.props.storeCurrency ?? 'EUR');
    return {
        currency,
        money: (value: string | number) =>
            minorMoney(value, currency.value, page.props.storeLocale === 'en' ? 'en-GB' : 'it-IT'),
    };
}
