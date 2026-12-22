import { useForm } from '@inertiajs/vue3';

export function useOrderStatusForm(quick: boolean) {
    // Inertia otherwise reuses the last successful submission as reset defaults.
    return useForm(() => ({
        quick,
        override: false,
        status_id: '',
        comment: '',
        notify: false,
        include_comment: false,
        tracking: '',
        tracking_carrier: '',
        tracking_url: '',
        confirm: false,
    }));
}
