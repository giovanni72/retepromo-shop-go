import type { IconName } from '../icons';
export const sections: { id: string; label: string; icon?: IconName; fields: string[] }[] = [
    {
        id: 'general',
        label: 'Generale',
        icon: 'box',
        fields: ['name', 'description', 'model', 'slug', 'seo_title', 'seo_description'],
    },
    {
        id: 'commerce',
        label: 'Prezzo e disponibilità',
        icon: 'tag',
        fields: [
            'price',
            'price_mode',
            'currency',
            'stock',
            'manage_stock',
            'minimum_quantity',
            'packs',
            'tax_class_id',
        ],
    },
    {
        id: 'organization',
        label: 'Organizzazione',
        icon: 'settings',
        fields: ['status', 'category_id', 'category_ids', 'brand_id'],
    },
    { id: 'image', label: 'Immagini', icon: 'image', fields: ['image_key', 'gallery'] },
    { id: 'variants', label: 'Opzioni e varianti', icon: 'cart', fields: ['option_ids'] },
    { id: 'attributes', label: 'Specifiche', fields: ['attributes'] },
    { id: 'related', label: 'Correlati', fields: ['related_mode', 'related_ids'] },
    { id: 'english', label: 'Traduzione inglese', icon: 'pencil', fields: ['english'] },
    { id: 'delete', label: 'Eliminazione', fields: [] },
];
