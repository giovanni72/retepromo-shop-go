import { usePage } from '@inertiajs/vue3';
import { computed } from 'vue';

import { displayPrice } from '../types/priceDisplay';
import { useRegionalFormat } from './regionalFormat';
import { useInterfaceLanguage } from './interfaceLanguage';
import shop from '../../translations/ui/shop.json';

export function useStoreMoney() {
    const { money: formatMoney } = useRegionalFormat();
    const tr = useInterfaceLanguage(shop, 'shop');
    const page = usePage<{ storeCurrency?: string; priceDisplay?: string }>();
    const currency = computed(() => page.props.storeCurrency ?? 'EUR');
    const priceParts = (net: string | number | bigint, gross: string | number | bigint, code = currency.value) => {
        const english = (page.props.adminLocale ?? page.props.storeLocale) === 'en';
        const format = (value: string | number | bigint) => formatMoney(value, code);
        return displayPrice(page.props.priceDisplay ?? 'inclusive', english, format(net), format(gross), {
            included: tr('incl. VAT'),
            excluded: tr('+ VAT'),
        });
    };
    return {
        priceParts,
        currency,
        money: (value: string | number) => formatMoney(value, currency.value),
    };
}
