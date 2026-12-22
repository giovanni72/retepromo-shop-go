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
