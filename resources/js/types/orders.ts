import type { ConfigurationLine } from './cart';
export type Totals = { net: string; tax: string; gross: string };
export type BankDetails = { beneficiary: string; iban: string; bic: string };
type Method = {
    name: string;
    name_en?: string;
    instructions: string;
    instructions_en?: string;
    fee: Totals;
    kind: string;
    bank?: BankDetails;
};
export type OrderSnapshot = {
    locale?: import('../composables/storeLanguage').StoreLocale;
    group_name?: string;
    checkout_details?: { contact?: Record<string, string> };
    currency: string;
    name: string;
    email: string;
    lines: (ConfigurationLine & {
        id: number;
        name: string;
        name_en?: string;
        code: string;
        image?: string;
        quantity: number;
        unit_cents: number;
        rate_name: string;
        totals: Totals;
    })[];
    shipping: Method;
    payment: Method;
    totals: Totals;
    address: Record<string, string>;
    billing?: Record<string, string>;
    coupon?: { code: string; discount: string };
};
export type Order = {
    currency: string;
    id: number;
    reference: string;
    status: 'placed' | 'cancelled';
    payment_status: 'pending' | 'paid' | 'refunded';
    fulfillment_status: 'pending' | 'preparing' | 'shipped' | 'delivered';
    display_status: OrderStatus;
    status_revision: number;
    commercial_revision: number;
    tracking_code: string;
    tracking_carrier: string;
    tracking_url: string;
    tracking_revision: number;
    gross_cents: string;
    paid_at?: string;
    created_at: string;
    snapshot: OrderSnapshot;
};
export type OrderStatus = {
    production: boolean;
    lock_edits: boolean;
    description: string;
    disabled: boolean;
    hidden: boolean;
    is_default: boolean;
    notify: boolean;
    subject_it: string;
    subject_en: string;
    body_it: string;
    body_en: string;
    icon: string;
    show_summary: boolean;
    show_tracking: boolean;
    id: number;
    name_it: string;
    name_en: string;
    color: string;
    role: 'custom' | 'awaiting' | 'preparing' | 'shipped' | 'delivered' | 'cancelled' | 'refunded' | 'completed';
    sort_order: number;
    revision: number;
};
export const statusRoles: Record<OrderStatus['role'], string> = {
    custom: 'Personalizzato',
    awaiting: 'Attesa pagamento',
    preparing: 'Preparazione',
    shipped: 'Spedizione',
    delivered: 'Consegna',
    cancelled: 'Annullamento',
    refunded: 'Rimborso',
    completed: 'Chiusura operativa',
};
export const orderStatus = { placed: 'Confermato', cancelled: 'Annullato' };
export type OnlinePayment = {
    provider_id: string;
    state: 'creating' | 'open' | 'processing' | 'paid' | 'expired' | 'review';
    expires_at: string;
    cancel_requested_at: string | null;
};
export type OnlineRefund = { state: 'queued' | 'pending' | 'succeeded' | 'failed' | 'review' };
export const onlineRefundStatus: Record<OnlineRefund['state'], string> = {
    queued: 'Rimborso in verifica',
    pending: 'Rimborso in elaborazione',
    succeeded: 'Rimborso integrale confermato',
    failed: 'Rimborso non riuscito',
    review: 'Rimborso da verificare',
};
export const onlinePaymentStatus: Record<OnlinePayment['state'], string> = {
    creating: 'Sessione da aprire',
    open: 'In attesa di pagamento',
    processing: 'Verifica del pagamento in corso',
    paid: 'Pagamento confermato',
    expired: 'Sessione scaduta',
    review: 'Pagamento da verificare',
};
export const paymentStatus = { pending: 'Da pagare', paid: 'Pagato', refunded: 'Rimborsato' };
export function adminPaymentLabel(order: Pick<Order, 'status' | 'payment_status' | 'gross_cents'>, kind?: string) {
    if (order.payment_status !== 'pending') return paymentStatus[order.payment_status];
    if (order.status === 'cancelled' || order.gross_cents === '0') return 'Nessun importo dovuto';
    return kind === 'cash_on_delivery' ? 'Contrassegno da incassare' : paymentStatus.pending;
}

export const fulfillmentStatus = {
    pending: 'Da evadere',
    preparing: 'In preparazione',
    shipped: 'Spedito',
    delivered: 'Consegnato',
};
export const englishOrderStatus = { placed: 'Confirmed', cancelled: 'Cancelled' };
export const englishPaymentStatus = {
    pending: 'Awaiting payment',
    paid: 'Paid',
    refunded: 'Refunded',
};
export const englishFulfillmentStatus = {
    pending: 'Awaiting fulfilment',
    preparing: 'Preparing',
    shipped: 'Shipped',
    delivered: 'Delivered',
};
export const englishOnlinePaymentStatus: Record<OnlinePayment['state'], string> = {
    creating: 'Ready to start payment',
    open: 'Awaiting payment',
    processing: 'Verifying payment',
    paid: 'Payment confirmed',
    expired: 'Payment session expired',
    review: 'Payment under review',
};
export const englishOnlineRefundStatus: Record<OnlineRefund['state'], string> = {
    queued: 'Refund under review',
    pending: 'Refund in progress',
    succeeded: 'Full refund confirmed',
    failed: 'Refund failed',
    review: 'Refund requires review',
};
