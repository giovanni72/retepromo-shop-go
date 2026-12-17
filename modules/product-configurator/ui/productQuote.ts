import type { CatalogOption } from '@/types/catalog';

export type QuoteAxis = CatalogOption & { position: number };
export type QuoteVariant = { id: number; sku: string; value_ids: number[]; available: boolean };
export type ConfiguratorData = {
    quantity_layout?: 'swatches' | 'table';
    stock_by_variant?: Record<number, number>;
    in_cart_by_variant?: Record<number, number>;
    minimum: number | null;
    sample_sku: string;
    examples: { quantity: number; neutral: number; printed: number | null; technique?: string; position?: string }[];
};
export type QuoteLine = { variant_id: number; quantity: number };
export type QuoteOption = {
    allows_upload: boolean;
    combination_id: number;
    position_id: number;
    position_image: string;
    position: string;
    technique: string;
    gross: string;
    a3_gross: string | null;
    setup_gross: string;
    guaranteed: boolean;
};
export type QuotePrices = {
    revision: string;
    rules_version: number;
    artwork_required: boolean;
    quantity: number;
    currency: string;
    goods_gross: string;
    options: QuoteOption[];
};
export type ProductQuote = {
    revision: string;
    lines: QuoteLine[];
    prints: { combination_id: number; format: 'A3' | 'A4' | null }[];
    currency: string;
    quantity: number;
    goodsGross: string;
    printGross: string;
    totalGross: string;
};
