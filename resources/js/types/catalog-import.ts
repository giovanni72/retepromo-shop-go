import { interfaceText as t } from '../composables/interfaceText.ts';
export const koalaImportRoutes = {
    index: '/admin/catalog/import/koala',
    products: '/admin/catalog/products/import/koala',
    taxonomy: '/admin/catalog/references/import/koala',
    settings: '/admin/settings/koala',
} as const;

export type JobState = 'queued' | 'running' | 'paused' | 'completed';

export type ImportJob = {
    id: number;
    kind: 'products' | 'categories' | 'brands';
    source: string;
    source_label: string;
    source_pending: boolean;
    imports_media: boolean;
    state: JobState;
    generation: number;
    pause_reason: string;
    created_at: string;
    updated_at: string;
};

export type ItemState = 'pending' | 'imported' | 'skipped' | 'failed';
export type MediaState = 'pending' | 'completed' | 'warning' | 'failed';

export type ImportItem = {
    id: number;
    source_id: string;
    name: string;
    model: string;
    state: ItemState;
    problem: string;
    product_id: number | null;
    category_id: number | null;
    brand_id: number | null;
};

export const jobStates: Record<JobState, string> = {
    get queued() {
        return t('In coda', 'Queued');
    },
    get running() {
        return t('In lavorazione', 'In progress');
    },
    get paused() {
        return t('Sospesa', 'Suspended');
    },
    get completed() {
        return t('Terminata', 'Finished');
    },
};

export const itemStates: Record<ItemState, string> = {
    get pending() {
        return t('In attesa', 'Pending');
    },
    get imported() {
        return t('Importati', 'Imported');
    },
    get skipped() {
        return t('Già ricevuti', 'Already received');
    },
    get failed() {
        return t('Errori', 'Errors');
    },
};
