import '../css/app.css';
import { createInertiaApp } from '@inertiajs/vue3';

import AdminLayout from './layouts/AdminLayout.vue';
import PublicLayout from './layouts/PublicLayout.vue';

const standalonePages = ['Welcome', 'Error'];

void createInertiaApp({
    serverHead: true,
    progress: {
        color: '#F53003',
    },
    layout: (name) => {
        if (standalonePages.includes(name)) return null;
        return name.startsWith('Admin/') ? AdminLayout : PublicLayout;
    },
});
