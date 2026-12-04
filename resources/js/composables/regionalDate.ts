import { usePage } from '@inertiajs/vue3';

export type RegionalDateOptions = { time_zone: string; date_format: string };
const fallback = { time_zone: 'Europe/Rome', date_format: 'dmy' };
const formatters = new Map<string, Intl.DateTimeFormat>();

function formatter(timeZone: string, withTime: boolean) {
    const key = `${timeZone}:${withTime}`;
    const stored = formatters.get(key);
    if (stored) return stored;
    const value = new Intl.DateTimeFormat('it-IT', {
        timeZone,
        year: 'numeric',
        month: '2-digit',
        day: '2-digit',
        ...(withTime ? { hourCycle: 'h23', hour: '2-digit', minute: '2-digit', second: '2-digit' } : {}),
    });
    formatters.set(key, value);
    return value;
}

export function formatRegionalDate(value: string, options: RegionalDateOptions, withTime = true) {
    const instant = new Date(value);
    if (Number.isNaN(instant.getTime())) return '—';
    let parts: Intl.DateTimeFormatPart[];
    let suffix = '';
    try {
        parts = formatter(options.time_zone, withTime).formatToParts(instant);
    } catch (error) {
        if (!(error instanceof RangeError)) throw error;
        parts = formatter('UTC', withTime).formatToParts(instant);
        suffix = ' UTC';
    }
    const { day, month, year, hour, minute, second } = Object.fromEntries(
        parts.map(({ type, value }) => [type, value]),
    );
    const date =
        options.date_format === 'ymd'
            ? `${year}-${month}-${day}`
            : options.date_format === 'mdy'
              ? `${month}/${day}/${year}`
              : `${day}/${month}/${year}`;
    return withTime ? `${date} ${hour}:${minute}:${second}${suffix}` : date + suffix;
}

export function useRegionalDate() {
    const page = usePage();
    return (value: string, withTime = true) =>
        formatRegionalDate(value, page.props.storeRegional ?? fallback, withTime);
}
