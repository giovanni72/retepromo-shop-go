import { inject } from 'vue';
type Guard = { headers: Record<string, string>; check: () => Promise<boolean>; expired: () => void };
export function useVersion() {
    const version = inject<Guard>('shop.module.version');
    if (!version) throw Error('Missing module version');
    return version;
}
