import { interfaceText as t } from '../composables/interfaceText.ts';
export const mockupLabels = {
    get none() {
        return t('Non necessario', 'Not required');
    },
    get to_prepare() {
        return t('Da preparare', 'To prepare');
    },
    get awaiting_confirmation() {
        return t('In attesa di conferma', 'Awaiting approval');
    },
    get revision() {
        return t('Revisione richiesta', 'Revision requested');
    },
    get confirmed() {
        return t('Confermato', 'Confirmed');
    },
};

export type Mockup = {
    version: number;
    revision: number;
    state: keyof typeof mockupLabels;
    email: string;
    notes: string;
    expires_at: string | null;
    files: { id: number; filename: string; caption: string }[];
    history: { at: string; actor: string; message: string }[];
};
