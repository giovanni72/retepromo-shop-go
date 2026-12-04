<script setup lang="ts">
import { Head, Link, router, setLayoutProps, useForm } from '@inertiajs/vue3';

import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import FormInput from '../../../components/FormInput.vue';
import FormSelect from '../../../components/FormSelect.vue';
import Icon from '../../../components/Icon.vue';
import CatalogPager from '../../../components/catalog/CatalogPager.vue';
import StatusLabel from '../../../components/orders/StatusLabel.vue';
import { useAdminPermissions } from '../../../composables/adminPermissions';
import { useRegionalDate } from '../../../composables/regionalDate';
import { minorMoney, type Page } from '../../../types/catalog';
import { fulfillmentStatus, orderStatus, paymentStatus, type Order, type OrderStatus } from '../../../types/orders';

type Filters = Record<
    | 'q'
    | 'reference'
    | 'customer'
    | 'date'
    | 'status'
    | 'status_id'
    | 'payment'
    | 'fulfillment'
    | 'work'
    | 'total'
    | 'total_op'
    | 'sort'
    | 'dir'
    | 'per_page',
    string
>;
type Sort = 'reference' | 'created' | 'customer' | 'state' | 'payment' | 'fulfillment' | 'total';
type Entry = Pick<
    Order,
    | 'id'
    | 'reference'
    | 'created_at'
    | 'display_status'
    | 'status'
    | 'payment_status'
    | 'fulfillment_status'
    | 'gross_cents'
    | 'currency'
> & { customer_name: string; customer_email: string };

const props = defineProps<{
    orders: Page<Entry>;
    filters: Filters;
    filterIssues: Record<string, string[]>;
    pageSizes: number[];
    statuses: OrderStatus[];
    csrfToken: string;
}>();
setLayoutProps({ title: 'Ordini' });

const draft = useForm({});
const regionalDate = useRegionalDate();
const allowed = useAdminPermissions();
const all = { value: '', label: 'Tutti' };
const commercialStates = [all, { value: 'placed', label: 'Confermati' }, { value: 'cancelled', label: 'Annullati' }];
const queues = [all, { value: 'payment', label: 'Da incassare' }, { value: 'shipment', label: 'Da evadere' }];
const paymentStates = [all, ...Object.entries(paymentStatus).map(([value, label]) => ({ value, label }))];
const fulfillmentStates = [
    all,
    ...Object.entries(fulfillmentStatus).map(([value, label]) => ({ value, label })),
    { value: 'unshipped', label: 'Annullato' },
];
const comparisons = [
    { value: 'eq', label: 'Uguale a' },
    { value: 'gt', label: 'Maggiore di' },
    { value: 'lt', label: 'Minore di' },
];
const columns: ReadonlyArray<{ key: Sort; label: string }> = [
    { key: 'reference', label: 'Riferimento' },
    { key: 'created', label: 'Data' },
    { key: 'customer', label: 'Cliente' },
    { key: 'state', label: 'Stato' },
    { key: 'payment', label: 'Pagamento' },
    { key: 'fulfillment', label: 'Evasione' },
    { key: 'total', label: 'Totale' },
];

function applyFilters(event: SubmitEvent) {
    const form = event.currentTarget as HTMLFormElement;
    const params = new URLSearchParams();
    for (const [key, value] of new FormData(form)) {
        if (typeof value === 'string' && value !== '') params.set(key, value);
    }
    router.get('/admin/orders?' + params, {}, { preserveScroll: true });
}

function sortHref(sort: Sort) {
    const dir = props.filters.sort === sort && props.filters.dir === 'asc' ? 'desc' : 'asc';
    const params = new URLSearchParams({ ...props.filters, sort, dir });
    for (const key of Object.keys(props.filters) as (keyof Filters)[]) {
        if (!params.get(key)) params.delete(key);
    }
    return '/admin/orders?' + params;
}

function sortDirection(column: Sort) {
    if (props.filters.sort !== column) return undefined;
    return props.filters.dir === 'asc' ? 'ascending' : 'descending';
}
</script>

