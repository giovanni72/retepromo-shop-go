import '../../css/app.css';
import { createInertiaApp } from '@inertiajs/vue3';
import { createApp, h, type DefineComponent } from 'vue';
import Console from './Console.vue';
void createInertiaApp({
    resolve: () => Console as unknown as DefineComponent,
    progress: { color: '#0f6f80' },
    setup({ el, App, props, plugin }) {
        createApp({ render: () => h(App, props) })
            .use(plugin)
            .mount(el);
    },
});
