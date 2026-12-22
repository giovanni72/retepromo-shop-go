import { useRegionalFormat } from './regionalFormat';
import { usePage } from '@inertiajs/vue3';

import { formatRegionalDate } from '../types/regionalDate';
export { formatRegionalDate, type RegionalDateOptions } from '../types/regionalDate';
const fallback = { time_zone: 'Europe/Rome', date_format: 'dmy' };
export function useRegionalDate() {
    const page = usePage();
    const { locale } = useRegionalFormat();
    return (value: string, withTime = true) =>
        formatRegionalDate(value, page.props.storeRegional ?? fallback, withTime, locale.value);
}
