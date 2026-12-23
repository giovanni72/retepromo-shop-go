import { router, usePage } from '@inertiajs/vue3';
import messages from '../translations/ui/errors.json';
import { translator } from './composables/translator';

// Notices can appear before the page is ready, so the document language is the fallback.
const { text: t } = translator(
    () => {
        const props = usePage().props;
        return props?.adminLocale ?? props?.storeLocale ?? (document.documentElement.lang || 'it');
    },
    messages,
    () => {
        const props = usePage().props;
        return props?.phrases?.[props.adminLocale ? 'admin' : 'shop'];
    },
    () => usePage().props?.languageFallback,
);

function showNotice(message: string) {
    const notice = document.createElement('aside');
    notice.id = 'recovery-notice';
    notice.setAttribute('role', 'alert');
    notice.className =
        'fixed inset-x-3 bottom-4 z-[9999] mx-auto flex max-w-xl items-center gap-4 rounded-xl bg-zinc-900 p-4 text-sm text-white shadow-xl';
    notice.textContent = message;
    const close = document.createElement('button');
    close.className = 'ml-auto shrink-0 underline';
    close.textContent = t('Dismiss');
    close.onclick = () => notice.remove();
    notice.append(close);
    document.getElementById(notice.id)?.remove();
    document.body.append(notice);
}
export function pageFailure() {
    showNotice(t('Page could not load. Copy any changes and reopen the page.'));
}
export function installRecovery() {
    window.addEventListener('offline', () => showNotice(t('Offline. Keep your changes until you reconnect.')));
    window.addEventListener('vite:preloadError', pageFailure);
    router.on('networkError', (event) => {
        event.preventDefault();
        showNotice(t('Connection interrupted. Check the outcome before repeating the operation.'));
    });
    router.on('httpException', (event) => {
        if (import.meta.env.DEV) return;
        event.preventDefault();
        const status = event.detail.response.status;
        if (status === 419 || status === 401) showNotice(t('Session expired. Copy changes before signing in again.'));
        else showNotice(t('Unexpected response. Check the outcome before repeating the operation.'));
    });
}
