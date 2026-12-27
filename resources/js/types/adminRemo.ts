export const productList = '/admin/catalog/products';

export type Scope = 'all' | 'page' | 'currentPage' | 'selected' | 'product' | 'previous';

export function productContext(url: string, selection: number[]) {
    const path = url.split('?')[0];
    const product = path.match(/^\/admin\/catalog\/products\/(\d+)(?:\/|$)/)?.[1];
    const list = path === productList;
    const scope: Scope = list ? (selection.length ? 'selected' : 'page') : product ? 'product' : 'all';
    return { list, product, scope, orders: path === '/admin/orders' };
}

export function productParams(
    scope: Scope,
    url: string,
    selection: number[],
    previous?: string,
    rows: { id: number }[] = [],
) {
    const source = scope === 'previous' ? previous : scope === 'page' ? url : '';
    const query = new URLSearchParams(source?.split('?')[1] ?? '');
    query.delete('page');
    if (scope === 'currentPage') query.set('selection', rows.map((row) => row.id).join(','));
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

export type VisualResult = {
    ids: number[] | null;
    after: string;
    note: string;
    reason: string;
    photos: number;
    resolution?: string;
    details: { feature: string; verdict: 'yes' | 'no' | 'unknown'; evidence: string; reused: boolean }[];
};
export type MatchProposal = {
    visual?: boolean;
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
export type MatchAnalysis = {
    visual?: VisualResult;
    category?: number;
    code_id?: number;
    evidence: string;
    photos: number;
    partial: boolean;
};
export type MatchDecision = { resolution?: string; product: number; override: number };
export const analysisLimits = [10, 25, 50, 100, 200, 500];

type PassSummary = { rules: number; examples: number; ai: number; manual: number };
export function assistedSession() {
    return { enabled: false, maximum: 3, preferExamples: true, passes: [] as PassSummary[] };
}
export type AssistedSession = ReturnType<typeof assistedSession>;

export function reviewFilters(analysisLimit = 0) {
    return { analysisLimit, status: 'all' as 'all' | 'review' | 'selected' | 'ai', target: 0, term: '' };
}

export function prepareReview(
    preview: MatchPreview,
    printing = false,
    filters = reviewFilters(),
    session = assistedSession(),
) {
    return {
        session,
        token: preview.token,
        next: preview.next,
        printing,
        filters,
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

export function visibleMatches(review: MatchReview) {
    const { status, term, target } = review.filters;
    const search = term.trim().toLowerCase();
    return review.rows.filter(
        (row) =>
            (status !== 'review' || needsAnalysis(row)) &&
            (status !== 'ai' || (row.analysis && !row.override)) &&
            (status !== 'selected' || row.selected) &&
            (!target || matchTargets(row).includes(target)) &&
            (row.name + ' ' + row.model).toLowerCase().includes(search),
    );
}

export function analysisProducts(rows: ReviewRow[], limit = 0) {
    return rows
        .filter((row) => !row.blocked && !row.manual && needsAnalysis(row) && !row.analysis)
        .slice(0, limit || undefined)
        .map((row) => row.id);
}

export function confirmedPass(review: MatchReview, selected: MatchDecision[]): PassSummary {
    const ids = new Set(selected.map((choice) => choice.product));
    const counts = { rules: 0, examples: 0, ai: 0, manual: 0 };
    for (const row of review.rows) {
        if (!ids.has(row.id)) continue;
        if (row.override) counts.manual++;
        else if (row.analysis?.choice) counts.ai++;
        else if (row.example) counts.examples++;
        else counts.rules++;
    }
    return counts;
}

export function nextPassProducts(review: MatchReview) {
    const { enabled, maximum, passes } = review.session;
    if (!enabled || passes.length + 1 >= maximum) return [];
    // Keep retries within the analysed set even after switching to the selected/AI tab.
    // Declined suggestions, manual checks and unchanged photo evidence stay out.
    if (review.rows.some((row) => row.analysis && !row.visual)) {
        return review.rows
            .filter(
                (row) =>
                    row.analysis && !row.visual && !row.blocked && !row.manual && !row.selected && needsAnalysis(row),
            )
            .slice(0, review.filters.analysisLimit || undefined)
            .map((row) => row.id);
    }
    return analysisProducts(visibleMatches(review), review.filters.analysisLimit);
}

export function nextPassQuery(review: MatchReview, remaining?: string) {
    if (!remaining || remaining.startsWith('print:') !== review.printing) return '';
    const ids = review.printing ? remaining.slice(6) : remaining;
    if (!categorySelection(ids, review.printing)) return '';
    const allowed = new Set(ids.split(',').map(Number));
    return categorySelection(
        nextPassProducts(review)
            .filter((id) => allowed.has(id))
            .join(','),
        review.printing,
    );
}

export function attachAnalysis(review: MatchReview, id: number, analysis: MatchAnalysis) {
    const row = review.rows.find((item) => item.id === id);
    const choice = review.printing ? analysis.code_id : analysis.category;
    if (
        !row ||
        row.blocked ||
        row.manual ||
        row.visual ||
        choice === undefined ||
        !needsAnalysis(row) ||
        (choice !== 0 && !review.options?.some((leaf) => leaf.id === choice))
    )
        return false;
    row.analysis = { ...analysis, choice };
    row.selected = false;
    return true;
}
export function attachVision(review: MatchReview, id: number, result: VisualResult) {
    const row = review.rows.find((item) => item.id === id);
    const ids = result.ids ?? [];
    if (
        !row?.visual ||
        row.blocked ||
        row.manual ||
        !needsAnalysis(row) ||
        ids.length > (review.printing ? 1 : 2) ||
        (ids.length && !result.resolution) ||
        ids.some((id) => !review.options?.some((o) => o.id === id))
    )
        return false;
    row.analysis = {
        choice: ids[0] ?? 0,
        visual: result,
        photos: result.photos,
        evidence: result.reason,
        partial: false,
    };
    row.selected = false;
    return true;
}
export function approvedMatches(review: MatchReview) {
    return review.rows
        .filter((row) => !row.blocked && row.selected && (row.override || row.targets.length || row.analysis?.choice))
        .map((row) =>
            !row.override && row.analysis?.visual?.resolution
                ? { product: row.id, override: 0, resolution: row.analysis.visual.resolution }
                : { product: row.id, override: row.override || row.analysis?.choice || 0 },
        );
}

export function matchTargets(row: ReviewRow) {
    if (!row.override && row.analysis?.visual?.ids?.length) return row.analysis.visual.ids;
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
