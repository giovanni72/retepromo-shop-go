import { interfaceText as t } from '../../composables/interfaceText.ts';
import type { Order, OrderStatus } from '@/types/orders';
import type { Mockup } from '@/types/mockups';

export type StatusOrder = Pick<
    Order,
    | 'id'
    | 'status'
    | 'reference'
    | 'payment_status'
    | 'display_status'
    | 'fulfillment_status'
    | 'gross_cents'
    | 'tracking_revision'
    | 'commercial_revision'
    | 'status_revision'
> & {
    payment_kind: string;
    pickup_order: boolean;
    mockup_state?: Mockup['state'];
    refund_hold?: boolean;
    can_refund?: boolean;
    can_cancel_online?: boolean;
};
export type OrderRules = Record<
    | 'bank_shipping'
    | 'cod_shipping'
    | 'mockup_shipping'
    | 'bank_production'
    | 'cod_production'
    | 'online_production'
    | 'mockup_production'
    | 'tracking_required',
    boolean
>;

export function statusName(status: Pick<OrderStatus, 'role' | 'name_it'>, pickup: boolean) {
    if (pickup && status.role === 'shipped') return t('Pronto per il ritiro', 'Ready for collection');
    if (pickup && status.role === 'delivered') return t('Ritirato', 'Collected');
    return status.name_it;
}

export function statusOptions(
    order: StatusOrder,
    statuses: OrderStatus[],
    rules: OrderRules,
    allowed: (permission: string) => boolean,
    canOverride: boolean,
) {
    const online = order.payment_kind === 'online_checkout';
    const pending = order.payment_status === 'pending';
    const due = pending && order.gross_cents !== '0';
    const early = ['pending', 'preparing'].includes(order.fulfillment_status);
    const mockup = order.mockup_state && !['none', 'confirmed'].includes(order.mockup_state);
    function reason(s: OrderStatus) {
        if (s.id === order.display_status.id) return t('Stato attuale', 'Current status');
        if (order.status === 'cancelled' || order.display_status.role === 'completed')
            return t('Ordine chiuso', 'Order closed');
        if (s.role === 'refunded') {
            if (pending) return t('Nessun incasso', 'No payment received');
            if (!online) return t('Incasso manuale', 'Manual payment');
            if (!early || order.can_refund === false || order.refund_hold)
                return t('Rimborso non disponibile', 'Refund unavailable');
            return allowed('payments.refund') ? '' : t('Permesso rimborsi richiesto', 'Refund permission required');
        }
        if (s.role === 'cancelled') {
            if (!early) return t('Già spedito', 'Already shipped');
            if (!pending) return t('Pagamento già registrato', 'Payment already recorded');
            if (online && order.can_cancel_online === false) return t('Verifica il pagamento', 'Check the payment');
            return allowed(online ? 'payments.manage' : 'orders.write')
                ? ''
                : t('Permesso di annullamento richiesto', 'Cancellation permission required');
        }
        if (!allowed('orders.status')) return t('Permesso di modifica richiesto', 'Edit permission required');
        if (s.role === 'completed') {
            if (order.fulfillment_status !== 'delivered')
                return t('Prima registra la consegna', 'Record the delivery first');
            return due ? t('Prima registra l’incasso', 'Record the payment first') : '';
        }
        if (s.role === 'delivered')
            return order.fulfillment_status === 'shipped'
                ? ''
                : order.pickup_order
                  ? t('Prima indica che è pronto per il ritiro', 'Mark as ready for collection first')
                  : t('Prima registra la spedizione', 'Record the shipment first');
        if (!early) return t('Già spedito', 'Already shipped');
        if (s.role === 'awaiting' && !pending) return t('Incasso registrato', 'Payment recorded');
        if (s.role === 'shipped') {
            if (order.fulfillment_status !== 'preparing')
                return t('Prima avvia la lavorazione', 'Start processing first');
            if (online && pending) return t('Pagamento online in attesa', 'Online payment pending');
            if (order.refund_hold) return t('Rimborso in verifica', 'Refund under review');
            if (!canOverride) {
                if (mockup && rules.mockup_shipping) return t('Mockup da confermare', 'Mockup awaiting approval');
                if (due && (order.payment_kind === 'bank_transfer' ? rules.bank_shipping : rules.cod_shipping))
                    return t('Prima registra l’incasso', 'Record the payment first');
            }
        }
        if (s.production && !canOverride) {
            if (mockup && rules.mockup_production) return t('Mockup da confermare', 'Mockup awaiting approval');
            if (
                due &&
                (online
                    ? rules.online_production
                    : order.payment_kind === 'bank_transfer'
                      ? rules.bank_production
                      : rules.cod_production)
            )
                return t('Prima registra l’incasso', 'Record the payment first');
        }
        return '';
    }
    return statuses
        .filter(
            (s) =>
                !s.disabled && s.name_it.trim().toLowerCase() !== 'pagato' && s.name_en.trim().toLowerCase() !== 'paid',
        )
        .map((s) => ({ status: s, reason: reason(s) }));
}
