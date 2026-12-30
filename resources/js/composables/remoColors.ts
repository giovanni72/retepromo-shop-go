import { jsonRequest } from '../types/requests';
import { useInterfaceLanguage } from './interfaceLanguage';

export type Proposal = {
    id: number;
    name: string;
    name_en: string;
    hex_codes: string[];
    photo_id: number;
    source: 'palette' | 'photo' | 'name' | 'ai' | 'pattern' | '';
    example: string;
    review_only: boolean;
};
export type Scope = 'used' | 'all';
type Preview = { rows: Proposal[]; token: string; next: number; remaining: number; ai_count: number };
type Estimate = Pick<Proposal, 'id' | 'hex_codes'> & { proof?: string };
type Analysis = { rows: Estimate[]; model: string };

export const colorEndpoint = '/admin/remo/color-matches';
export const isHex = (value: string) => /^#[0-9a-f]{6}$/i.test(value);

export function applyEstimate(row: Proposal, estimate: Estimate) {
    if (!estimate.hex_codes.length || estimate.hex_codes.length > 3 || !estimate.hex_codes.every(isHex)) return;
    const codes = estimate.hex_codes.map((hex) => hex.toLowerCase());
    if (row.source === 'photo' && codes.length === 1 && row.hex_codes[0] === codes[0]) return;
    row.hex_codes = codes;
    row.source = 'ai';
}

export function useRemoColors(brand: number, search: string, signal: AbortSignal) {
    const tr = useInterfaceLanguage({});
    const url = colorEndpoint + '?' + new URLSearchParams({ brand: String(brand), q: search });
    async function snapshot(scope: Scope) {
        const data = await jsonRequest<{ ids: number[] }>(url, 'post', { scope, snapshot: true }, signal);
        return data.ids ?? [];
    }
    function preview(scope: Scope, group: { after: number } | { ids: number[] }) {
        return jsonRequest<Preview>(url, 'post', { ...group, scope }, signal);
    }
    async function analyze(token: string, offset: number, abort: AbortSignal = signal) {
        const result = await jsonRequest<Analysis>('/admin/remo/color-analysis', 'post', { token, offset }, abort);
        if (!result.rows?.length || !result.model) throw new Error();
        return result;
    }
    function aiFailure(status: unknown) {
        if (status === 412)
            return tr('Scegli un modello nelle impostazioni di Remo.', 'Choose a model in Remo settings.');
        if (status === 426)
            return tr(
                'Aggiorna il modulo AI alla versione 1.13.0 o successiva.',
                'Update the AI module to version 1.13.0 or later.',
            );
        return tr(
            'AI locale non disponibile. Puoi usare le stime già presenti.',
            'Local AI unavailable. You can use the existing estimates.',
        );
    }
    return { snapshot, preview, analyze, aiFailure };
}
