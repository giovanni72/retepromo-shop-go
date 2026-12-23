import type { translator } from '../composables/translator.ts';
import type messages from '../../translations/ui/errors.json';

export type ErrorTranslator = ReturnType<typeof translator<typeof messages>>['text'];
export function errorText(status: number, t: ErrorTranslator, admin: boolean) {
    const titles: Record<number, string> = {
        400: t('Invalid request'),
        401: t('Sign in required'),
        403: t('Access denied'),
        404: t('Page not found'),
        405: t('Action not allowed'),
        410: t('Content no longer available'),
        413: t('File too large'),
        419: t('Session expired'),
        422: t('Invalid data'),
        429: t('Too many requests'),
        500: t('Internal server error'),
        502: t('Service unreachable'),
        503: t('Service temporarily unavailable'),
        504: t('Response timed out'),
    };
    const server = status >= 500;
    const title = titles[status] ?? (server ? t('Technical issue') : t('Request unsuccessful'));
    function description() {
        switch (status) {
            case 401:
                return t('Sign in to continue.');
            case 403:
                return admin
                    ? t('Ask the store owner to review your permissions.')
                    : t('Your account cannot access this page.');
            case 404:
            case 410:
                return t('This page may have moved or been removed.');
            case 413:
                return t('Choose a smaller file.');
            case 419:
                return t('Reopen the page before continuing.');
            case 429:
                return t('Wait a few minutes before trying again.');
            case 400:
            case 422:
                return t('Check the information you entered.');
            default:
                return server
                    ? t('The service encountered a problem. Try again later.')
                    : t('We could not complete your request.');
        }
    }
    return { title, description: description(), t };
}
