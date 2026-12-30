import { translator } from '../composables/translator';
import { HttpResponseError } from '@inertiajs/core';
import { http } from '@inertiajs/vue3';

export class JsonFieldError extends Error {
    readonly field: string;

    constructor(field: string, message: string) {
        super(message);
        this.field = field;
    }
}

export async function jsonRequest<T>(
    path: string,
    method: 'get' | 'post' | 'put' | 'delete' = 'get',
    data?: unknown,
    signal?: AbortSignal,
    configuratorVersion?: string,
): Promise<T> {
    try {
        const response = await http.getClient().request({
            url: path,
            method,
            data,
            signal,
            headers: {
                Accept: 'application/json',
                ...(configuratorVersion ? { 'X-Configurator-Version': configuratorVersion } : {}),
            },
        });
        return response.data ? (JSON.parse(response.data) as T) : (undefined as T);
    } catch (error) {
        const { text } = translator(() => (typeof document === 'undefined' ? 'it' : document.documentElement.lang));
        if (error instanceof HttpResponseError) {
            if ([401, 403, 419].includes(error.response.status))
                throw new Error(
                    text(
                        'Accesso non disponibile. Ricarica la pagina o accedi di nuovo.',
                        'Access is unavailable. Reload the page or sign in again.',
                    ),
                );
            if (error.response.status === 413)
                throw new Error(text('Il file supera il limite consentito.', 'The file exceeds the allowed size.'));
            if (error.response.status === 404)
                throw new Error(text('La risorsa non è più disponibile.', 'This item is no longer available.'));
            if (error.response.status === 422 && error.response.headers['content-type']?.includes('application/json')) {
                const { errors } = JSON.parse(error.response.data) as { errors?: Record<string, string[] | string> };
                for (const [field, messages] of Object.entries(errors ?? {})) {
                    const message = Array.isArray(messages) ? messages[0] : messages;
                    if (message) throw new JsonFieldError(field, message);
                }
            }
        }
        throw new Error(text('Operazione non riuscita. Riprova.', 'The operation failed. Try again.'), {
            cause: error instanceof HttpResponseError ? error.response.status : undefined,
        });
    }
}
