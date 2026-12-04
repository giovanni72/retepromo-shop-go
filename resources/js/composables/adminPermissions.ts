import { usePage } from '@inertiajs/vue3';

export function useAdminPermissions() {
    const page = usePage();
    return (...permissions: string[]) =>
        permissions.some((permission) => page.props.adminPermissions?.includes(permission));
}
