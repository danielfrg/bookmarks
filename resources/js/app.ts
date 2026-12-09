import './design-system/theme/tokens.css';
import './design-system/theme/components.css';
import './design-system/custom/table/table.css';
import './design-system/custom/theme-toggle/theme-toggle.css';
import '../css/app.css';
import { createInertiaApp, router } from '@inertiajs/svelte';
import AppLayout from './layouts/AppLayout.svelte';

void createInertiaApp({
    serverHead: true,
    layout: () => AppLayout,
    progress: {
        color: 'var(--accent)',
    },
});

if (import.meta.env.DEV && typeof document !== 'undefined') {
    document.addEventListener('laravel:restarted', (event) => {
        event.preventDefault();
        router.reload();
    });
}
