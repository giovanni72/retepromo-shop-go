export type Space = { used: number; limit: number };

export function spaceSummary({ used, limit }: Space) {
    if (!limit) return { available: null, percent: null, state: 'unlimited' } as const;
    const available = Math.max(0, limit - used);
    const percent = Math.min(100, Math.floor((used * 100) / limit));
    const state = used > limit ? 'over' : used === limit ? 'full' : percent >= 90 ? 'warning' : 'normal';
    return { available, percent, state } as const;
}

const units = ['B', 'KiB', 'MiB', 'GiB', 'TiB'];
export function mediaSize(bytes: number, locale = 'it-IT') {
    const format = new Intl.NumberFormat(locale, { maximumFractionDigits: 2 });
    let index = 0;
    while (bytes >= 1024 && index < units.length - 1) {
        bytes /= 1024;
        index++;
    }
    return format.format(bytes) + ' ' + units[index];
}
