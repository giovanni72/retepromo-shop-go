import { router } from '@inertiajs/vue3';
import { ref } from 'vue';

function filterQuery(fields: FormData) {
    const query = new URLSearchParams();
    for (const [key, value] of fields) {
        if (typeof value === 'string' && value.trim()) query.append(key, value.trim());
    }
    return query.toString();
}

export function useAdminFilters(options: { action: string; only: string[]; preserveState?: boolean }) {
    // Keep the native submit button usable until hydration.
    const dirty = ref(true);
    const processing = ref(false);
    let applied = '';

    function remember(fields: FormData) {
        applied = filterQuery(fields);
        dirty.value = false;
    }

    function inspect(fields: FormData) {
        dirty.value = filterQuery(fields) !== applied;
    }

    function apply(fields: FormData, resize = false) {
        if (processing.value) return;
        const draft = filterQuery(fields);
        dirty.value = draft !== applied;
        let query = draft;
        if (resize) {
            // A page-size change must not submit an unfinished search or an invalid price.
            const size = fields.get('per_page');
            if (typeof size !== 'string') return;
            const next = new URLSearchParams(applied);
            next.set('per_page', size);
            query = next.toString();
        }
        if (query === applied) return;
        router.get(
            options.action + (query ? '?' + query : ''),
            {},
            {
                only: options.only,
                preserveScroll: true,
                preserveState: resize || options.preserveState,
                onStart: () => (processing.value = true),
                onSuccess: () => {
                    applied = query;
                    dirty.value = draft !== applied;
                },
                onFinish: () => (processing.value = false),
            },
        );
    }

    return { dirty, processing, remember, inspect, apply };
}
