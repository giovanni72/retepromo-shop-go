<script setup lang="ts">
import returnTexts from '../../../../translations/ui/returns.json';

import FilterForm from '../../../components/admin/FilterForm.vue';
import { useRegionalFormat } from '../../../composables/regionalFormat';
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import messagesIT from '../../../../translations/ui/adminOrders.json';

import OrderStatusDialog from '@/components/orders/OrderStatusDialog.vue';
import { statusName, type OrderRules } from '@/components/orders/statusOptions';
import DataTable, { type DataTableColumn } from '../../../components/DataTable.vue';
import { Head, Link, useForm, usePage } from '@inertiajs/vue3';
import Alert from '../../../components/Alert.vue';
import Badge from '../../../components/Badge.vue';
import PageHeader from '../../../components/PageHeader.vue';

import Button from '../../../components/Button.vue';
import FilterActions from '../../../components/admin/FilterActions.vue';
import FormInput from '../../../components/FormInput.vue';
import FormSelect from '../../../components/FormSelect.vue';
import { computed, ref } from 'vue';
import ModelInput from '../../../components/catalog/ModelInput.vue';
import CatalogPager from '../../../components/catalog/CatalogPager.vue';
import StatusLabel from '../../../components/orders/StatusLabel.vue';
import { useAdminPermissions } from '../../../composables/adminPermissions';
import { useRegionalDate } from '../../../composables/regionalDate';
import { type Page } from '../../../types/catalog';
import {
    adminPaymentLabel,
    fulfillmentStatus,
    englishOrderStatus,
    orderStatus,
    paymentStatus,
    type Order,
    type OrderStatus,
} from '../../../types/orders';

import { mockupLabels, type Mockup } from '@/types/mockups';
const rt = useInterfaceLanguage(returnTexts);
const formats = useRegionalFormat();

const tr = useInterfaceLanguage(messagesIT);
const modulePage = usePage();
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
    | 'mockup'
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
    | 'commercial_revision'
    | 'status_revision'
    | 'tracking_revision'
    | 'reference'
    | 'created_at'
    | 'display_status'
    | 'status'
    | 'payment_status'
    | 'fulfillment_status'
    | 'gross_cents'
    | 'currency'
> & {
    payment_kind: string;
    pickup_order: boolean;
    open_return?: boolean;
    part_refund?: boolean;
    account_type: 'guest' | 'registered' | 'unlinked';
    customer_name: string;
    customer_email: string;
    mockup_state?: Mockup['state'];
};

const props = defineProps<{
    orderRules: OrderRules;
    canOverride: boolean;
    mockupEnabled: boolean;
    orders: Page<Entry>;
    filters: Filters;
    filterIssues: Record<string, string[]>;
    pageSizes: number[];
    statuses: OrderStatus[];
    csrfToken: string;
}>();

const commercialStatus = ref(props.filters.status);
const fulfillment = ref(props.filters.fulfillment);
const mockupStatus = ref(props.filters.mockup);
const total = ref(props.filters.total);
const advancedCount = computed(() => [commercialStatus.value, total.value, fulfillment.value].filter(Boolean).length);
const advancedOpen = ref(
    advancedCount.value > 0 || !!(props.filterIssues.status || props.filterIssues.total || props.filterIssues.total_op),
);

const draft = useForm({});
const regionalDate = useRegionalDate();
const allowed = useAdminPermissions();
const all = { value: '', label: tr('All') };
const commercialStates = [
    all,
    { value: 'placed', label: tr('Confirmed') },
    { value: 'cancelled', label: tr('Cancelled') },
];
const queues = [
    all,
    { value: 'payment', label: tr('Awaiting payment') },
    { value: 'shipment', label: tr('Awaiting fulfilment') },
];
const paymentStates = [
    all,
    ...Object.entries({ ...paymentStatus, not_due: tr('Nessun importo dovuto', 'Nothing to pay') }).map(
        ([value, label]) => ({
            value,
            label,
        }),
    ),
];
const fulfillmentStates = [
    all,
    ...Object.entries(fulfillmentStatus).map(([value, label]) => ({ value, label })),
    { value: 'unshipped', label: tr('Cancelled [2]') },
];
const comparisons = [
    { value: 'eq', label: tr('Equal to') },
    { value: 'gt', label: tr('Major') },
    { value: 'lt', label: tr('Less than') },
];
function sortableColumn(key: keyof Entry, label: string, sort: Sort): DataTableColumn<Entry> {
    return {
        key,
        label,
        rowHeader: sort === 'reference',
        align: sort === 'total' ? 'right' : 'left',
        sort: { href: sortHref(sort), direction: sortDirection(sort) },
    };
}

