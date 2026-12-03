import { HttpResponseError } from '@inertiajs/core';
import { http } from '@inertiajs/vue3';

export type MediaFile = {
    id: number;
    folder_id: number;
    name: string;
    content_type: string;
    width: number;
    height: number;
    byte_size: number;
    trashed_at: string | null;
    purging: boolean;
};

export type MediaFolder = { id: number; parent_id: number | null; name: string };
export type MediaUsage = { product_id: number; name: string; role: string; variant_sku: string | null };

export const mediaPath = '/admin/media';
export const mediaFilePath = (id: number) => `${mediaPath}/files/${id}`;
export const mediaRef = (id: number) => `media:${id}`;
export const imageRef = (id: number | null | undefined, previous: string | null) =>
    id ? mediaRef(id) : (previous ?? '');
export function previewUrl(ref: string, original = false) {
    return ref.startsWith('media:')
        ? `${mediaFilePath(Number(ref.slice(6)))}/preview${original ? '?original=1' : ''}`
        : ref;
}

export async function mediaRequest<T>(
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
        if (error instanceof HttpResponseError) {
            if ([401, 403, 419].includes(error.response.status))
                throw new Error('Accesso non disponibile. Ricarica la pagina o accedi di nuovo.');
            if (error.response.status === 413) throw new Error('Il file supera il limite consentito.');
            if (error.response.status === 404) throw new Error('La risorsa non è più disponibile.');
            if (error.response.status === 422 && error.response.headers['content-type']?.includes('application/json')) {
                const { errors } = JSON.parse(error.response.data) as { errors?: Record<string, string[]> };
                const message = Object.values(errors ?? {}).flat()[0];
                if (message) throw new Error(message);
            }
        }
        throw new Error('Operazione non riuscita. Riprova.');
    }
}
