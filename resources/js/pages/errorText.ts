export function errorText(status: number, english: boolean, admin: boolean) {
    const t = (it: string, en: string) => (english ? en : it);
    const titles: Record<number, string> = {
        400: t('Richiesta non valida', 'Invalid request'),
        401: t('Accesso richiesto', 'Sign in required'),
        403: t('Accesso negato', 'Access denied'),
        404: t('Pagina non trovata', 'Page not found'),
        405: t('Operazione non consentita', 'Action not allowed'),
        410: t('Contenuto non più disponibile', 'Content no longer available'),
        413: t('File troppo grande', 'File too large'),
        419: t('Sessione scaduta', 'Session expired'),
        422: t('Dati non validi', 'Invalid data'),
        429: t('Troppe richieste', 'Too many requests'),
        500: t('Errore interno', 'Internal server error'),
        502: t('Servizio irraggiungibile', 'Service unreachable'),
        503: t('Servizio temporaneamente non disponibile', 'Service temporarily unavailable'),
        504: t('Tempo di risposta scaduto', 'Response timed out'),
    };
    const server = status >= 500;
    const title =
        titles[status] ??
        (server ? t('Problema tecnico', 'Technical issue') : t('Richiesta non completata', 'Request unsuccessful'));
    function description() {
        switch (status) {
            case 401:
                return t('Accedi per continuare.', 'Sign in to continue.');
            case 403:
                return admin
                    ? t(
                          'Chiedi al proprietario del negozio di verificare i tuoi permessi.',
                          'Ask the store owner to review your permissions.',
                      )
                    : t('Il tuo account non ha accesso a questa pagina.', 'Your account cannot access this page.');
            case 404:
            case 410:
                return t(
                    'La pagina potrebbe essere stata spostata o rimossa.',
                    'This page may have moved or been removed.',
                );
            case 413:
                return t('Scegli un file più piccolo.', 'Choose a smaller file.');
            case 419:
                return t('Riapri la pagina prima di continuare.', 'Reopen the page before continuing.');
            case 429:
                return t('Attendi qualche minuto prima di riprovare.', 'Wait a few minutes before trying again.');
            case 400:
            case 422:
                return t('Controlla i dati inseriti.', 'Check the information you entered.');
            default:
                return server
                    ? t(
                          'Il servizio ha riscontrato un problema. Riprova più tardi.',
                          'The service encountered a problem. Try again later.',
                      )
                    : t('Non è stato possibile completare la richiesta.', 'We could not complete your request.');
        }
    }
    return { title, description: description(), t };
}
