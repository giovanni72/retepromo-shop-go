import { ref, onUnmounted } from 'vue';
import { jsonRequest } from '../types/requests';
import type { Subscription } from '../types/subscription';
export type Contract = {
    subscription?: Subscription;
    pending?: { id: string; next: Contract };

    customer: string;
    code: string;
    contact: string;
    plan: string;
    starts: string;
    ends: string;
    version: number;
    quotaMiB: number;
    included: string[] | null;
    trial: boolean;
};
export type ContractStore = Pick<
    Store,
    | 'createdAt'
    | 'deliveredAt'
    | 'domain'
    | 'reference'
    | 'nodeId'
    | 'generation'
    | 'contract'
    | 'modules'
    | 'revision'
    | 'commercial'
    | 'stripeConfigured'
    | 'stripeUnavailable'
    | 'stripePackageBlocked'
    | 'paypalConfigured'
    | 'paypalUnavailable'
    | 'paypalPackageBlocked'
>;
export type Store = {
    nodeId: string;
    generation: number;
    overLimit?: boolean;
    planAnomaly?: string;
    contract: Contract;
    commercial: string;
    createdAt: string;
    deliveredAt?: string;
    ssrMode?: string;
    rendering?: { state: string; meanMS: number; fallbacks: number };
    storefront: '' | 'maintenance' | 'suspended';
    healthAt?: string;
    smtpReady: boolean;
    revision: number;
    stripeConfigured: boolean;
    paypalConfigured?: boolean;
    paypalUnavailable?: boolean;
    paypalPackageBlocked?: boolean;
    stripeUnavailable?: boolean;
    stripePackageBlocked?: boolean;
    reference: string;
    removal?: string;
    status: 'setup' | 'assisted' | 'active' | 'unavailable';
    domain: string;
    url: string;
    name: string;
    email: string;
    modules: string[];
    database: {
        checkedAt: string;
        applied: number;
        added: number;
        failure?: string;
        next?: string;
        backup?: string;
    };
};
export const creationLabels = {
    queued: 'In coda',
    running: 'Creazione in corso',
    failed: 'Creazione non riuscita',
    interrupted: 'Creazione interrotta. Verifica le risorse prima di riprovare.',
};
type Provision = {
    state: keyof typeof creationLabels | 'completed';
    store?: Store;
    invitation?: string;
    code?: string;
    initialPassword?: string;
};
export function useShopProvisioning() {
    const progress = ref('');
    const abort = new AbortController();
    onUnmounted(() => abort.abort());
    async function waitForStore(token: string) {
        while (!abort.signal.aborted) {
            const res = await jsonRequest<Provision>('/admin/shops/progress', 'post', { token }, abort.signal);
            if (res.state === 'completed') {
                if (!res.store || !(res.code || res.initialPassword || res.invitation))
                    throw new Error('Negozio creato. Aggiorna l’elenco per recuperare l’accesso.');
                return { ...res, store: res.store, code: res.initialPassword || res.code || '' };
            }
            if (res.state === 'failed' || res.state === 'interrupted') throw new Error(creationLabels[res.state]);
            progress.value = creationLabels[res.state];
            await new Promise((resolve) => setTimeout(resolve, 1500));
        }
        throw new Error('Verifica interrotta.');
    }
    return { progress, waitForStore };
}
