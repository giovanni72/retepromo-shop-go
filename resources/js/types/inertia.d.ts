import '@inertiajs/core';

import type { ToastVariant } from '../components/toast';

declare module '@inertiajs/core' {
    export interface InertiaConfig {
        flashDataType: {
            toast?: string | { type?: ToastVariant; message: string };
        };
        sharedPageProps: {
            name: string;
            status?: string | null;
            admin?: { name: string };
            customer?: { firstName: string };
        };
        layoutProps: {
            title?: string;
        };
    }
}
