import '../css/app.css';
import { createInertiaApp } from '@inertiajs/vue3';
import type { DefineComponent } from 'vue';

void createInertiaApp({
    resolve: (name) => {
        const pages = import.meta.glob<{ default: DefineComponent }>('./pages/**/*.vue', { eager: true });
        const page = pages[`./pages/${name}.vue`];
        if (!page) throw new Error(`Unknown page: ${name}`);
        return page.default;
    },
    progress: { color: '#3563d9' },
});
