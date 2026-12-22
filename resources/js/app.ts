import '../css/app.css';
import { installRecovery, pageFailure } from './recovery';
import { createInertiaApp } from '@inertiajs/vue3';

import type { DefineComponent } from 'vue';
import { preparePhrases } from './composables/pagePhrases';
import { prepareGuide } from './composables/guideCatalog';
import PublicLayout from './layouts/PublicLayout.vue';

let AdminLayout: typeof import('./layouts/AdminLayout.vue').default;
async function prepareAdminLayout() {
    AdminLayout ??= (await import('./layouts/AdminLayout.vue')).default;
}
const pages = import.meta.glob<DefineComponent>('./pages/**/*.vue', { import: 'default' });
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
    async resolve(name, page) {
        const load = pages[`./pages/${name}.vue`];
        if (!load) throw new Error(`Page not found: ${name}`);
        const props = page?.props;
        const admin = name.startsWith('Admin/') && !standalonePages.includes(name);
        const needsGuide = name === 'Admin/ShopGuide' || name === 'Admin/Dashboard' || (admin && props?.firstSteps);
        const [component] = await Promise.all([
            load(),
            preparePhrases(
                props?.adminLocale ?? props?.storeLocale ?? 'it',
                name.startsWith('Admin/') || !!props?.adminLocale,
            ),
            props?.storeLocale &&
                props.adminLocale &&
                props.storeLocale !== props.adminLocale &&
                preparePhrases(props.storeLocale, false),
            admin && prepareAdminLayout(),
            needsGuide && prepareGuide(props?.adminLocale ?? 'it', props?.languageFallback),
        ]);
        return component;
    },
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