<template>
    <Head title="Ordini" />
    <Card title="Ordini">
        <template #actions>
            <div class="flex flex-wrap items-center gap-3">
                <Link
                    v-if="allowed('settings.read')"
                    href="/admin/settings/order-statuses"
                    class="text-sm font-semibold text-brand-800 hover:underline"
                    >Stati ordine</Link
                >
                <Link
                    v-if="allowed('orders.write')"
                    href="/admin/orders/drafts"
                    class="text-sm font-semibold text-brand-800 hover:underline"
                    >Bozze</Link
                >
                <form
                    v-if="allowed('orders.write')"
                    action="/admin/orders/drafts"
                    method="post"
                    @submit.prevent="draft.post('/admin/orders/drafts')"
                >
                    <input type="hidden" name="_token" :value="csrfToken" />
                    <Button type="submit" :disabled="draft.processing">Nuovo ordine</Button>
                </form>
            </div>
        </template>

        <form
            action="/admin/orders"
            method="get"
            role="search"
            aria-label="Cerca ordini"
            class="grid gap-3"
            @submit.prevent="applyFilters"
        >
            <input type="hidden" name="sort" :value="filters.sort" />
            <input type="hidden" name="dir" :value="filters.dir" />
            <p v-if="Object.keys(filterIssues).length" role="alert" class="text-sm text-corallo-800">
                Correggi i filtri indicati per vedere gli ordini.
                {{ filterIssues.sort?.[0] ?? filterIssues.dir?.[0] }}
            </p>
            <div class="grid items-start gap-3 sm:grid-cols-2 xl:grid-cols-4">
                <FormInput
                    id="order-search"
                    name="reference"
                    type="search"
                    label="Riferimento o ID ordine"
                    maxlength="120"
                    :value="filters.reference || filters.q"
                    :error="filterIssues.reference?.[0] ?? filterIssues.q?.[0]"
                />
                <FormInput
                    id="order-date"
                    name="date"
                    type="date"
                    label="Data ordine"
                    :value="filters.date"
                    :error="filterIssues.date?.[0]"
                />
                <FormInput
                    id="order-customer"
                    name="customer"
                    type="search"
                    label="Nome o email del cliente"
                    maxlength="120"
                    :value="filters.customer"
                    :error="filterIssues.customer?.[0]"
                />
                <FormSelect
                    id="order-status"
                    name="status"
                    label="Stato commerciale"
                    :options="commercialStates"
                    :model-value="filters.status"
                    :error="filterIssues.status?.[0]"
                />
                <FormSelect
                    id="order-display-status"
                    name="status_id"
                    label="Stato visibile"
                    :options="[all, ...statuses.map((status) => ({ value: String(status.id), label: status.name_it }))]"
                    :model-value="filters.status_id"
                    :error="filterIssues.status_id?.[0]"
                />
                <FormSelect
                    id="order-payment"
                    name="payment"
                    label="Pagamento"
                    :options="paymentStates"
                    :model-value="filters.payment"
                    :error="filterIssues.payment?.[0]"
                />
                <FormSelect
                    id="order-fulfillment"
                    name="fulfillment"
                    label="Evasione"
                    :options="fulfillmentStates"
                    :model-value="filters.fulfillment"
                    :error="filterIssues.fulfillment?.[0]"
                />
                <FormSelect
                    id="order-work"
                    name="work"
                    label="Coda operativa"
                    :options="queues"
                    :model-value="filters.work"
                    :error="filterIssues.work?.[0]"
                />
                <FormSelect
                    id="order-total-op"
                    name="total_op"
                    label="Confronto sul totale"
                    :options="comparisons"
                    :model-value="filters.total_op"
                    :error="filterIssues.total_op?.[0]"
                />
                <FormInput
                    id="order-total"
                    name="total"
                    label="Totale ordine"
                    maxlength="20"
                    inputmode="decimal"
                    :value="filters.total"
                    :error="filterIssues.total?.[0]"
                />
                <FormSelect
                    id="order-per-page"
                    name="per_page"
                    label="Ordini per pagina"
                    :options="pageSizes.map((size) => ({ value: String(size), label: String(size) }))"
                    :model-value="filters.per_page"
                    :error="filterIssues.per_page?.[0]"
                />
            </div>
            <div class="flex flex-wrap items-center gap-3">
                <Button type="submit" variant="sabbia" icon="search">Cerca ordini</Button>
                <Link href="/admin/orders" class="text-sm font-semibold text-brand-800 hover:underline"
                    >Azzera filtri</Link
                >
            </div>
        </form>

        <p v-if="!orders.data.length && !Object.keys(filterIssues).length" class="text-sm text-zinc-600">
            Nessun ordine trovato.
        </p>
        <div v-if="orders.data.length" class="overflow-x-auto">
            <table class="w-full text-left text-sm">
                <thead>
                    <tr class="border-b border-zinc-200">
                        <th
                            v-for="column in columns"
                            :key="column.key"
                            scope="col"
                            :aria-sort="sortDirection(column.key)"
                            class="p-2 whitespace-nowrap"
                            :class="{ 'text-right': column.key === 'total' }"
                        >
                            <Link
                                :href="sortHref(column.key)"
                                preserve-scroll
                                class="inline-flex items-center gap-1 text-brand-800 hover:underline"
                            >
                                {{ column.label }}
                                <Icon
                                    v-if="filters.sort === column.key"
                                    name="chevron-down"
                                    size="sm"
                                    :class="{ 'rotate-180': filters.dir === 'asc' }"
                                />
                            </Link>
                        </th>
                    </tr>
                </thead>
                <tbody class="divide-y divide-zinc-100">
                    <tr v-for="order in orders.data" :key="order.id">
                        <th scope="row" class="whitespace-nowrap p-2">
                            <Link
                                :href="'/admin/orders/' + order.id"
                                class="font-semibold text-brand-800 hover:underline"
                            >
                                {{ order.reference }}
                            </Link>
                        </th>
                        <td class="whitespace-nowrap p-2">{{ regionalDate(order.created_at) }}</td>
                        <td class="p-2">
                            <p>{{ order.customer_name }}</p>
                            <p v-if="order.customer_email" class="text-xs text-zinc-600">{{ order.customer_email }}</p>
                        </td>
                        <td class="p-2">
                            <StatusLabel
                                :name="order.display_status?.name_it ?? orderStatus[order.status]"
                                :color="order.display_status?.color"
                            />
                        </td>
                        <td class="p-2">{{ paymentStatus[order.payment_status] }}</td>
                        <td class="p-2">
                            {{
                                order.status === 'cancelled' ? 'Annullato' : fulfillmentStatus[order.fulfillment_status]
                            }}
                        </td>
                        <td class="whitespace-nowrap p-2 text-right font-semibold">
                            {{ minorMoney(order.gross_cents, order.currency) }}
                        </td>
                    </tr>
                </tbody>
            </table>
        </div>
        <CatalogPager :page="orders" label="Pagine ordini" />
    </Card>
</template>
