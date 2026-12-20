import { router } from '@inertiajs/vue3';

function showNotice(it: string, en: string) {
    const notice = document.createElement('aside');
    notice.id = 'recovery-notice';
    notice.setAttribute('role', 'alert');
    notice.className =
        'fixed inset-x-3 bottom-4 z-[9999] mx-auto flex max-w-xl items-center gap-4 rounded-xl bg-zinc-900 p-4 text-sm text-white shadow-xl';
    const english = document.documentElement.lang.startsWith('en');
    notice.textContent = english ? en : it;
    const close = document.createElement('button');
    close.className = 'ml-auto shrink-0 underline';
    close.textContent = english ? 'Dismiss' : 'Chiudi';
    close.onclick = () => notice.remove();
    notice.append(close);
    document.getElementById(notice.id)?.remove();
    document.body.append(notice);
}
export function pageFailure() {
    showNotice(
        'Impossibile caricare la pagina. Copia eventuali modifiche e riapri la pagina.',
        'Page could not load. Copy any changes and reopen the page.',
    );
}
export function installRecovery() {
    window.addEventListener('offline', () =>
        showNotice(
            'Connessione assente. Conserva le modifiche finché non torni online.',
            'Offline. Keep your changes until you reconnect.',
        ),
    );
    window.addEventListener('vite:preloadError', pageFailure);
    router.on('networkError', (event) => {
        event.preventDefault();
        showNotice(
            'Connessione interrotta. Verifica l’esito prima di ripetere l’operazione.',
            'Connection interrupted. Check the outcome before repeating the operation.',
        );
    });
    router.on('httpException', (event) => {
        if (import.meta.env.DEV) return;
        event.preventDefault();
        const status = event.detail.response.status;
        if (status === 419 || status === 401)
            showNotice(
                'Sessione scaduta. Copia le modifiche prima di accedere di nuovo.',
                'Session expired. Copy changes before signing in again.',
            );
        else
            showNotice(
                'Risposta inattesa. Verifica l’esito prima di ripetere l’operazione.',
                'Unexpected response. Check the outcome before repeating the operation.',
            );
    });
}
