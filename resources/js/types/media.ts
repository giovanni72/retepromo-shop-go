import type { Page } from './catalog';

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
export type MediaListing = { files: Page<MediaFile>; folders: MediaFolder[]; root_id: number };
export type MediaFilter = {
    folder: number | null;
    q: string;
    format: string;
    usage: string;
    sort: string;
    all: boolean;
    trash: boolean;
};
export type MediaMaintenanceRun = {
    id: number;
    kind: 'purge' | 'repair' | 'rebuild' | 'clear';
    state: 'queued' | 'running' | 'completed';
    changed: number;
    skipped: number;
    failed: number;
    last_failed_file_id: number | null;
};
export type MediaUsage = {
    product_id: number;
    name: string;
    role: string;
    variant_sku: string | null;
    admin_url?: string | null;
};

export const mediaPath = '/admin/media';
export const personalMediaPath = '/admin/account/media';
export const mediaFilePath = (id: number) => `${mediaPath}/files/${id}`;
export const mediaRef = (id: number) => `media:${id}`;
export const imageRef = (id: number | null | undefined, previous: string | null) =>
    id ? mediaRef(id) : (previous ?? '');
export function previewUrl(ref: string, original = false) {
    return ref.startsWith('media:')
        ? `${mediaFilePath(Number(ref.slice(6)))}/preview${original ? '?original=1' : ''}`
        : ref;
}

export { jsonRequest as mediaRequest } from './requests';
