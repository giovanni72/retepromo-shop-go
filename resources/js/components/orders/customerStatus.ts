export const payments = {
    free: ['Nessun importo dovuto', 'Nothing to pay'],
    pending: ['Da pagare', 'Payment due'],
    bank: ['In attesa di bonifico', 'Awaiting bank transfer'],
    checking: ['Pagamento in verifica', 'Verifying payment'],
    pickup: ['Pagamento al ritiro', 'Pay on collection'],
    delivery: ['Pagamento alla consegna', 'Cash on delivery'],
    paid: ['Pagato', 'Paid'],
    refunding: ['Rimborso in verifica', 'Refund in progress'],
    refunded: ['Rimborsato', 'Refunded'],
} as const;

export const proofs = {
    to_prepare: ['In preparazione', 'Being prepared'],
    awaiting_confirmation: ['Da approvare', 'Approval required'],
    revision: ['Modifiche richieste', 'Changes requested'],
    confirmed: ['Approvata', 'Approved'],
    expired: ['Proposta scaduta', 'Proposal expired'],
} as const;

export type CustomerStatus = {
    customer_payment: keyof typeof payments;
    customer_proof?: keyof typeof proofs;
};

import type { Order } from '../../types/orders';

export function progress(order: Order, produced = false) {
    if (order.status === 'cancelled' || order.payment_status === 'refunded') return [];
    const pickup = order.snapshot.shipping.kind === 'pickup';
    const production = order.display_status?.production;
    const complete = order.display_status?.role === 'completed';
    const delivered = complete || order.fulfillment_status === 'delivered';
    const shipped = delivered || order.fulfillment_status === 'shipped';
    const preparing =
        shipped || production || order.fulfillment_status === 'preparing' || order.display_status?.role === 'preparing';
    const steps = [
        { label: ['Ricevuto', 'Received'], reached: true },
        { label: ['In lavorazione', 'Processing'], reached: preparing },
    ];
    if (
        production ||
        produced ||
        (!shipped && order.snapshot.lines.some((line) => line.prints?.length || line.personalized))
    )
        steps.push({ label: ['In produzione', 'In production'], reached: production || (produced && shipped) });
    steps.push(
        { label: pickup ? ['Ritiro in sede', 'Collection'] : ['Spedito', 'Shipped'], reached: shipped },
        { label: pickup ? ['Ritirato', 'Collected'] : ['Consegnato', 'Delivered'], reached: delivered },
    );
    return steps;
}
