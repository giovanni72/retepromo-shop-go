import '@inertiajs/core';

declare module '@inertiajs/core' {
    export interface InertiaConfig {
        sharedPageProps: {
            name: string;
            status?: string | null;
            admin?: { name: string };
        };
        layoutProps: {
            title?: string;
        };
    }
}
