export type Store = {
    Domain: string;
    State: string;
    Revision: number;
    Challenge: string;
    Plan: string;
    Until: string;
    Managed: boolean;
    Configurator: boolean;
    PlanRevision: number;
    Resources: string;
    Suppliers: string[] | null;
    Backups: number;
    LastBackup: string;
};
export type Report = {
    Catalog: Catalog | null;
    Shops: Store[] | null;
    Actions: string[] | null;
    Message: string;
    Failed: boolean;
    Domain: string;
};
type Term = {
    ID: number;
    Brand: number;
    Name: string;
    Code: string;
    Hex: string[] | null;
    Category: { parent_id: number | null; active: boolean; sort_order: number } | null;
};
export type Catalog = {
    Directory: { Name: string; Supplier: string; ID: number }[] | null;
    Tree: Term[] | null;
    Preview: {
        Scan: string;
        Total: number;
        Brands: { ID: number; Name: string; Count: number }[] | null;
        Products:
            | {
                  ID: number;
                  Brand: number;
                  Model: string;
                  Name: string;
                  Cost: string;
                  Currency: string;
                  Variants: number;
                  Photos: number;
              }[]
            | null;
        Photos: { Key: string; Group: string; Label: string; Path: string }[] | null;
        Thumbnails: Record<string, string> | null;
        Categories: Term[] | null;
        Manufacturers: Term[] | null;
        Colors: Term[] | null;
    } | null;
    Feeds: string[] | null;
    Imports: { Supplier: string; Created: string; Mode: string; Processed: number; Status: string }[] | null;
    Vocabulary: Record<string, string[]> | null;
    Total: number;
    Filters: { supplier: string; brand: number; category: string; q: string; page: number };
    Publications: {
        Supplier: string;
        Revision: number;
        Products: number;
        Created: string;
        StockDate: string;
        Manual: boolean;
    }[];
    Revision: number;
    Categories: string[];
    Brands: { id: number; name: string }[];
    Editable: boolean;
    More: boolean;
    Unavailable: string[];
    Products: Product[];
};
export type Product = {
    Status: 'published' | 'draft' | '';
    Modified: string;
    ID: number;
    Name: string;
    Category: string;
    Brand: string;
    Model: string;
    Cost: string;
    List: string;
    Currency: string;
    Stock: number;
    VariantCount: number;
    Thumbnail: string;
    Shops: { Domain: string; Status: string; State: string; Revision: number }[];
    Detail: {
        Brand: { id: number; name: string; logo: string };
        Manual?: boolean;
        LockPrices?: boolean;
        Base?: NonNullable<Product['Detail']> & { Category: string; List?: string };
        Editorial?: {
            Slug: string;
            SEOTitle: string;
            SEODescription: string;
            Attributes: string;
            Related: string;
            Categories: string;
        };
        Assets: Record<string, { Digest: string; Thumbnail: string }>;
        VariantLists?: Record<string, string>;
        Product: {
            id: number;
            model: string;
            kind: string;
            price: string;
            stock: number;
            minimum: number;
            packs: number;
            english: { name: string; description: string };
            italian: { name: string; description: string };
            variants:
                | {
                      id: number;
                      sku: string;
                      image: string;
                      size: string;
                      color: string;
                      stock: number;
                      active: boolean;
                      price: string;
                  }[]
                | null;
            image: string;
            gallery: string[] | null;
        };
    } | null;
};
export function imageURL(revision: number, id: number, digest: string) {
    return '/catalog/image?' + new URLSearchParams({ revision: String(revision), id: String(id), digest });
}
export function catalogURL(filters: Record<string, string | number>) {
    const query = new URLSearchParams();
    for (const [key, value] of Object.entries(filters)) {
        if (value) query.set(key, String(value));
    }
    return '/catalog' + (query.size ? '?' + query.toString() : '');
}
export function money(value: string, currency: string) {
    if (!value) return '—';
    const [whole, fraction = ''] = value.split('.');
    const cents = fraction.replace(/0+$/, '').padEnd(2, '0');
    return (
        new Intl.NumberFormat('it-IT').format(BigInt(whole)) + ',' + cents + ' ' + (currency === 'EUR' ? '€' : currency)
    );
}
export const states: Record<string, string> = {
    active: 'Attivo',
    maintenance: 'In manutenzione',
    preparing: 'In preparazione',
    suspended: 'Sospeso',
    expired: 'Scaduto',
};
