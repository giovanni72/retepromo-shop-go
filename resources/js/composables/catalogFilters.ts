import { router } from '@inertiajs/vue3';
import { computed, onScopeDispose, ref, watch } from 'vue';
import type { CatalogFilters } from '../types/catalog';

type Listing = {
    filters: CatalogFilters;
    basePath: string;
    scope: '' | 'brand' | 'category' | 'search';
    products: { per_page: number };
};

const searchDelay = 350;
const minimumLength = 3;

export function useCatalogFilters(props: Listing, path: (url: string) => string) {
    const filters = ref({ ...props.filters });
    const term = computed(() => filters.value.q.trim());
    const confirmedTerm = ref('');
    const shortTerm = computed(
        () =>
            term.value !== props.filters.q &&
            term.value !== confirmedTerm.value &&
            Array.from(term.value).length < minimumLength,
    );
    let timer: ReturnType<typeof setTimeout> | undefined;
    let active: { url: string; cancel: () => void } | undefined;

    const draft = computed(() => ({
        ...filters.value,
        q: shortTerm.value ? props.filters.q : term.value,
    }));

    function listingQuery(next = draft.value, explicitView = false) {
        const query = new URLSearchParams();
        if (props.scope !== 'search' && next.q) query.set('q', next.q);
        if (props.scope !== 'category' && next.category) query.set('category', next.category);
        if (props.scope !== 'brand' && next.brand) query.set('brand', next.brand);
        if (next.available) query.set('available', 'true');
        if (next.product && next.q === props.filters.q) query.set('product', 'true');
        if (next.words && next.q && next.q === props.filters.q) query.set('words', 'true');
        if (next.size) query.set('size', next.size);
        if (next.color) query.set('color', next.color);
        if (explicitView || next.view === 'list') query.set('view', next.view);
        return query;
    }

    function listingBase(q: string) {
        if (props.scope !== 'search' || q === props.filters.q) return path(props.basePath);
        if (!q) return path('/products');
        // Keep literal dot segments navigable, as in searchPath on the server.
        const segment = encodeURIComponent(q) + (['.', '..'].includes(q) ? '%20' : '');
        return path('/search/' + segment);
    }

    function listingUrl(changes: Partial<CatalogFilters> = {}) {
        const next = { ...draft.value, ...changes };
        const query = listingQuery(next, changes.view === 'grid' && props.filters.view !== 'grid');
        query.set('per_page', String(props.products.per_page));
        return listingBase(next.q) + '?' + query;
    }
    const pageSizeAction = computed(() => listingBase(draft.value.q));

    function clearTimer() {
        clearTimeout(timer);
    }
    function stop() {
        clearTimer();
        active?.cancel();
        active = undefined;
    }
    onScopeDispose(stop);
    watch(
        () => props.filters,
        (value) => {
            if (!active) filters.value = { ...value };
        },
    );

    function apply(explicit = false) {
        clearTimer();
        if (explicit) confirmedTerm.value = term.value;
        const url = listingUrl();
        if (url === active?.url) return;
        stop();
        if (url === listingUrl(props.filters)) return;
        router.get(
            url,
            {},
            {
                preserveScroll: true,
                preserveState: true,
                replace: true,
                onCancelToken: (token) => {
                    active = { url, cancel: () => token.cancel() };
                },
                onFinish: () => {
                    if (active?.url === url) active = undefined;
                },
            },
        );
    }

    function search() {
        confirmedTerm.value = '';
        if (shortTerm.value || !term.value) {
            apply();
            return;
        }
        stop();
        timer = setTimeout(apply, searchDelay);
    }

    function selectColor(color: string) {
        filters.value.color = color;
        apply();
    }

    return { pageSizeAction, clearTimer, filters, shortTerm, listingQuery, listingUrl, search, apply, selectColor };
}
