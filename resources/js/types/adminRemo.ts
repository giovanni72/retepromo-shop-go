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
