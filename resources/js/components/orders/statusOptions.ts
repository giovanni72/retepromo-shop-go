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
        if (s.id === order.display_status.id) return 'Stato attuale';
        if (order.status === 'cancelled' || order.display_status.role === 'completed') return 'Ordine chiuso';
        if (s.role === 'refunded') {
            if (pending) return 'Nessun incasso';
            if (!online) return 'Incasso manuale';
            if (!early || order.can_refund === false || order.refund_hold) return 'Rimborso non disponibile';
            return allowed('payments.refund') ? '' : 'Permesso rimborsi richiesto';
        }
        if (s.role === 'cancelled') {
            if (!early) return 'Già spedito';
            if (!pending) return 'Pagamento già registrato';
            if (online && order.can_cancel_online === false) return 'Verifica il pagamento';
            return allowed(online ? 'payments.manage' : 'orders.write') ? '' : 'Permesso di annullamento richiesto';
        }
        if (!allowed('orders.status')) return 'Permesso di modifica richiesto';
        if (s.role === 'completed') {
            if (order.fulfillment_status !== 'delivered') return 'Prima registra la consegna';
            return due ? 'Prima registra l’incasso' : '';
        }
        if (s.role === 'delivered') return order.fulfillment_status === 'shipped' ? '' : 'Prima registra la spedizione';
        if (!early) return 'Già spedito';
        if (s.role === 'awaiting' && !pending) return 'Incasso registrato';
        if (s.role === 'shipped') {
            if (order.fulfillment_status !== 'preparing') return 'Prima avvia la lavorazione';
            if (online && pending) return 'Pagamento online in attesa';
            if (order.refund_hold) return 'Rimborso in verifica';
            if (!canOverride) {
                if (mockup && rules.mockup_shipping) return 'Mockup da confermare';
                if (due && (order.payment_kind === 'bank_transfer' ? rules.bank_shipping : rules.cod_shipping))
                    return 'Prima registra l’incasso';
            }
        }
        if (s.production && !canOverride) {
            if (mockup && rules.mockup_production) return 'Mockup da confermare';
            if (
                due &&
                (online
                    ? rules.online_production
                    : order.payment_kind === 'bank_transfer'
                      ? rules.bank_production
                      : rules.cod_production)
            )
                return 'Prima registra l’incasso';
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
