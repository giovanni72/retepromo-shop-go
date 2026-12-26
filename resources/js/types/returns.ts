import type phrases from '../../translations/ui/returns.json';
export const stages: Record<string, keyof typeof phrases> = {
    new: 'Awaiting review',
    waiting: 'Waiting for customer',
    approved: 'Cancellation approved',
    receiving: 'Awaiting return',
    refund: 'To refund',
    pending: 'Refund in progress',
    review: 'Needs verification',
    closed: 'Closed',
    rejected: 'Rejected',
    withdrawn: 'Withdrawn',
};
export const kinds: Record<string, keyof typeof phrases> = {
    return: 'Return',
    cancel: 'Cancellation',
    damaged: 'Damaged item',
    missing: 'Missing item',
    support: 'Support',
    refund: 'Direct refund',
};
export const caseNumber = (id: number) => 'RES-' + String(id).padStart(4, '0');
export const finished = (stage: string) => ['closed', 'rejected', 'withdrawn'].includes(stage);
export type ReturnLine = {
    position: number;
    name: string;
    code: string;
    variant: string;
    reason: string;
    ordered: number;
    requested: number;
    approved: number;
    received: number;
    resell: number;
    managed: boolean;
    personalized: boolean;
    gross: number;
    tax: number;
    discount: number;
};
export type ReturnCase = {
    id: number;
    order_id: number;
    kind: string;
    stage: string;
    reason: string;
    items: ReturnLine[];
    physical: boolean;
    version: number;
    revision: number;
    created_at: string;
    updated_at: string;
    admin_id?: number;
};
export type ReturnEvent = {
    id: number;
    return_id: number;
    body: string;
    actor: string;
    internal: boolean;
    created_at: string;
    photo: boolean;
};
export type Balance = {
    paid: number;
    refunded: number;
    reserved: number;
    remaining: number;
    shipping: number;
    suggested: number;
    online: boolean;
    held: boolean;
    refunds?: {
        id: number;
        method: string;
        state: string;
        cents: number;
        shipping: number;
        reason: string;
        reference: string;
        paid_on: string;
        created_at: string;
        confirmed_at?: string;
    }[];
};
export type ReturnPanel = {
    cases: ReturnCase[];
    events: ReturnEvent[];
    available: number[];
    revision: number;
    balance: Balance;
    kinds: string[];
    reasons: string[];
    photos: boolean;
    partial: boolean;
    canOpen: boolean;
};
export type ReturnPolicy = {
    revision: number;
    enabled: boolean;
    cancel: boolean;
    photos: boolean;
    partial: boolean;
    notify: boolean;
    days: number;
    costs: string;
    address: string;
    instructions: string;
    reasons: string;
    recipients: string;
};