const showMockups = computed(() => props.mockupEnabled && !!modulePage.props.configuratorViews);
const tableColumns = computed<DataTableColumn<Entry>[]>(() => [
    sortableColumn('reference', tr('Riferimento', 'Reference'), 'reference'),
    sortableColumn('created_at', tr('Data', 'Date'), 'created'),
    sortableColumn('customer_name', tr('Cliente', 'Customer'), 'customer'),
    sortableColumn('status', tr('Stato ordine', 'Order status'), 'state'),
    sortableColumn('payment_status', tr('Pagamento', 'Payment'), 'payment'),
    ...(showMockups.value ? [{ key: 'mockup_state' as const, label: tr('State of Mockup') }] : []),
    sortableColumn('gross_cents', tr('Totale', 'Total'), 'total'),
]);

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
const mockupStatusLabels = { ...mockupLabels, none: tr('Nessun mockup', 'No mockup') };
const mockupTones: Record<Mockup['state'], string> = {
    none: 'bg-zinc-100 text-zinc-700 ring-zinc-500/20',
    to_prepare: 'bg-red-100 text-red-900 ring-red-600/20',
    revision: 'bg-orange-100 text-orange-900 ring-orange-600/25',
    awaiting_confirmation: 'bg-blue-100 text-blue-900 ring-blue-600/20',
    confirmed: 'bg-emerald-100 text-emerald-900 ring-emerald-600/20',
};
const dialog = ref<InstanceType<typeof OrderStatusDialog>>();
const canChange = allowed('orders.status', 'orders.write', 'payments.manage', 'payments.refund');

const listProps = ['orders', 'filters', 'filterIssues', 'orderRules', 'canOverride', 'mockupEnabled', 'csrfToken'];
</script>

