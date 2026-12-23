import { interfaceText as t } from './interfaceText.ts';
import { onMounted, onBeforeUnmount, watch, type Ref } from 'vue';
import type { TabItem } from '../components/tabs';
export const sections: (TabItem & { fields: string[] })[] = [
    {
        id: 'general',
        get label() {
            return t('Generale', 'General');
        },
        icon: 'box',
        fields: ['name', 'description', 'model', 'ean', 'weight', 'location', 'slug', 'seo_title', 'seo_description'],
    },
    {
        id: 'commerce',
        get label() {
            return t('Prezzo e disponibilità', 'Price and availability');
        },
        icon: 'tag',
        fields: [
            'price',
            'price_mode',
            'currency',
            'stock',
            'promotion',
            'manage_stock',
            'minimum_quantity',
            'packs',
            'tax_class_id',
            'printing',
        ],
    },
    {
        id: 'organization',
        get label() {
            return t('Organizzazione', 'Organization');
        },
        icon: 'settings',
        fields: ['sort_order', 'best_seller', 'promo', 'status', 'category_id', 'category_ids', 'brand_id'],
    },
    {
        id: 'image',
        get label() {
            return t('Immagini', 'Images');
        },
        icon: 'image',
        fields: ['image_key', 'gallery'],
    },
    {
        id: 'options',
        get label() {
            return t('Opzioni', 'Options');
        },
        icon: 'sliders',
        fields: ['option_ids'],
    },
    {
        id: 'variants',
        get label() {
            return t('Varianti', 'Variants');
        },
        icon: 'cart',
        fields: ['variants'],
    },
    {
        id: 'attributes',
        get label() {
            return t('Specifiche', 'Specifications');
        },
        fields: ['attributes'],
    },
    {
        id: 'related',
        get label() {
            return t('Correlati', 'Related');
        },
        fields: ['related_mode', 'related_ids'],
    },
    {
        id: 'english',
        get label() {
            return t('Traduzioni', 'Translations');
        },
        icon: 'pencil',
        fields: ['english', 'translations'],
    },
    {
        id: 'delete',
        get label() {
            return t('Eliminazione', 'Deletion');
        },
        fields: [],
    },
];

export function fieldBelongsTo(field: string, name: string) {
    return field === name || field.startsWith(`${name}.`);
}

export function sectionHasErrors(fields: string[], validation: Record<string, string | undefined>) {
    return Object.entries(validation).some(
        ([field, message]) => message && fields.some((name) => fieldBelongsTo(field, name)),
    );
}

export function useProductTabs(
    tabs: Ref<TabItem[]>,
    activeTab: Ref<string>,
    enhanced: Ref<boolean>,
    editorPath: string,
) {
    function openTabFromHash() {
        const section = tabs.value.find(({ id }) => window.location.hash === `#panel-${id}`);
        if (section) activeTab.value = section.id;
    }

    function rememberTab() {
        const hash = `#panel-${activeTab.value}`;
        if (window.location.pathname === editorPath && window.location.hash !== hash) {
            window.history.replaceState(window.history.state, '', hash);
        }
    }

    onMounted(() => {
        enhanced.value = true;
        openTabFromHash();
        window.addEventListener('hashchange', openTabFromHash);
    });
    onBeforeUnmount(() => window.removeEventListener('hashchange', openTabFromHash));
    watch(activeTab, rememberTab, { flush: 'post' });
    return rememberTab;
}
