export type JobState = 'queued' | 'running' | 'paused' | 'completed';

export type ImportJob = {
    id: number;
    kind: 'products' | 'categories' | 'brands';
    source: string;
    source_label: string;
    source_pending: boolean;
    state: JobState;
    generation: number;
    pause_reason: string;
    created_at: string;
    updated_at: string;
};

export type ItemState = 'pending' | 'imported' | 'skipped' | 'failed';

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
    queued: 'In coda',
    running: 'In lavorazione',
    paused: 'Sospesa',
    completed: 'Terminata',
};

export const itemStates: Record<ItemState, string> = {
    pending: 'In attesa',
    imported: 'Importati',
    skipped: 'Già ricevuti',
    failed: 'Errori',
};
