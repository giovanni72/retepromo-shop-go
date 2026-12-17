import type { Variant } from '../../types/catalog';

type VariantInput = Pick<Variant, 'id' | 'revision' | 'sku' | 'value_ids' | 'stock' | 'active'> & {
    image_key: string;
    price: string;
    special_price?: string;
};

export function variantRow(variant?: VariantInput, key = 0) {
    const data = {
        id: variant?.id ?? 0,
        revision: variant?.revision ?? 0,
        value_ids: [...(variant?.value_ids ?? [])],
        sku: variant?.sku ?? '',
        image_key: variant?.image_key ?? '',
        special_price: variant?.special_price ?? '',
        price: variant?.price ?? '0,00',
        stock: (variant?.stock ?? 0) as number | null,
        active: variant?.active ?? true,
        remove: false,
    };
    return { ...data, key: variant?.id ?? key, original: variant ? { ...data, value_ids: [...data.value_ids] } : null };
}
export type VariantRow = ReturnType<typeof variantRow>;
export function changedVariant(row: VariantRow, manageStock: boolean) {
    const saved = row.original;
    return (
        !saved ||
        row.remove ||
        row.sku !== saved.sku ||
        row.price !== saved.price ||
        row.special_price !== saved.special_price ||
        (manageStock && row.stock !== saved.stock) ||
        row.active !== saved.active ||
        row.image_key !== saved.image_key ||
        row.value_ids.length !== saved.value_ids.length ||
        row.value_ids.some((id, i) => id !== saved.value_ids[i])
    );
}
export function variantChanges(rows: VariantRow[], manageStock: boolean) {
    return rows
        .filter((row) => changedVariant(row, manageStock))
        .map(({ key: _key, original, ...data }) => {
            if (data.remove) return { id: data.id, revision: data.revision, remove: true };
            const { stock, image_key, special_price, ...fields } = data;
            const validStock = stock !== null && Number.isInteger(stock) && stock >= 0 && stock <= 999999;
            return {
                ...fields,
                ...(special_price !== (original?.special_price ?? '') ? { special_price } : {}),
                ...(image_key !== original?.image_key ? { image_key } : {}),
                ...(manageStock ? { stock: validStock ? stock : null } : {}),
            };
        });
}
