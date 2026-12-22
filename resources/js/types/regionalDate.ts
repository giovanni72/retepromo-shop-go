export type RegionalDateOptions = { time_zone: string; date_format: string };
const formatters = new Map<string, Intl.DateTimeFormat>();

function formatter(timeZone: string, withTime: boolean, locale: string) {
    const key = `${timeZone}:${withTime}:${locale}`;
    const stored = formatters.get(key);
    if (stored) return stored;
    const value = new Intl.DateTimeFormat(locale, {
        calendar: 'gregory',
        timeZone,
        year: 'numeric',
        month: '2-digit',
        day: '2-digit',
        ...(withTime ? { hourCycle: 'h23', hour: '2-digit', minute: '2-digit', second: '2-digit' } : {}),
    });
    formatters.set(key, value);
    return value;
}

export function formatRegionalDate(value: string, options: RegionalDateOptions, withTime = true, locale = 'it-IT') {
    const instant = new Date(value);
    if (Number.isNaN(instant.getTime())) return '—';
    let parts: Intl.DateTimeFormatPart[];
    let suffix = '';
    try {
        parts = formatter(options.time_zone, withTime, locale).formatToParts(instant);
    } catch (error) {
        if (!(error instanceof RangeError)) throw error;
        parts = formatter('UTC', withTime, locale).formatToParts(instant);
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
