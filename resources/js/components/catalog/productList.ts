import type { CatalogReferences, Page, Status } from '../../types/catalog';
export type Row = {
    costLabel?: string;
    listLabel?: string;
    shops?: number;
    selection?: boolean;
    revision: number;
    id: number;
    image_key: string | null;
    media_id: number | null;
    name: string;
    model: string;
    category: string | null;
    brand: string | null;
    has_options: boolean;
    variant_count: number;
    display_price: number | null;
    display_stock: number | null;
    manage_stock: boolean;
    status: Status;
    updated_at: string | null;
};

export type Filters = {
    id: number | null;
    q: string;
    model: string;
    status: string;
    type: string;
    category_id: number;
    brand_id: number;
    price: string;
    price_op: string;
    stock: string;
    stock_op: string;
    modified_date: string;
    sort: string;
    direction: string;
    per_page: number;
};

export type ProductListProps = {
    central?: {
        url: (filters: Filters) => string;
        detail: (id: number) => string;
        reset: string;
        save: (hidden: string[]) => void;
        batch?: (ids: number[]) => void;
    };
    products: Page<Row>;
    filters: Filters;
    references: CatalogReferences;
    hiddenColumns: string[];
    pageSizes: number[];
};
