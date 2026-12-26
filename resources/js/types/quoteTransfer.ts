export type QuoteOption = {
    allows_upload: boolean;
    combination_id: number;
    position_id: number;
    position_image: string;
    position: string;
    technique: string;
    net: string;
    a3_net: string | null;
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
    goods_net: string;
    goods_gross: string;
    options: QuoteOption[];
};
export type TransferPrint = { id: number; a3: boolean; positionId: number; technique: string; position: string };
export type QuoteTransfer = {
    amounts: Record<number, number>;
    color: number;
    supply: 'plain' | 'printed' | '';
    prints: TransferPrint[];
    step: 'supply' | 'quantity' | 'print' | 'review';
};
export type AssistedReview = {
    host: HTMLElement;
    draft: QuoteTransfer;
    revision: string;
    gross: string;
    currency: string;
    refresh: () => void;
};
export type ClassicQuote = {
    review: (data: AssistedReview | null) => void;
    read: () => QuoteTransfer | null;
    apply: (draft: QuoteTransfer) => void;
};
export function transferPrint(option: QuoteOption, a3: boolean): TransferPrint {
    return {
        id: option.combination_id,
        a3,
        positionId: option.position_id,
        technique: option.technique,
        position: option.position,
    };
}
export function classicSelections(prints: TransferPrint[]) {
    return Object.fromEntries(prints.map(({ positionId, id, a3 }) => [positionId, { id, a3 }]));
}
