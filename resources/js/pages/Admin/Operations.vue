<script setup lang="ts">
import FilterForm from '../../components/admin/FilterForm.vue';
import FilterActions from '../../components/admin/FilterActions.vue';
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';

import { Head } from '@inertiajs/vue3';
import PageHeader from '../../components/PageHeader.vue';
import { ref, watch } from 'vue';

import Card from '../../components/Card.vue';
import FormSelect from '../../components/FormSelect.vue';
import CatalogPager from '../../components/catalog/CatalogPager.vue';
import { useRegionalDate } from '../../composables/regionalDate';
import type { Page } from '../../types/catalog';

const tr = useInterfaceLanguage(messagesIT);
type Operation = {
    support?: { central_id: number; shop: string; session: string };
    role_change?: {
        name?: string;
        previous_name?: string;
        added?: string[];
        removed?: string[];
        assigned?: number;
        before?: number;
        after?: number;
        active?: boolean;
    };
    id: number;
    created_at: string;
    area: string;
    resource: string;
    resource_key: string;
    action: 'INSERT' | 'UPDATE' | 'DELETE';
    administrator_id: number | null;
};

const props = defineProps<{ events: Page<Operation>; area: string }>();
const title = tr('Registro operazioni', 'Operation log');
const date = useRegionalDate();
const area = ref(props.area);
watch(
    () => props.area,
    (value) => (area.value = value),
);
const areas = [
    { value: '', label: tr('All areas') },
    { value: 'orders', label: tr('Orders') },
    { value: 'catalog', label: tr('Catalogue') },
    { value: 'pages', label: tr('Content [2]') },
    { value: 'settings', label: tr('Settings') },
    { value: 'access', label: tr('Access') },
];
const accessEvents: Record<string, string> = {
    customer_assistance_start: tr('Assistenza cliente avviata', 'Customer support started'),
    customer_assistance_end: tr('Assistenza cliente terminata', 'Customer support ended'),
    admin_login: tr('Accesso effettuato', 'Signed in'),
    admin_logout: tr('Sessione terminata', 'Session ended'),
    admin_reset_link: tr('Email di recupero accodata', 'Recovery email queued'),
    admin_password_reset: tr('Password reimpostata via email', 'Password reset by email'),
    admin_assisted_reset: tr('Password reimpostata con codice di recupero', 'Password reset with a recovery code'),
};
const actions = {
    INSERT: tr('Creazione', 'Created'),
    UPDATE: tr('Modifica', 'Edit'),
    DELETE: tr('Eliminazione', 'Deletion'),
};
const resources: Record<string, string> = {
    users: tr('Amministratore', 'Administrator'),
    admin_roles: tr('Ruolo', 'Role'),
    suppliers: tr('Fornitori', 'Suppliers'),
    supplier_profiles: tr('Pianificazioni fornitori', 'Supplier schedules'),
    supplier_brands: tr('Marchi fornitori', 'Supplier brands'),
    supplier_links: tr('Collegamenti fornitori', 'Supplier links'),
    supplier_products: tr('Prodotti fornitori', 'Supplier products'),
    supplier_runs: tr('Lotti fornitori', 'Supplier batches'),
    catalog_products: tr('Prodotto', 'Product'),
    catalog_products_translations: tr('Traduzione prodotto', 'Product translation'),
    catalog_variants: tr('Variante', 'Variant'),
    catalog_categories: tr('Categoria', 'Category'),
    catalog_categories_translations: tr('Traduzione categoria', 'Category translation'),
    catalog_brands: tr('Marchio', 'Brand'),
    catalog_brands_translations: tr('Traduzione marchio', 'Brand translation'),
    catalog_options: tr('Opzione', 'Option'),
    catalog_option_values: tr('Valore opzione', 'Option value'),
    catalog_product_categories: tr('Categorie del prodotto', 'Product categories'),
    store_pages: tr('Pagina', 'Page'),
    store_page_roles: tr('Essential information'),
    information_templates: tr('Information templates'),
    store_seo: tr('Configurazione SEO', 'SEO configuration'),
    store_home_banners: 'Banner',
    store_home_versions: 'Home page',
    shop_orders: tr('Ordine', 'Order'),
    shop_order_events: tr('Evento ordine', 'Order event'),
    shop_order_status_history: tr('Stato dell’ordine', 'Status of the order'),
    shop_order_commercial_history: tr('Revisione ordine', 'Order revision'),
    shop_payment_attempts: tr('Pagamento dell’ordine', 'Order payment'),
    shop_payment_refunds: tr('Rimborso del pagamento', 'Payment refund'),
    shop_order_statuses: tr('Configurazione stato ordine', 'Order status configuration'),
    shop_coupons: tr('Coupon', 'Coupon'),
    shop_checkout_methods: tr('Spedizione o pagamento', 'Shipping or payment'),
    shop_checkout_settings: tr('Impostazioni di checkout', 'Checkout configuration'),
    store_identity: tr('Configurazione vetrina', 'Storefront configuration'),
    store_regional_settings: tr('Impostazioni data e ora', 'Date and time settings'),
    store_email_template: tr('Template email', 'Email template'),
    store_smtp_settings: tr('Impostazioni SMTP', 'SMTP settings'),
    customer_field_policy: tr('Campi cliente', 'Customer form fields'),
    customer_registration_settings: tr('Registrazione clienti', 'Customer registration'),
    catalog_tax_settings: tr('Impostazioni fiscali', 'Tax settings'),
    catalog_tax_rates: tr('Aliquota', 'Tax rate'),
    catalog_tax_classes: tr('Classe fiscale', 'Tax class'),
    catalog_tax_rules: tr('Regola fiscale per paese', 'Tax rule by country'),
    catalog_tax_zones: tr('Zona fiscale', 'Tax zone'),
    catalog_tax_zone_countries: tr('Destinazioni della zona fiscale', 'Tax zone destinations'),
    catalog_tax_zone_rules: tr('Regole della zona fiscale', 'Tax zone rules'),
};

