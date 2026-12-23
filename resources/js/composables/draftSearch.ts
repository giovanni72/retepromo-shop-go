import { interfaceText as t } from './interfaceText.ts';
import { ref } from 'vue';
export type Line = {
    configuration_id?: string;
    prints?: { position: string; technique: string; format?: string; filename?: string }[];
    product_id: number;
    variant_id: number;
    name: string;
    code: string;
    quantity: number | null;
    price: string;
};
export type LineLook = { product_id: number; variant_id: number; image: string; variant: string };
export type Item = Omit<Line, 'quantity' | 'price'> &
    LineLook & { minimum_quantity: number; packs: number; price_cents: number };
export type Customer = { id: number; first_name: string; last_name: string; email: string };
type SearchResult = Item | Customer;
export async function lookup<T>(path: string): Promise<T> {
    const response = await fetch(path, { headers: { Accept: 'application/json' } });
    if (!response.ok) throw new Error(t('Richiesta non riuscita.', 'Request failed.'));
    return response.json();
}
export function useDraftSearch(props: {
    itemSearch?: string;
    customerSearch?: string;
    itemsFound?: Item[];
    customersFound?: Customer[];
}) {
    const searches = ref({ items: props.itemSearch ?? '', customers: props.customerSearch ?? '' });
    const searchResults = ref({ items: props.itemsFound ?? [], customers: props.customersFound ?? [] });
    const searchDone = ref({ items: !!props.itemsFound, customers: !!props.customersFound });
    const loading = ref({ items: false, customers: false });
    const lookupError = ref('');
    async function search(kind: 'items' | 'customers') {
        const term = searches.value[kind].trim();
        if (term.length < 2 || loading.value[kind]) return;
        lookupError.value = '';
        loading.value[kind] = true;
        try {
            const found = await lookup<SearchResult[]>(
                '/admin/orders/drafts/' + kind + '?' + new URLSearchParams({ q: term }),
            );
            if (kind === 'items') searchResults.value.items = found as Item[];
            else searchResults.value.customers = found as Customer[];
            searchDone.value[kind] = true;
        } catch {
            lookupError.value = t('La ricerca non è disponibile. Riprova.', 'Search is unavailable. Try again.');
        } finally {
            loading.value[kind] = false;
        }
    }
    return { searches, searchResults, searchDone, loading, lookupError, search };
}
