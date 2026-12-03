export type Status = 'draft' | 'published';

export type Choice = { id: number; name: string; active: boolean };
export type CatalogReferences = { categories: Choice[]; brands: Choice[]; taxClasses: Choice[] };
export type OptionValue = { id: number; name: string; sort_order: number };
export type CatalogOption = { id: number; name: string; sort_order: number; values: OptionValue[] | null };
export type Translation = { name: string; description: string; seo_title: string; seo_description: string };

export type Product = Translation & {
    id: number;
    model: string;
    slug: string;
    price_cents: number;
    stock: number;
    manage_stock: boolean;
    status: Status;
    category_id: number | null;
    brand_id: number | null;
    tax_class_id: number | null;
    image_key: string | null;
    media_id: number | null;
    minimum_quantity: number;
    packs: number;
    revision: number;
};

export type Variant = {
    id: number;
    sku: string;
    value_ids: number[];
    price_cents: number;
    stock: number;
    active: boolean;
    image_key: string | null;
    media_id: number | null;
    revision: number;
};

export type PageInfo = {
    current_page: number;
    last_page: number;
    from: number | null;
    to: number | null;
    total: number;
    prev_page_url: string | null;
    next_page_url: string | null;
};
export type Page<T> = PageInfo & { data: T[] };

const euros = new Intl.NumberFormat('it-IT', { style: 'currency', currency: 'EUR' });
export const money = (cents: number) => euros.format(cents / 100);
export const moneyInput = (cents: number) => `${Math.floor(cents / 100)},${String(cents % 100).padStart(2, '0')}`;

export const statuses = [
    { value: 'draft', label: 'Bozza' },
    { value: 'published', label: 'Pubblicato' },
];
export const choiceOptions = (choices: Choice[], empty = 'Nessuno') => [
    { value: '', label: empty },
    ...choices.map((choice) => ({
        value: String(choice.id),
        label: `${choice.name}${choice.active ? '' : ' (inattivo)'}`,
    })),
];