const listProps = ['events', 'area'];
</script>

<template>
    <Head :title="title" />
    <PageHeader :title="title" :description="tr('Changes made by administrators, filterable by area.')" />
    <Card>
        <FilterForm
            action="/admin/operations"
            class="flex flex-wrap items-end gap-3"
            :only="listProps"
            v-slot="actions"
        >
            <FormSelect id="operations-area" v-model="area" name="area" label="Area" :options="areas" />
            <FilterActions v-bind="actions" />
        </FilterForm>
    </Card>
    <Card :title="tr('Recorded operations')" icon="list">
        <p v-if="!events.data.length" class="text-sm text-zinc-600">{{ tr('No operation for this selection.') }}</p>
        <ol v-else class="divide-y divide-zinc-100" :aria-label="tr('Recorded operations')">
            <li
                v-for="event in events.data"
                :key="event.id"
                class="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1 py-3 text-sm first:pt-0"
            >
                <div>
                    <p class="font-semibold text-zinc-900">
                        <template v-if="accessEvents[event.resource]">{{ accessEvents[event.resource] }}</template>
                        <template v-else>
                            {{ actions[event.action] }} · {{ resources[event.resource] ?? event.resource }} #{{
                                event.resource_key
                            }}
                        </template>
                    </p>
                    <p class="mt-1 text-zinc-600">
                        <template v-if="event.resource.startsWith('customer_assistance_')">
                            {{ tr('Customer #') }}{{ event.resource_key }} {{ tr('- Administrator #')
                            }}{{ event.administrator_id }}
                        </template>
                        <template v-else-if="accessEvents[event.resource]"
                            >{{ tr('Administrator account #') }}{{ event.resource_key }}</template
                        >
                        <template v-else>{{
                            event.administrator_id
                                ? tr('Amministratore', 'Administrator') + ' #' + event.administrator_id
                                : tr('System')
                        }}</template>
                    </p>
                    <p v-if="event.support" class="text-sm">
                        {{ tr('Central assistance #') }}{{ event.support.central_id }} {{ tr('· Shop') }}
                        {{ event.support.shop }} {{ tr('· Session') }} {{ event.support.session }}
                    </p>
                    <div v-if="event.role_change" class="mt-1 text-sm">
                        <template v-if="event.resource === 'admin_roles'">
                            <p>
                                <span
                                    v-if="
                                        event.role_change.previous_name &&
                                        event.role_change.previous_name !== event.role_change.name
                                    "
                                    >{{ event.role_change.previous_name }} → </span
                                >{{ event.role_change.name }} · {{ event.role_change.assigned }} account
                            </p>
                            <p v-if="event.role_change.added?.length">
                                {{ tr('Additions ·') }} {{ event.role_change.added.join(', ') }}
                            </p>
                            <p v-if="event.role_change.removed?.length">
                                {{ tr('Removed ·') }} {{ event.role_change.removed.join(', ') }}
                            </p>
                        </template>
                        <p v-else>
                            {{ tr('Role') }} {{ event.role_change.before ?? '—' }} →
                            {{ event.role_change.after ?? '—' }} ·
                            {{ event.role_change.active ? tr('Active') : tr('Inactive') }}
                        </p>
                    </div>
                </div>
                <p class="tabular-nums text-zinc-600">
                    #{{ event.id }} · <time :datetime="event.created_at">{{ date(event.created_at) }}</time>
                </p>
            </li>
        </ol>
        <CatalogPager :only="listProps" :page="events" :label="tr('Operations log pages')" />
    </Card>
</template>
