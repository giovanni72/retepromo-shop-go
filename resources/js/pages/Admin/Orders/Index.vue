<script setup lang="ts">
import FormCheckbox from '@/components/FormCheckbox.vue';
import FormTextarea from '@/components/FormTextarea.vue';
import DataTable, { type DataTableColumn } from '../../../components/DataTable.vue';
import { Head, Link, router, useForm, usePage } from '@inertiajs/vue3';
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
import { minorMoney, type Page } from '../../../types/catalog';
import { fulfillmentStatus, orderStatus, paymentStatus, type Order, type OrderStatus } from '../../../types/orders';

import { mockupLabels, type Mockup } from '@/types/mockups';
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
    account_type: 'guest' | 'registered' | 'unlinked';
    customer_name: string;
    customer_email: string;
    mockup_state?: Mockup['state'];
};

const props = defineProps<{
    bankShipping: boolean;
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
const mockupStatus = ref(props.filters.mockup);
const total = ref(props.filters.total);
const advancedCount = computed(
    () => [commercialStatus.value, total.value, props.filters.fulfillment].filter(Boolean).length,
);
const advancedOpen = ref(
    advancedCount.value > 0 || !!(props.filterIssues.status || props.filterIssues.total || props.filterIssues.total_op),
);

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
const columns: ReadonlyArray<{ key: Sort; field: keyof Entry; label: string }> = [
    { key: 'reference', field: 'reference', label: 'Riferimento' },
    { key: 'created', field: 'created_at', label: 'Data' },
    { key: 'customer', field: 'customer_name', label: 'Cliente' },
    { key: 'state', field: 'status', label: 'Stato ordine' },
    { key: 'payment', field: 'payment_status', label: 'Pagamento' },

    { key: 'total', field: 'gross_cents', label: 'Totale' },
];

const tableColumns = computed<DataTableColumn<Entry>[]>(() => [
    ...columns.map((column): DataTableColumn<Entry> => ({
        key: column.field,
        label: column.label,
        rowHeader: column.key === 'reference',
        align: column.key === 'total' ? 'right' : 'left',
        sort: { href: sortHref(column.key), direction: sortDirection(column.key) },
    })),
    ...(props.mockupEnabled && modulePage.props.configuratorViews
        ? [{ key: 'mockup_state' as const, label: 'Mockup' }]
        : []),
]);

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
const tones = {
    to_prepare: 'bg-amber-100 text-amber-900',
    revision: 'bg-red-100 text-red-900',
    awaiting_confirmation: 'bg-blue-100 text-blue-900',
    confirmed: 'bg-emerald-100 text-emerald-900',
};
const dialog = ref<HTMLDialogElement>();
const selected = ref<Entry>();
const quick = useForm({
    quick: true,
    override: false,
    status_id: '',
    comment: '',
    notify: false,
    include_comment: false,
    tracking: '',
    tracking_carrier: '',
    tracking_url: '',
    confirm: false,
});
function choices(o: Entry) {
    if (o.status !== 'placed') return [];
    const early = ['pending', 'preparing'].includes(o.fulfillment_status);
    return props.statuses.filter((s) => {
        if (
            s.disabled ||
            s.id === o.display_status?.id ||
            s.name_it.trim().toLowerCase() === 'pagato' ||
            s.name_en.trim().toLowerCase() === 'paid'
        )
            return false;
        if (s.role === 'cancelled')
            return (
                early &&
                allowed('orders.write') &&
                o.payment_kind !== 'online_checkout' &&
                o.payment_status === 'pending'
            );
        if (!allowed('orders.status')) return false;
        if (s.role === 'delivered') return o.fulfillment_status === 'shipped';
        if (s.role === 'shipped')
            return (
                o.fulfillment_status === 'preparing' &&
                (o.payment_status === 'paid' ||
                    o.payment_kind === 'cash_on_delivery' ||
                    (o.payment_kind === 'bank_transfer' && (!props.bankShipping || props.canOverride)) ||
                    o.gross_cents === '0')
            );
        return (
            early &&
            (s.role === 'custom' || s.role === 'preparing' || (s.role === 'awaiting' && o.payment_status === 'pending'))
        );
    });
}
const target = computed(() => props.statuses.find((s) => s.id === Number(quick.status_id)));
const operation = computed(
    () =>
        ({ shipped: 'shipment', delivered: 'delivery', cancelled: 'cancel' } as Record<string, string>)[
            target.value?.role ?? ''
        ],
);
function openQuick(o: Entry) {
    selected.value = o;
    quick.reset();
    quick.clearErrors();
    dialog.value?.showModal();
}
function submitQuick() {
    const o = selected.value;
    if (!o || !target.value || quick.processing) return;
    const event = operation.value;
    const url = '/admin/orders/' + o.id;
    quick.transform((data) => ({
        ...data,
        status_id: Number(data.status_id),
        status_revision: o.status_revision,
        commercial_revision: o.commercial_revision,
        ...(event
            ? {
                  action: event,
                  reason: data.comment,
                  tracking_revision: o.tracking_revision,
                  request_key: Array.from(crypto.getRandomValues(new Uint8Array(16)), (b) =>
                      b.toString(16).padStart(2, '0'),
                  ).join(''),
              }
            : {}),
    }));
    quick.submit(event ? 'post' : 'put', url + (event ? '/events' : '/status/current'), {
        preserveScroll: true,
        onSuccess: () => dialog.value?.close(),
    });
}
</script>

<template>
    <Head title="Ordini" />
    <PageHeader title="Ordini" description="Ordini ricevuti dal negozio, con stato, pagamento e totale.">
        <template #actions>
            <form
                v-if="allowed('orders.write')"
                action="/admin/orders/drafts"
                method="post"
                @submit.prevent="draft.post('/admin/orders/drafts')"
            >
                <input type="hidden" name="_token" :value="csrfToken" />
                <Button type="submit" icon="plus" :disabled="draft.processing">Nuovo ordine</Button>
            </form>
        </template>
    </PageHeader>

    <form
        action="/admin/orders"
        method="get"
        role="search"
        aria-label="Cerca ordini"
        class="admin-filters"
        @submit.prevent="applyFilters"
    >
        <input type="hidden" name="sort" :value="filters.sort" />
        <input type="hidden" name="dir" :value="filters.dir" />
        <Alert v-if="Object.keys(filterIssues).length" tone="error">
            Correggi i filtri indicati per vedere gli ordini.
            {{ filterIssues.sort?.[0] ?? filterIssues.dir?.[0] }}
        </Alert>

        <div
            class="grid grid-cols-1 gap-3 @md:grid-cols-2 @min-[54rem]:grid-cols-[1.4fr_1.8fr_11rem_1.2fr] [&>*]:min-w-0"
        >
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
                id="order-customer"
                name="customer"
                type="search"
                label="Nome o email del cliente"
                maxlength="120"
                :value="filters.customer"
                :error="filterIssues.customer?.[0]"
            />
            <FormInput
                id="order-date"
                name="date"
                type="date"
                label="Data ordine"
                :value="filters.date"
                :error="filterIssues.date?.[0]"
            />
            <FormSelect
                id="order-display-status"
                name="status_id"
                label="Stato visibile"
                :options="[all, ...statuses.map((status) => ({ value: String(status.id), label: status.name_it }))]"
                :model-value="filters.status_id"
                :error="filterIssues.status_id?.[0]"
            />
        </div>
        <div class="grid grid-cols-2 items-end gap-3 @min-[54rem]:grid-cols-[1fr_1fr_1fr_6rem_auto] [&>*]:min-w-0">
            <FormSelect
                id="order-payment"
                name="payment"
                label="Pagamento"
                :options="paymentStates"
                :model-value="filters.payment"
                :error="filterIssues.payment?.[0]"
            />
            <FormSelect
                v-if="mockupEnabled && modulePage.props.configuratorViews"
                id="order-mockup"
                name="mockup"
                label="Stato mockup"
                :options="[all, ...Object.entries(mockupLabels).map(([value, label]) => ({ value, label }))]"
                v-model="mockupStatus"
                :error="filterIssues.mockup?.[0]"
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
                id="order-per-page"
                name="per_page"
                label="Per pagina"
                :options="pageSizes.map((size) => ({ value: String(size), label: String(size) }))"
                :model-value="filters.per_page"
                :error="filterIssues.per_page?.[0]"
            />
            <FilterActions v-model="advancedOpen" :count="advancedCount" reset-href="/admin/orders" />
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
                label="Evasione"
                :options="fulfillmentStates"
                :model-value="filters.fulfillment"
                :error="filterIssues.fulfillment?.[0]"
            />
            <FormSelect
                id="order-status"
                name="status"
                label="Stato commerciale"
                :options="commercialStates"
                v-model="commercialStatus"
                :error="filterIssues.status?.[0]"
            />
            <FormSelect
                id="order-total-op"
                name="total_op"
                label="Confronto sul totale"
                :options="comparisons"
                :model-value="filters.total_op"
                :error="filterIssues.total_op?.[0]"
            />
            <ModelInput
                v-model="total"
                id="order-total"
                name="total"
                label="Totale ordine"
                maxlength="20"
                inputmode="decimal"
                :error="filterIssues.total?.[0]"
            />
        </div>
    </form>

    <p v-if="!orders.data.length && !Object.keys(filterIssues).length" class="text-sm text-zinc-600">
        Nessun ordine trovato.
    </p>
    <DataTable v-if="orders.data.length" :rows="orders.data" row-key="id" :columns="tableColumns" caption="Ordini">
        <template #cell-reference="{ row: order }">
            <Link :href="'/admin/orders/' + order.id" class="font-semibold text-mare-800 hover:underline">
                {{ order.reference }}
            </Link>
        </template>
        <template #cell-created_at="{ row: order }">{{ regionalDate(order.created_at) }}</template>
        <template #cell-customer_name="{ row: order }">
            <div class="flex flex-wrap items-center gap-2">
                <span>{{ order.customer_name }}</span>
                <Badge v-if="order.account_type === 'guest'" variant="sabbia">Ospite</Badge>
                <Badge v-else-if="order.account_type === 'registered'" variant="cielo">Registrato</Badge>
                <Badge v-else variant="secondary">Non associato</Badge>
            </div>
            <p v-if="order.customer_email" class="text-xs text-zinc-600">{{ order.customer_email }}</p>
        </template>
        <template #cell-status="{ row: order }">
            <button
                type="button"
                class="inline-flex items-center gap-1 enabled:cursor-pointer"
                :disabled="!choices(order).length"
                :title="choices(order).length ? 'Modifica stato ordine' : undefined"
                @click="openQuick(order)"
            >
                <StatusLabel
                    :name="order.display_status?.name_it ?? orderStatus[order.status]"
                    :color="order.display_status?.color"
                /><span v-if="choices(order).length">▾</span>
            </button>
        </template>
        <template #cell-mockup_state="{ row: order }"
            ><span
                v-if="order.mockup_state && order.mockup_state !== 'none'"
                class="rounded-md px-2 py-1 text-xs font-medium"
                :class="tones[order.mockup_state]"
                >{{ mockupLabels[order.mockup_state] }}</span
            ><span v-else>—</span></template
        >
        <template #cell-payment_status="{ row: order }">{{
            order.payment_kind === 'cash_on_delivery' && order.payment_status === 'pending' && order.status === 'placed'
                ? 'Contrassegno da incassare'
                : paymentStatus[order.payment_status]
        }}</template>
        <template #cell-gross_cents="{ row: order }">
            {{ minorMoney(order.gross_cents, order.currency) }}
        </template>
    </DataTable>
    <dialog
        ref="dialog"
        class="m-auto w-[min(94vw,30rem)] rounded-2xl p-6 shadow-2xl backdrop:bg-zinc-950/40"
        @cancel="quick.processing && $event.preventDefault()"
    >
        <form v-if="selected" class="grid gap-4 text-sm" @submit.prevent="submitQuick">
            <h2 class="text-lg font-semibold">Stato ordine {{ selected.reference }}</h2>
            <p>{{ selected.display_status.name_it }} · {{ paymentStatus[selected.payment_status] }}</p>
            <FormSelect
                id="quick-status"
                label="Nuovo stato"
                :model-value="quick.status_id"
                :options="[
                    { value: '', label: 'Scegli lo stato' },
                    ...choices(selected).map((s) => ({ value: String(s.id), label: s.name_it })),
                ]"
                @update:model-value="
                    quick.status_id = $event ?? '';
                    quick.confirm = false;
                    quick.override = false;
                    quick.notify = false;
                    quick.include_comment = false;
                    quick.clearErrors();
                "
            />
            <template v-if="operation === 'shipment'">
                <ModelInput
                    id="quick-carrier"
                    v-model="quick.tracking_carrier"
                    label="Corriere"
                    required
                    maxlength="100"
                />
                <ModelInput id="quick-code" v-model="quick.tracking" label="Codice tracking" maxlength="120" />
                <ModelInput id="quick-url" v-model="quick.tracking_url" label="Link tracking HTTPS" maxlength="2048" />
            </template>
            <FormTextarea
                id="quick-comment"
                v-model="quick.comment"
                :required="operation === 'cancel'"
                :label="operation === 'cancel' ? 'Motivo annullamento' : 'Commento interno'"
                maxlength="1000"
            />
            <label v-if="canOverride && (operation === 'shipment' || target?.production)"
                ><FormCheckbox v-model="quick.override" /> Deroga alle regole del negozio · motiva nel commento
                interno</label
            >
            <label v-if="target?.notify"><FormCheckbox v-model="quick.notify" /> Notifica il cliente via email</label>
            <label v-if="quick.notify && quick.comment && !quick.override"
                ><FormCheckbox v-model="quick.include_comment" /> Includi il commento nell’email</label
            >
            <label v-if="operation"
                ><FormCheckbox v-model="quick.confirm" required /> Confermo l’operazione e le notifiche
                configurate</label
            >
            <Alert v-for="error in quick.errors" :key="error" tone="error">{{ error }}</Alert>
            <div class="flex justify-end gap-3">
                <Button variant="secondary" type="button" :disabled="quick.processing" @click="dialog?.close()"
                    >Chiudi</Button
                ><Button type="submit" :disabled="!target || quick.processing">Aggiorna stato</Button>
            </div>
        </form>
    </dialog>
    <CatalogPager :page="orders" label="Pagine ordini" />
</template>
