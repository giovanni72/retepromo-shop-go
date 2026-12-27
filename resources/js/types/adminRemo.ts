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

export function categorySelection(ids: string, printing = false) {
    if (!/^[1-9]\d*(?:,[1-9]\d*){0,499}$/.test(ids)) return '';
    return new URLSearchParams({
        selection: ids,
        ...(printing ? { print_code_id: '-1' } : { missing_category: 'true' }),
    }).toString();
}

export function conversationScope(message?: { filters: string; remaining?: string }) {
    const ids = message?.remaining;
    if (!ids) return message?.filters;
    const printing = ids.startsWith('print:');
    const query = categorySelection(printing ? ids.slice(6) : ids, printing);
    return query ? productList + '?' + query : undefined;
}

export function printIntent(question: string) {
    const text = question
        .toLowerCase()
        .replace(/[^\p{L}\d]+/gu, ' ')
        .trim();
    return (
        !/(?:perch[éeè]|come mai|per quale motivo|spieg[a-z]*|motivi?|ragion[ei]|why|annulla|rimuovi|non)\s/u.test(
            text.replace(/non (?:ancora )?(?:assegnat[io]|abbinat[io])/g, ''),
        ) &&
        /\b(codic[ei] (?:di |per la )?stampa|print codes?)\b/.test(text) &&
        /\b(abbin(?:a|ami|are|amento|amenti)|assegn(?:a|ami|are|azione)|associa(?:mi|re|zione)?|attribuisci|collega|suggerisci|proponi|assign|match|suggest)\b/.test(
            text,
        )
    );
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

export type MatchProposal = {
    blocked?: boolean;
    manual?: boolean;
    example?: boolean;
    instruction?: string;
    code_id?: number;
    id: number;
    name: string;
    model: string;
    categories?: number[] | null;
    reason: string;
};
export type MatchPreview = {
    codes?: { id: number; code: string; name: string }[] | null;
    token: string;
    next: number;
    rows: MatchProposal[];
    leaves?: { id: number; path: string }[] | null;
};
export type MatchAnalysis = { category?: number; code_id?: number; evidence: string; photos: number; partial: boolean };
export type MatchDecision = { product: number; override: number };
export function prepareReview(preview: MatchPreview, printing = false) {
    return {
        token: preview.token,
        next: preview.next,
        printing,
        options: printing ? preview.codes?.map((c) => ({ id: c.id, path: c.code + ' · ' + c.name })) : preview.leaves,
        rows: preview.rows.map((row) => {
            const targets = printing ? (row.code_id ? [row.code_id] : []) : (row.categories ?? []);
            return {
                ...row,
                targets,
                selected: !row.blocked && targets.length > 0,
                override: 0,
                analysis: undefined as (MatchAnalysis & { choice: number }) | undefined,
            };
        }),
    };
}
export type MatchReview = ReturnType<typeof prepareReview>;
export type ReviewRow = MatchReview['rows'][number];
export function needsAnalysis(row: ReviewRow) {
    return !row.override && !row.targets.length && !row.analysis?.choice;
}
export function attachAnalysis(review: MatchReview, id: number, analysis: MatchAnalysis) {
    const row = review.rows.find((item) => item.id === id);
    const choice = review.printing ? analysis.code_id : analysis.category;
    if (
        !row ||
        row.blocked ||
        row.manual ||
        choice === undefined ||
        !needsAnalysis(row) ||
        (choice !== 0 && !review.options?.some((leaf) => leaf.id === choice))
    )
        return false;
    row.analysis = { ...analysis, choice };
    row.selected = false;
    return true;
}
export function approvedMatches(review: MatchReview) {
    return review.rows
        .filter((row) => !row.blocked && row.selected && (row.override || row.targets.length || row.analysis?.choice))
        .map((row) => ({ product: row.id, override: row.override || row.analysis?.choice || 0 }));
}

export function matchTargets(row: ReviewRow) {
    const override = row.override || row.analysis?.choice;
    return override ? [override] : row.targets;
}
export function matchTotals(review: MatchReview) {
    const counts = new Map<number, number>();
    for (const row of review.rows) {
        if (!row.selected || row.blocked) continue;
        for (const target of matchTargets(row)) counts.set(target, (counts.get(target) ?? 0) + 1);
    }
    return (review.options ?? [])
        .filter((opt) => counts.has(opt.id))
        .map((opt) => ({ ...opt, count: counts.get(opt.id) }));
}

export type RemoOverview = {
    counts: {
        total: number;
        uncategorized: number;
        unprinted?: number;
        drafts: number;
        unpictured: number;
        depleted: number;
    };
    match_print: boolean;
    match_categories: boolean;
};

export type GuidedFilters = ReturnType<typeof guidedFilters>;

export function guidedFilters(source: string) {
    const query = new URLSearchParams(source);
    const get = (key: string) => query.get(key) || '';
    return {
        q: get('q'),
        brand_id: get('brand_id'),
        status: get('status'),
        type: get('type'),
        category_id: get('missing_category') === 'true' ? '-1' : get('category_id'),
        print_code_id: get('print_code_id'),
        missing_image: get('missing_image') === 'true',
        depleted: get('depleted') === 'true',
        price: get('price'),
        price_op: get('price_op'),
        stock: get('stock'),
        stock_op: get('stock_op'),
        include_description: !get('q') || get('include_description') === 'true',
        model: get('model'),
        modified_date: get('modified_date'),
    };
}

export function guidedParams(source: string, form: GuidedFilters) {
    const params = new URLSearchParams(source);
    params.delete('missing_category');
    for (const [key, value] of Object.entries(form)) {
        const input = String(value).trim();
        if (
            !value ||
            !input ||
            (key === 'include_description' && !form.q.trim()) ||
            (key === 'stock_op' && !form.stock) ||
            (key === 'price_op' && !form.price)
        )
            params.delete(key);
        else params.set(key, input);
    }
    if (form.category_id === '-1') {
        params.delete('category_id');
        params.set('missing_category', 'true');
    }
    return params.toString();
}

export function quickParams(
    source: string,
    key: 'missing_category' | 'missing_image' | 'depleted' | 'status' | 'print_code_id',
) {
    const params = new URLSearchParams(source);
    params.set(key, key === 'status' ? 'draft' : key === 'print_code_id' ? '-1' : 'true');
    return params.toString();
}
