export const mockupLabels = {
    none: 'Non necessario',
    to_prepare: 'Da preparare',
    awaiting_confirmation: 'In attesa di conferma',
    revision: 'Revisione richiesta',
    confirmed: 'Confermato',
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
