type Lines = Record<string, string>;
const shared = import.meta.glob<Lines>('../../translations/locales/{fr,de,es}.json', {
    query: '?scope=shared',
    import: 'default',
});
const admin = import.meta.glob<Lines>('../../translations/locales/{fr,de,es}.json', {
    query: '?scope=admin',
    import: 'default',
});

// The only cached data are built-in strings. Never store a current locale or a tenant override here.
const commonLines = new Map<string, Lines>();
const adminLines = new Map<string, Lines>();
export async function preparePhrases(code: string, panel: boolean) {
    const path = `../../translations/locales/${code}.json`;
    const load = shared[path];
    if (!load) return;
    await Promise.all([
        !commonLines.has(code) && load().then((lines) => commonLines.set(code, lines)),
        panel && !adminLines.has(code) && admin[path]().then((lines) => adminLines.set(code, lines)),
    ]);
}

export function phrase(code: string, key: string) {
    return commonLines.get(code)?.[key] ?? adminLines.get(code)?.[key];
}
