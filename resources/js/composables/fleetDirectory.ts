import { interfaceText as t } from './interfaceText.ts';
import { onMounted, onUnmounted, ref, watch, type Ref } from 'vue';
import type { Contract } from './shopProvisioning';
import { jsonRequest } from '../types/requests';

export type FleetRow = {
    createdAt: string;
    deliveredAt?: string;
    url?: string;
    stripeConfigured?: boolean;
    stripeUnavailable?: boolean;
    stripePackageBlocked?: boolean;
    paypalConfigured?: boolean;
    paypalUnavailable?: boolean;
    paypalPackageBlocked?: boolean;
    domain: string;
    node: string;
    name: string;
    email: string;
    generation: number;
    overLimit?: boolean;
    planAnomaly?: string;
    reference: string;
    release: string;
    status: string;
    ssrMode?: string;
    rendering?: { state: string; meanMS: number; fallbacks: number };
    storefront: string;
    modules: string[] | null;
    contract: Contract;
    revision: number;
    commercial: string;
    space: { used: number; limit: number } | null;
    load?: {
        at: string;
        end: string;
        requests: number;
        rejected: number;
        p95: number;
        orders: number;
        imports: number;
        database: number;
        connections: number;
        jobs: number;
        failed: number;
    } | null;
    backup: string | null;
    seen: string;
    stale: boolean;
    moving: boolean;
};

export function useFleetDirectory(enabled: Ref<boolean>, nodes: Ref<unknown>) {
    const rows = ref<FleetRow[]>([]);
    const error = ref('');
    const busy = ref(false);
    let request: AbortController | undefined;
    async function load() {
        if (!enabled.value) return;
        request?.abort();
        const controller = new AbortController();
        request = controller;
        busy.value = true;
        try {
            const result = await jsonRequest<FleetRow[]>('/admin/shops/directory', 'get', undefined, controller.signal);
            if (!controller.signal.aborted) {
                rows.value = result;
                error.value = '';
            }
        } catch {
            if (!controller.signal.aborted)
                error.value = t(
                    'Inventario della rete non aggiornato. Verifica la connessione.',
                    'Network inventory not updated. Check the connection.',
                );
        } finally {
            if (!controller.signal.aborted) busy.value = false;
        }
    }
    watch(nodes, load);
    onMounted(load);
    onUnmounted(() => request?.abort());
    return { rows, error, busy, load };
}
