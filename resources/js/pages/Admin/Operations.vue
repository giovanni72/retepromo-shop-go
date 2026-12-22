<script setup lang="ts">
import { Form, Head } from '@inertiajs/vue3';
import PageHeader from '../../components/PageHeader.vue';
import { ref, watch } from 'vue';

import Button from '../../components/Button.vue';
import Card from '../../components/Card.vue';
import FormSelect from '../../components/FormSelect.vue';
import CatalogPager from '../../components/catalog/CatalogPager.vue';
import { useRegionalDate } from '../../composables/regionalDate';
import type { Page } from '../../types/catalog';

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
const title = 'Registro operazioni';
const date = useRegionalDate();
const area = ref(props.area);
watch(
    () => props.area,
    (value) => (area.value = value),
);
const areas = [
    { value: '', label: 'Tutte le aree' },
    { value: 'orders', label: 'Ordini' },
    { value: 'catalog', label: 'Catalogo' },
    { value: 'pages', label: 'Contenuti' },
    { value: 'settings', label: 'Impostazioni' },
    { value: 'access', label: 'Accessi' },
];
const accessEvents: Record<string, string> = {
    customer_assistance_start: 'Assistenza cliente avviata',
    customer_assistance_end: 'Assistenza cliente terminata',
    admin_login: 'Accesso effettuato',
    admin_logout: 'Sessione terminata',
    admin_reset_link: 'Email di recupero accodata',
    admin_password_reset: 'Password reimpostata via email',
    admin_assisted_reset: 'Password reimpostata con codice di recupero',
};
const actions = { INSERT: 'Creazione', UPDATE: 'Modifica', DELETE: 'Eliminazione' };
const resources: Record<string, string> = {
    users: 'Amministratore',
    admin_roles: 'Ruolo',
    catalog_products: 'Prodotto',
    catalog_products_translations: 'Traduzione prodotto',
    catalog_variants: 'Variante',
    catalog_categories: 'Categoria',
    catalog_categories_translations: 'Traduzione categoria',
    catalog_brands: 'Marchio',
    catalog_brands_translations: 'Traduzione marchio',
    catalog_options: 'Opzione',
    catalog_option_values: 'Valore opzione',
    catalog_product_categories: 'Categorie del prodotto',
    store_pages: 'Pagina',
    store_seo: 'Configurazione SEO',
    store_home_banners: 'Banner',
    shop_orders: 'Ordine',
    shop_order_events: 'Evento ordine',
    shop_order_status_history: 'Stato dell’ordine',
    shop_order_commercial_history: 'Revisione ordine',
    shop_payment_attempts: 'Pagamento dell’ordine',
    shop_payment_refunds: 'Rimborso del pagamento',
    shop_order_statuses: 'Configurazione stato ordine',
    shop_coupons: 'Coupon',
    shop_checkout_methods: 'Spedizione o pagamento',
    shop_checkout_settings: 'Impostazioni di checkout',
    store_identity: 'Configurazione vetrina',
    store_regional_settings: 'Impostazioni data e ora',
    store_email_template: 'Template email',
    store_smtp_settings: 'Impostazioni SMTP',
    customer_field_policy: 'Campi cliente',
    customer_registration_settings: 'Registrazione clienti',
    catalog_tax_settings: 'Impostazioni fiscali',
    catalog_tax_rates: 'Aliquota',
    catalog_tax_classes: 'Classe fiscale',
    catalog_tax_rules: 'Regola fiscale per paese',
    catalog_tax_zones: 'Zona fiscale',
    catalog_tax_zone_countries: 'Destinazioni della zona fiscale',
    catalog_tax_zone_rules: 'Regole della zona fiscale',
};
</script>

<template>
    <Head :title="title" />
    <PageHeader :title="title" description="Modifiche eseguite dagli amministratori, filtrabili per area." />
    <Card>
        <Form action="/admin/operations" method="get" class="flex flex-wrap items-end gap-3" v-slot="{ processing }">
            <FormSelect id="operations-area" v-model="area" name="area" label="Area" :options="areas" />
            <Button type="submit" :disabled="processing">Filtra</Button>
        </Form>
    </Card>
    <Card title="Operazioni registrate" icon="list">
        <p v-if="!events.data.length" class="text-sm text-zinc-600">Nessuna operazione per questa selezione.</p>
        <ol v-else class="divide-y divide-zinc-100" aria-label="Operazioni registrate">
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
                            Cliente #{{ event.resource_key }} · Amministratore #{{ event.administrator_id }}
                        </template>
                        <template v-else-if="accessEvents[event.resource]"
                            >Account amministratore #{{ event.resource_key }}</template
                        >
                        <template v-else>{{
                            event.administrator_id ? 'Amministratore #' + event.administrator_id : 'Sistema'
                        }}</template>
                    </p>
                    <p v-if="event.support" class="text-sm">
                        Assistenza centrale #{{ event.support.central_id }} · Negozio {{ event.support.shop }} ·
                        Sessione {{ event.support.session }}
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
                                Aggiunti · {{ event.role_change.added.join(', ') }}
                            </p>
                            <p v-if="event.role_change.removed?.length">
                                Rimossi · {{ event.role_change.removed.join(', ') }}
                            </p>
                        </template>
                        <p v-else>
                            Ruolo {{ event.role_change.before ?? '—' }} → {{ event.role_change.after ?? '—' }} ·
                            {{ event.role_change.active ? 'Attivo' : 'Disattivato' }}
                        </p>
                    </div>
                </div>
                <p class="tabular-nums text-zinc-600">
                    #{{ event.id }} · <time :datetime="event.created_at">{{ date(event.created_at) }}</time>
                </p>
            </li>
        </ol>
        <CatalogPager :page="events" label="Pagine del registro operazioni" />
    </Card>
</template>
