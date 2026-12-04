import { HttpResponseError } from '@inertiajs/core';
import { http } from '@inertiajs/vue3';

export async function jsonRequest<T>(
    path: string,
    method: 'get' | 'post' | 'put' | 'delete' = 'get',
    data?: unknown,
    signal?: AbortSignal,
): Promise<T> {
    try {
        const response = await http.getClient().request({
            url: path,
            method,
            data,
            signal,
            headers: { Accept: 'application/json' },
        });
        return response.data ? (JSON.parse(response.data) as T) : (undefined as T);
    } catch (error) {
        const english = typeof document !== 'undefined' && document.documentElement.lang === 'en';
        if (error instanceof HttpResponseError) {
            if ([401, 403, 419].includes(error.response.status))
                throw new Error(
                    english
                        ? 'Access is unavailable. Reload the page or sign in again.'
                        : 'Accesso non disponibile. Ricarica la pagina o accedi di nuovo.',
                );
            if (error.response.status === 413)
                throw new Error(
                    english ? 'The file exceeds the allowed size.' : 'Il file supera il limite consentito.',
                );
            if (error.response.status === 404)
                throw new Error(english ? 'This item is no longer available.' : 'La risorsa non è più disponibile.');
            if (error.response.status === 422 && error.response.headers['content-type']?.includes('application/json')) {
                const { errors } = JSON.parse(error.response.data) as { errors?: Record<string, string[]> };
                const message = Object.values(errors ?? {}).flat()[0];
                if (message) throw new Error(message);
            }
        }
        throw new Error(english ? 'The operation failed. Try again.' : 'Operazione non riuscita. Riprova.');
    }
}
