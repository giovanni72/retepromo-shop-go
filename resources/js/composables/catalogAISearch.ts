import { router, usePage } from '@inertiajs/vue3';
import { onMounted, onUnmounted, ref, watch } from 'vue';
import { jsonRequest } from '../types/requests';
import type { CatalogFilters } from '../types/catalog';
import { useStoreLanguage } from './storeLanguage';

export function useCatalogAISearch(close: () => void) {
    const page = usePage();
    const { locale, path } = useStoreLanguage();
    const enabled = ref(false);
    const assistantEnabled = ref(false);
    const pending = ref(false);
    const original = ref('');
    const feedback = ref<'fallback' | 'partial' | 'applied'>();
    let active: AbortController | undefined;
    onMounted(async () => {
        if (!page.props.aiSearch) return;
        try {
            const status = await jsonRequest<{ enabled: boolean; assistant: boolean }>('/ai-search');
            enabled.value = status.enabled;
            assistantEnabled.value = status.enabled && status.assistant;
        } catch {
            enabled.value = false;
        }
    });
    function cancel() {
        active?.abort();
        active = undefined;
        pending.value = false;
    }
    onUnmounted(cancel);
    watch(
        () => page.url,
        () => {
            cancel();
            feedback.value = undefined;
        },
        { flush: 'sync' },
    );
    async function submit(event: Event) {
        feedback.value = undefined;
        if (!enabled.value || !(event.target instanceof HTMLFormElement)) return;
        const params = new URLSearchParams();
        new FormData(event.target).forEach((value, key) => {
            if (typeof value === 'string') params.set(key, value);
        });
        const q = params.get('q')?.trim() ?? '';
        // Only interpret phrases. A single term uses the same lookup as the suggestions.
        if (!/\s/.test(q)) return;
        event.preventDefault();
        event.stopPropagation();
        if (pending.value) return;
        pending.value = true;
        const operation = new AbortController();
        active = operation;
        const timer = window.setTimeout(() => operation.abort(), 12500);
        let message: 'fallback' | 'applied' | 'partial' = 'fallback';
        try {
            const result = await jsonRequest<Omit<CatalogFilters, 'view'> & { partial: boolean; inferred: boolean }>(
                '/ai-search',
                'post',
                { q, locale: locale.value },
                operation.signal,
            );
            params.set('q', result.q);
            // A new natural-language request is independent of the last one.
            for (const key of ['category', 'brand', 'available', 'scope']) params.delete(key);
            for (const key of ['category', 'brand', 'color'] as const) {
                if (result[key]) params.set(key, result[key]);
            }
            if (result.inferred) params.set('inferred', 'true');
            if (result.available) params.set('available', 'true');
            message = result.partial ? 'partial' : 'applied';
        } catch {
            // Keep the original phrase on timeout or rejection.
        } finally {
            window.clearTimeout(timer);
        }
        if (active !== operation) return;
        active = undefined;
        router.get(
            path('/search') + '?' + params.toString(),
            {},
            {
                onSuccess: () => {
                    close();
                    original.value = q;
                    feedback.value =
                        params.has('inferred') && !(page.props.filters as CatalogFilters | undefined)?.category
                            ? 'partial'
                            : message;
                },
                onFinish: () => {
                    pending.value = false;
                },
            },
        );
    }
    return { assistantEnabled, enabled, pending, feedback, original, submit, cancel };
}
