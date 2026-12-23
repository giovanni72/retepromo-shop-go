import { interfaceLocale, interfaceText as t } from '../composables/interfaceText.ts';
import { freeShippingKind } from './cart';
import { moneyInput } from './catalog';

export type CheckoutMethod = {
    id: number;
    name: string;
    name_en: string;
    kind: string;
    instructions: string;
    instructions_en: string;
    active: boolean;
    sort_order: number;
    delivery_days: number | null;
    fee_kind: string;
    fee_value: number;
    threshold_cents: number;
    tax_class_id: number | null;
    initial_status_id: number | null;
    bank_beneficiary: string;
    bank_iban: string;
    bank_bic: string;
    provider_id: string | null;
    countries: string[] | null;
};
export type MethodRevisions = { shipping_revision: number; payment_revision: number };
export type MethodSettings = { currency: string; price_mode: string; revision: number };

export const methodKinds = [
    {
        value: 'courier',
        get label() {
            return t('Corriere', 'Carrier');
        },
    },
    {
        value: 'pickup',
        get label() {
            return t('Ritiro', 'Pickup');
        },
    },
    {
        value: freeShippingKind,
        get label() {
            return t('Spedizione gratuita', 'Free shipping');
        },
    },
    {
        value: 'bank_transfer',
        get label() {
            return t('Bonifico bancario', 'Bank transfer');
        },
    },
    {
        value: 'cash_on_delivery',
        get label() {
            return t('Contrassegno', 'Cash on delivery payment');
        },
    },
];

const base = {
    name: '',
    name_en: '',
    kind: 'courier',
    instructions: '',
    instructions_en: '',
    active: false,
    sort_order: 0 as number | null,
    delivery_days: null as number | null,
    fee_kind: 'fixed',
    fee: '0,00',
    threshold: '0,00',
    tax_class_id: null as number | null,
    initial_status_id: null as number | null,
    bank_beneficiary: '',
    bank_iban: '',
    bank_bic: '',
};
export function methodSnapshot(settings: MethodSettings, revisions: MethodRevisions, method?: CheckoutMethod) {
    return {
        ...base,
        ...revisions,
        currency: settings.currency,
        price_mode: settings.price_mode,
        ...(method
            ? {
                  name: method.name,
                  name_en: method.name_en,
                  kind: method.kind,
                  instructions: method.instructions,
                  instructions_en: method.instructions_en,
                  active: method.active,
                  sort_order: method.sort_order,
                  delivery_days: method.delivery_days,
                  fee_kind: method.fee_kind,
                  fee: moneyInput(method.fee_value),
                  threshold: moneyInput(method.threshold_cents),
                  tax_class_id: method.tax_class_id,
                  initial_status_id: method.initial_status_id,
                  bank_beneficiary: method.bank_beneficiary,
                  bank_iban: method.bank_iban,
                  bank_bic: method.bank_bic,
              }
            : {}),
        countries: [...(method?.countries ?? [])],
    };
}

export type MethodDraft = ReturnType<typeof methodSnapshot>;

export const countryLabel = (code: string) =>
    new Intl.DisplayNames(interfaceLocale(), { type: 'region' }).of(code) ?? code;
export const countryOptions = (codes: string[]) =>
    codes
        .map((value) => ({ value, label: countryLabel(value) }))
        .sort((a, b) => a.label.localeCompare(b.label, interfaceLocale()));
