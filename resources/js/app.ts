import '../css/app.css';
import { installRecovery, pageFailure } from './recovery';
import { createInertiaApp } from '@inertiajs/vue3';

import AdminLayout from './layouts/AdminLayout.vue';
import PublicLayout from './layouts/PublicLayout.vue';

const standalonePages = [
    'Error',
    'Admin/Login',
    'Admin/Support',
    'Admin/ForgotPassword',
    'Admin/ResetPassword',
    'Admin/AssistedReset',
    'Admin/Setup',
    'Admin/ShopGuide',
];

if (typeof window !== 'undefined') installRecovery();
void createInertiaApp({
    serverHead: true,
    withApp(app, { ssr }) {
        if (!ssr)
            app.config.errorHandler = (error) => {
                console.error(error);
                pageFailure();
            };
    },
    progress: {
        color: 'var(--color-brand-600)',
    },
    layout: (name) => {
        if (standalonePages.includes(name)) return null;
        return name.startsWith('Admin/') ? AdminLayout : PublicLayout;
    },
});
