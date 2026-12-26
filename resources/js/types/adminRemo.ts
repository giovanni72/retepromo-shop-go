export const productList = '/admin/catalog/products';

export type Scope = 'all' | 'page' | 'selected' | 'product' | 'previous';

export function productContext(url: string, selection: number[]) {
    const path = url.split('?')[0];
    const product = path.match(/^\/admin\/catalog\/products\/(\d+)(?:\/|$)/)?.[1];
    const list = path === productList;
    const scope: Scope = list ? (selection.length ? 'selected' : 'page') : product ? 'product' : 'all';
    return { list, product, scope, orders: path === '/admin/orders' };
}

export function productParams(scope: Scope, url: string, selection: number[], previous?: string) {
    const source = scope === 'previous' ? previous : scope === 'page' ? url : '';
    const query = new URLSearchParams(source?.split('?')[1] ?? '');
    query.delete('page');
    if (scope === 'selected') query.set('selection', selection.join(','));
    if (scope === 'product') query.set('id', productContext(url, selection).product ?? '');
    return query.toString();
}

type Point = { x: number; y: number };
type Size = { width: number; height: number };

export function panelPosition(area: Size, panel: Size, anchor?: Point) {
    const edge = 8;
    const half = panel.width / 2;
    const x = area.width * (anchor?.x ?? 0.5);
    const bottom = anchor ? area.height * anchor.y : 22;
    return {
        left: Math.max(edge + half, Math.min(x, area.width - half - edge)),
        bottom: Math.max(edge, Math.min(bottom, area.height - panel.height - edge)),
    };
}

export function categorySelection(ids: string) {
    if (!/^[1-9]\d*(?:,[1-9]\d*){0,499}$/.test(ids)) return '';
    return new URLSearchParams({ selection: ids, missing_category: 'true' }).toString();
}

export function conversationScope(message?: { filters: string; remaining?: string }) {
    const ids = message?.remaining;
    if (!ids) return message?.filters;
    const query = categorySelection(ids);
    return query ? productList + '?' + query : undefined;
}

export function categoryIntent(question: string) {
    const text = question
        .toLowerCase()
        .replace(/[^\p{L}\d]+/gu, ' ')
        .trim();
    if (/(?:perch[éeè]|come mai|per quale motivo|spieg[a-z]*|motivi?|ragion[ei]|why)\s/u.test(text)) return false;
    return (
        (/\b(categori[ae]|categor(?:y|ies))\b/.test(text) &&
            /\b(abbin(?:a|ami|are|amento|amenti)|assegn(?:a|ami|are|azione)|associa(?:mi|re|zione)?|classifica(?:mi|re|zione)?|attribuisci|collega|suggerisci|proponi|assign|match|suggest)\b/.test(
                text,
            )) ||
        /\b(categorizza|categorizzare|categorizzazione|categorize|categorise)\b/.test(text)
    );
}

export type CategoryProposal = { id: number; name: string; model: string; categories: number[] | null; reason: string };
export type CategoryPreview = {
    token: string;
    next: number;
    rows: CategoryProposal[];
    leaves: { id: number; path: string }[] | null;
};
export type CategoryAnalysis = { category: number; evidence: string; photos: number; partial: boolean };
export type CategoryDecision = { product: number; override: number };
export function prepareReview(preview: CategoryPreview) {
    return {
        ...preview,
        rows: preview.rows.map((row) => ({
            ...row,
            selected: !!row.categories?.length,
            override: 0,
            analysis: undefined as CategoryAnalysis | undefined,
        })),
    };
}
export type CategoryReview = ReturnType<typeof prepareReview>;
export type ReviewRow = CategoryReview['rows'][number];
export function needsAnalysis(row: ReviewRow) {
    return !row.override && !row.categories?.length && !row.analysis?.category;
}
export function attachAnalysis(review: CategoryReview, id: number, analysis: CategoryAnalysis) {
    const row = review.rows.find((item) => item.id === id);
    if (
        !row ||
        !needsAnalysis(row) ||
        (analysis.category !== 0 && !review.leaves?.some((leaf) => leaf.id === analysis.category))
    )
        return false;
    row.analysis = analysis;
    row.selected = false;
    return true;
}
export function approvedMatches(review: CategoryReview) {
    return review.rows
        .filter((row) => row.selected && (row.override || row.categories?.length || row.analysis?.category))
        .map((row) => ({ product: row.id, override: row.override || row.analysis?.category || 0 }));
}