<template>
    <Head :title="tr('Orders')" />
    <PageHeader
        :title="tr('Orders')"
        :description="tr('Orders received from the store, with status, payment and total.')"
    >
        <template #actions>
            <form
                v-if="allowed('orders.write')"
                action="/admin/orders/drafts"
                method="post"
                @submit.prevent="draft.post('/admin/orders/drafts')"
            >
                <input type="hidden" name="_token" :value="csrfToken" />
                <Button type="submit" icon="plus" :disabled="draft.processing">{{ tr('New order') }}</Button>
            </form>
        </template>
    </PageHeader>

    <FilterForm
        action="/admin/orders"
        :aria-label="tr('Search orders')"
        class="admin-filters"
        :only="listProps"
        v-slot="actions"
    >
        <input type="hidden" name="sort" :value="filters.sort" />
        <input type="hidden" name="dir" :value="filters.dir" />
        <Alert v-if="Object.keys(filterIssues).length" tone="error">
            {{ tr('Correct the filters indicated to see the orders.') }}
            {{ filterIssues.sort?.[0] ?? filterIssues.dir?.[0] }}
        </Alert>

        <div
            class="grid grid-cols-1 gap-3 @md:grid-cols-2 @min-[54rem]:grid-cols-[1.4fr_1.8fr_11rem_1.2fr] [&>*]:min-w-0"
        >
            <FormInput
                id="order-search"
                name="reference"
                type="search"
                :label="tr('Reference or order ID')"
                maxlength="120"
                :value="filters.reference || filters.q"
                :error="filterIssues.reference?.[0] ?? filterIssues.q?.[0]"
            />
            <FormInput
                id="order-customer"
                name="customer"
                type="search"
                :label="tr('Customer name or email')"
                maxlength="120"
                :value="filters.customer"
                :error="filterIssues.customer?.[0]"
            />
            <FormInput
                id="order-date"
                name="date"
                type="date"
                :label="tr('Date order')"
                :value="filters.date"
                :error="filterIssues.date?.[0]"
            />
            <FormSelect
                id="order-display-status"
                name="status_id"
                :label="tr('Visible state')"
                :options="[all, ...statuses.map((status) => ({ value: String(status.id), label: status.name_it }))]"
                :model-value="filters.status_id"
                :error="filterIssues.status_id?.[0]"
            />
        </div>
        <div class="grid grid-cols-2 items-end gap-3 @min-[54rem]:grid-cols-[1fr_1fr_1fr_6rem_auto] [&>*]:min-w-0">
            <FormSelect
                id="order-payment"
                name="payment"
                :label="tr('Payment')"
                :options="paymentStates"
                :model-value="filters.payment"
                :error="filterIssues.payment?.[0]"
            />
            <FormSelect
                v-if="showMockups"
                id="order-mockup"
                name="mockup"
                :label="tr('State of Mockup')"
                :options="[all, ...Object.entries(mockupStatusLabels).map(([value, label]) => ({ value, label }))]"
                v-model="mockupStatus"
                :error="filterIssues.mockup?.[0]"
            />
            <FormSelect
                id="order-work"
                name="work"
                :label="tr('Operational code')"
                :options="queues"
                :model-value="filters.work"
                :error="filterIssues.work?.[0]"
            />
            <FormSelect
                id="order-per-page"
                name="per_page"
                :label="tr('Per page')"
                :options="pageSizes.map((size) => ({ value: String(size), label: String(size) }))"
                :model-value="filters.per_page"
                :error="filterIssues.per_page?.[0]"
            />
            <FilterActions v-bind="actions" v-model="advancedOpen" :count="advancedCount" />
        </div>
        <div
            :class="{ '[@media(scripting:enabled)]:hidden': !advancedOpen }"
            id="advanced-filters"
            class="grid grid-cols-1 gap-3 border-t border-zinc-200 pt-2.5 @md:grid-cols-3 [&>*]:min-w-0"
            @invalid.capture="advancedOpen = true"
        >
            <FormSelect
                id="order-fulfillment"
                name="fulfillment"
                :label="tr('Fulfilment')"
                :options="fulfillmentStates"
                v-model="fulfillment"
                :error="filterIssues.fulfillment?.[0]"
            />
            <FormSelect
                id="order-status"
                name="status"
                :label="tr('Commercial status')"
                :options="commercialStates"
                v-model="commercialStatus"
                :error="filterIssues.status?.[0]"
            />
            <FormSelect
                id="order-total-op"
                name="total_op"
                :label="tr('Comparison of total')"
                :options="comparisons"
                :model-value="filters.total_op"
                :error="filterIssues.total_op?.[0]"
            />
            <ModelInput
                v-model="total"
                id="order-total"
                name="total"
                :label="tr('Order total')"
                maxlength="20"
                inputmode="decimal"
                :error="filterIssues.total?.[0]"
            />
        </div>
    </FilterForm>

    <p v-if="!orders.data.length && !Object.keys(filterIssues).length" class="text-sm text-zinc-600">
        {{ tr('No order found.') }}
    </p>
    <DataTable
        :sort-only="listProps"
        v-if="orders.data.length"
        :rows="orders.data"
        row-key="id"
        :columns="tableColumns"
        :caption="tr('Ordini', 'Orders')"
    >
        <template #cell-reference="{ row: order }">
            <Link :href="'/admin/orders/' + order.id" class="font-semibold text-mare-800 hover:underline">
                {{ order.reference }}
            </Link>
            <div v-if="order.open_return || order.part_refund" class="mt-1 flex flex-wrap gap-1">
                <Badge v-if="order.open_return" variant="sabbia">{{ rt('Open case') }}</Badge
                ><Badge v-if="order.part_refund" variant="cielo">{{ rt('Partial refund') }}</Badge>
            </div>
        </template>
        <template #cell-created_at="{ row: order }">{{ regionalDate(order.created_at) }}</template>
        <template #cell-customer_name="{ row: order }">
            <div class="flex flex-wrap items-center gap-2">
                <span>{{ order.customer_name }}</span>
                <Badge v-if="order.account_type === 'guest'" variant="sabbia">{{ tr('Guest') }}</Badge>
                <Badge v-else-if="order.account_type === 'registered'" variant="cielo">{{ tr('Registered') }}</Badge>
                <Badge v-else variant="secondary">{{ tr('Not associated') }}</Badge>
            </div>
            <p v-if="order.customer_email" class="text-xs text-zinc-600">{{ order.customer_email }}</p>
        </template>
        <template #cell-status="{ row: order }">
            <button
                type="button"
                class="inline-flex items-center gap-1 enabled:cursor-pointer"
                :disabled="!canChange"
                :title="canChange ? tr('Edit order status') : undefined"
                @click="dialog?.open(order)"
            >
                <StatusLabel
                    :name="
                        order.display_status
                            ? statusName(order.display_status, order.pickup_order)
                            : tr(orderStatus[order.status], englishOrderStatus[order.status])
                    "
                    :color="order.display_status?.color"
                /><span v-if="canChange">▾</span>
            </button>
        </template>
        <template #cell-payment_status="{ row: order }">{{ adminPaymentLabel(order, order.payment_kind) }}</template>
        <template #cell-mockup_state="{ row: order }">
            <span
                class="inline-flex rounded-full px-2 py-0.5 text-xs font-medium whitespace-nowrap ring-1 ring-inset"
                :class="mockupTones[order.mockup_state ?? 'none']"
                >{{ mockupStatusLabels[order.mockup_state ?? 'none'] }}</span
            >
        </template>
        <template #cell-gross_cents="{ row: order }">
            {{ formats.money(order.gross_cents, order.currency) }}
        </template>
    </DataTable>
    <OrderStatusDialog ref="dialog" :statuses="statuses" :rules="orderRules" :can-override="canOverride" />
    <CatalogPager :only="listProps" :page="orders" :label="tr('Order pages')" />
</template>
