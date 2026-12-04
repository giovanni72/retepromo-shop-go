export type CustomerType = 'private' | 'business';

export type CustomerField = {
    name: string;
    label: string;
    label_en: string;
    maxLength: number;
    autocomplete: string;
    locked: boolean;
};

export type CustomerFieldModes = Record<string, string>;

export type CustomerFieldChoices = Record<CustomerType, CustomerFieldModes>;

export type CustomerFieldSettings = {
    fields: CustomerField[];
    modes: CustomerFieldModes;
    countries: string[];
    requiredCountries: Record<string, string[]>;
};

export const customerTypes: { value: CustomerType; label: string }[] = [
    { value: 'private', label: 'Privato' },
    { value: 'business', label: 'Azienda' },
];
