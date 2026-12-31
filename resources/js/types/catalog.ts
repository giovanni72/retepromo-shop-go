import { interfaceText as t } from '../composables/interfaceText.ts';
import type { PhotoPresentation } from '../components/catalog/photos';

export type Status = 'draft' | 'published';

export type Choice = { path?: string; id: number; name: string; active: boolean };
export type PublicTaxonomy = {
    name: string;
    slug: string;
    description: string;
};
export type PublicBrand = PublicTaxonomy & {
    logo: string;
    logo_photo?: PhotoPresentation;
};
export type TaxonomyChoice = { name: string; slug: string; depth: number; parent_slug?: string };
export type NavigationPhoto = { image: string; photo?: PhotoPresentation };
export type MenuItem = {
    label: string;
    english: string;
    kind: 'categories' | 'brands' | 'link';
    slugs: string[];
    href: string;
    hidden: boolean;
};
export type StoreNavigation = {
    menu?: MenuItem[] | null;
    categories: TaxonomyChoice[];
    category_photos?: Record<string, NavigationPhoto>;
    brands: PublicBrand[];
    more_brands: boolean;
};
export type CatalogReferences = { categories: Choice[]; brands: Choice[]; taxClasses: Choice[] };
export type CatalogFilters = {
    q: string;
    product?: boolean;
    words?: boolean;
    size?: string;
    category: string;
    brand: string;
    available: boolean;
    color: string;
    view: 'grid' | 'list';
};
export type Swatch = { code: string; hex_codes: string[] | null; image: string };
export type OptionValue = { id: number; name: string; sort_order: number; swatch?: Swatch };
export type CatalogOption = {
    id: number;
    name: string;
    kind?: 'list' | 'color';
    colorPhotos?: Record<number, string>;
    sort_order: number;
    values: OptionValue[] | null;
};
export type Translation = {
    name: string;
    description: string;
    description_rich?: boolean;
    seo_title: string;
    seo_description: string;
};

export type Product = Translation & {
    promotion_enabled: boolean;
    promotion_mode: string;
    promotion_value: number;
    promotion_from: string;
    promotion_to: string;
    promotion_badge: boolean;
    promotion_stack: boolean;
    ean: string;
    location: string;
    weight: string | null;
    sort_order: number;
    best_seller: boolean;
    promo: boolean;
    related_mode: string;
    id: number;
    model: string;
    slug: string;
    price_cents: number;
    stock: number;
    manage_stock: boolean;
    status: Status;

    brand_id: number | null;
    tax_class_id: number | null;
    image_key: string | null;
    media_id: number | null;
    minimum_quantity: number;
    packs: number;
    stock_revision: number;
    revision: number;
};

export type Variant = {
    special_cents: number | null;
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
    per_page: number;
    from: number | null;
    to: number | null;
    total: number;
    prev_page_url: string | null;
    next_page_url: string | null;
};
export type Page<T> = PageInfo & { data: T[] };

export function formatLocale(code = 'it', fallback = 'it') {
    const base = fallback === 'en' ? 'en-GB' : 'it-IT';
    if (code === 'it') return 'it-IT';
    if (code === 'en') return 'en-GB';
    if (!/^[a-z]{2}(-[a-z]{2})?$/i.test(code)) return base;
    return Intl.NumberFormat.supportedLocalesOf([code])[0] ?? base;
}

const digits = new Map<string, Intl.NumberFormat>();
const formatters = new Map<string, Intl.NumberFormat>();

export function minorMoney(value: string | number, currency = 'EUR', locale = 'it-IT') {
    const cents = BigInt(value);
    const key = `${locale}:${currency}`;
    const stored = formatters.get(key);
    const formatter =
        stored ??
        new Intl.NumberFormat(locale, {
            style: 'currency',
            currency,
            minimumFractionDigits: 2,
            maximumFractionDigits: 2,
            currencyDisplay: currency === 'EUR' ? 'symbol' : 'code',
        });
    if (!stored) formatters.set(key, formatter);
    let decimals = digits.get(locale);
    if (!decimals) {
        decimals = new Intl.NumberFormat(locale, { minimumIntegerDigits: 2, useGrouping: false });
        digits.set(locale, decimals);
    }
    const fraction = decimals.format((cents < 0n ? -cents : cents) % 100n);
    return formatter
        .formatToParts(cents < 0n && cents > -100n ? -0 : cents / 100n)
        .map((part) => (part.type === 'fraction' ? fraction : part.value))
        .join('');
}
export const moneyInput = (cents: number) => `${Math.floor(cents / 100)},${String(cents % 100).padStart(2, '0')}`;

export const statuses = [
    {
        value: 'draft',
        get label() {
            return t('Bozza', 'Draft');
        },
    },
    {
        value: 'published',
        get label() {
            return t('Pubblicato', 'Published product');
        },
    },
];
export const choiceOptions = (choices: Choice[], empty = t('Nessuno', 'None')) => [
    { value: '', label: empty },
    ...choices.map((choice) => ({
        value: String(choice.id),
        label: `${choice.name}${choice.active ? '' : ' (' + t('inattivo', 'inactive') + ')'}`,
    })),
];

export type CatalogCard = {
    sale_bp: number;
    sale_range: boolean;
    original: number;
    original_net: number;
    net_cents: number;
    best_seller: boolean;
    promo: boolean;
    slug: string;
    name: string;
    image: string;
    photo?: PhotoPresentation;
    configured: boolean;
    available: boolean;
    price_cents: number;
    colors?: CardColor[] | null;
    color_count: number;
    model: string;
    summary: string;
    brand_name: string;
    brand_logo: string;
    brand_logo_photo?: PhotoPresentation;
    sizes?: { name: string; values: string[] } | null;
    tiers?: { quantity: number; net_cents: number; price_cents: number }[] | null;
};
export type CardColor = {
    value_id: number;
    position: number;
    name: string;
    name_en: string;
    swatch: Swatch | null;
    image: string;
    photo?: PhotoPresentation;
};
export type AttributeGroup = { id: number; name: string; name_en: string; sort_order: number };
export type AttributeDefinition = AttributeGroup & { group_id: number };
export type AttributeValue = { attribute_id: number; value: string; value_en: string; sort_order: number | null };
export type Specification = AttributeValue & {
    name: string;
    name_en: string;
    group_id: number;
    group_name: string;
    group_name_en: string;
};
export type ProductChoice = { id: number; name: string; model: string };
