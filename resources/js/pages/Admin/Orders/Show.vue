<script setup lang="ts">
import AcceptedTerms from '../../../components/orders/AcceptedTerms.vue';
import type { SaleTerms } from '../../../types/content';
import returnTexts from '../../../../translations/ui/returns.json';

import { useRegionalFormat } from '../../../composables/regionalFormat';
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import messagesIT from '../../../../translations/ui/adminOrders.json';

import AfterSales from '@/components/orders/AfterSales.vue';
import type { ReturnPanel } from '@/types/returns';
import OrderDocuments, { type OrderDocument } from '../../../components/orders/OrderDocuments.vue';
import { type OrderForms, useOrderForms } from '../../../composables/orderForms';
import ModuleView from '@/components/ModuleView.vue';
import type { Mockup } from '@/types/mockups';
import FormCheckbox from '../../../components/FormCheckbox.vue';
import { useAdminPermissions } from '../../../composables/adminPermissions';
import { useOrderPaymentAction } from '../../../composables/orderPaymentAction';
import { useRegionalDate } from '../../../composables/regionalDate';
import { Head, Link, useForm, usePage } from '@inertiajs/vue3';
import Alert from '../../../components/Alert.vue';
import PageHeader from '../../../components/PageHeader.vue';
import { computed, nextTick, onMounted, ref, watch } from 'vue';

import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import FormTextarea from '../../../components/FormTextarea.vue';
import FormInput from '../../../components/FormInput.vue';
import FormSelect from '../../../components/FormSelect.vue';
import ModelInput from '../../../components/catalog/ModelInput.vue';
import CatalogPager from '../../../components/catalog/CatalogPager.vue';
import Badge from '../../../components/Badge.vue';
import { buttonBase, buttonClasses, type ButtonStyle } from '../../../components/buttonStyles';
import EditorLayout from '../../../components/EditorLayout.vue';
import Icon from '../../../components/Icon.vue';
import OrderItems from '../../../components/orders/OrderItems.vue';
import OrderParties from '../../../components/orders/OrderParties.vue';
import OrderStatusDialog from '@/components/orders/OrderStatusDialog.vue';
import { statusName, statusOptions, type OrderRules } from '@/components/orders/statusOptions';
import { mockupLabels } from '@/types/mockups';
import BankCoordinates from '../../../components/orders/BankCoordinates.vue';
import OrderTotals from '../../../components/orders/OrderTotals.vue';
import StatusLabel from '../../../components/orders/StatusLabel.vue';
import { type Page } from '../../../types/catalog';
const rt = useInterfaceLanguage(returnTexts);
import {
    englishOnlinePaymentStatus,
    englishOnlineRefundStatus,
    onlinePaymentStatus,
    onlineRefundStatus,
    adminPaymentLabel,
    type OnlinePayment,
    type OnlineRefund,
    type Order,
    type OrderStatus,
} from '../../../types/orders';
const formats = useRegionalFormat();

const tr = useInterfaceLanguage(messagesIT);
type Event = {
    id: number;
    administrator_name: string;
    action: keyof typeof labels;
    note: string;
    tracking?: { carrier: string; code: string; url: string };
    created_at: string;
};
type Revision = { revision: number; admin_id: number | null; reason: string; created_at: string };
type ManualPayment = {
    amount_cents: string;
    currency: string;
    method_code: 'bank_transfer' | 'cash_on_delivery';
    reference: string;
    administrator_name: string;
    recorded_at: string;
};
const stockSources = {
    legacy: tr('Ordine precedente alla registrazione dei movimenti', 'Order placed before movements were recorded'),
    confirmation: tr('Conferma ordine', 'Order confirmation'),
    revision: tr('Modifica ordine', 'Order edit'),
    cancellation: tr('Annullamento', 'Cancellation'),
    refund: tr('Rimborso', 'Refund'),
    expiry: tr('Chiusura pagamento', 'Payment closed'),
};
type StockMovement = {
    id: number;
    line_id?: number;
    revision: number;
    code: string;
    kind: 'debit' | 'credit';
    source: keyof typeof stockSources;
    quantity: number;
    stock_after: number | null;
    created_at: string;
};
const modulePage = usePage();
const salesPanel = ref<InstanceType<typeof AfterSales>>();
const props = defineProps<{
    acceptedTerms?: SaleTerms | null;
    afterSales?: ReturnPanel | null;
    manualApproval: boolean;
    orderRules: OrderRules;
    canOverride: boolean;
    mockup: Mockup | null;
    artworks: {
        id: number;
        label: string;
        filename: string;
        lines: { id: number; name: string; code: string; quantity: number; variant: string }[];
    }[];
    order: Order;
    documents: OrderDocument[];
    events: Page<Event>;
    receiptStatus: string;
    receiptEnabled: boolean;
    revisable: boolean;
    history: Page<Revision>;
    lineIds: number[];
    stockMovements: Page<StockMovement>;
    statuses: OrderStatus[];
    onlinePayment?: OnlinePayment | null;
    manualPayment?: ManualPayment | null;
    paymentReference: string;
    paymentIssue: string;
    paymentAttempt?: {
        id: number;
        recoverable: boolean;
        session_id: string | null;
        transaction_id: string | null;
        refund_id: string | null;
    } | null;
    onlineRefund?: OnlineRefund | null;
    refundIssue: string;
    canRefund: boolean;
    returnRefundHold?: boolean;
    csrfToken: string;
    orderForms: OrderForms;
}>();
const path = '/admin/orders/' + props.order.id;
const mockupView = ref<InstanceType<typeof ModuleView>>();
const approval = useForm(() => ({ channel: '', notes: '', confirm: false, mockup: '' }));
const channels = [
    { value: 'Email', label: tr('Email', 'Email') },
    { value: 'WhatsApp', label: 'WhatsApp' },
    { value: tr('Telefono', 'Phone'), label: tr('Telefono', 'Phone') },
    { value: tr('Di persona', 'In person'), label: tr('Di persona', 'In person') },
    { value: tr('Altro', 'Other'), label: tr('Altro', 'Other') },
];
watch(
    () => [props.mockup?.revision, props.mockup?.version] as const,
    ([r, v], [oldR, oldV]) => {
        if (r !== oldR || v !== oldV) approval.reset();
    },
);
async function approve() {
    const proposal = props.mockup;
    const digest = modulePage.props.configuratorViews?.digest;
    if (
        !allowed('mockups.approve') ||
        !approval.confirm ||
        !proposal ||
        !digest ||
        approval.processing ||
        !(await mockupView.value?.check())
    )
        return;
    approval
        .transform((data) => ({ ...data, action: 'confirm', version: proposal.version, revision: proposal.revision }))
        .post(path + '/mockup', {
            headers: { 'X-Configurator-Version': digest },
            preserveScroll: true,
            onSuccess: () => approval.reset(),
        });
}
const enhanced = ref(false);
onMounted(() => {
    enhanced.value = true;
});

const { oldInput, errors, blocked, scopeFor } = useOrderForms(props);
const restoredAction = props.orderForms?.operation ?? '';
const pickup = computed(() => props.order.snapshot.shipping.kind === 'pickup');
const labels = {
    preparation: tr('Preparazione avviata', 'Processing started'),
    payment: tr('Pagamento registrato', 'Payment registered'),
    shipment: pickup.value
        ? tr('Pronto per il ritiro', 'Ready for collection')
        : tr('Spedizione registrata', 'Shipment recorded'),
    delivery: pickup.value ? tr('Ritirato', 'Collected') : tr('Consegna registrata', 'Delivery recorded'),
    cancel: tr('Ordine annullato', 'Order cancelled'),
    refund: tr('Rimborso confermato', 'Refund confirmed'),
    tracking: tr('Tracciamento aggiornato', 'Tracking updated'),
    note: tr('Nota interna', 'Internal note'),
};
const form = useForm({
    override: false,
    action: restoredAction,
    request_key: props.orderForms?.failed === 'event' ? props.orderForms.event_key : '',
    tracking: oldInput('event', 'tracking') ?? (restoredAction === 'tracking' ? props.order.tracking_code : ''),
    tracking_carrier:
        oldInput('event', 'tracking_carrier') ?? (restoredAction === 'tracking' ? props.order.tracking_carrier : ''),
    tracking_url: oldInput('event', 'tracking_url') ?? (restoredAction === 'tracking' ? props.order.tracking_url : ''),
    tracking_revision: props.order.tracking_revision,
    reason: oldInput('event', 'reason') ?? '',
    payment_reference: oldInput('event', 'payment_reference') ?? '',
    commercial_revision: props.order.commercial_revision,
    confirm: false,
    status_revision: props.order.status_revision,
});
const note = useForm({
    body: oldInput('note', 'body') ?? '',
    request_key: props.orderForms?.failed === 'note' ? props.orderForms.note_key : '',
});
let lastSubmittedNote = note.request_key ? note.body.trim() : '';
let lastFulfillmentRequest = form.request_key ? fulfillmentRequest() : '';
const progress = useForm({
    override: false,
    comment: oldInput('progress', 'comment') ?? '',
    notify: false,
    include_comment: false,
    commercial_revision: props.order.commercial_revision,
    status_id: Number(oldInput('progress', 'status_id')) || props.order.display_status.id,
    status_revision: props.order.status_revision,
});
watch(
    () => progress.status_id,
    () => {
        progress.notify = false;
        progress.include_comment = false;
        progress.override = false;
    },
);
watch(
    () => form.action,
    (action) => {
        form.confirm = false;
        form.override = false;
        form.tracking = action === 'tracking' ? props.order.tracking_code : '';
        form.tracking_carrier = action === 'tracking' ? props.order.tracking_carrier : '';
        form.tracking_url = action === 'tracking' ? props.order.tracking_url : '';
        form.tracking_revision = props.order.tracking_revision;
        if (action !== 'payment') form.payment_reference = '';
    },
);
watch(
    () => props.order.status_revision,
    (revision) => {
        form.defaults('status_revision', revision);
        form.status_revision = revision;
        form.confirm = false;
        progress.defaults({ status_id: props.order.display_status.id, status_revision: revision }).reset();
    },
);
watch(
    () => props.order.commercial_revision,
    (revision) => {
        form.defaults('commercial_revision', revision);
        form.commercial_revision = revision;
        progress.defaults({ status_id: props.order.display_status.id, commercial_revision: revision }).reset();
        form.confirm = false;
    },
);
const change = useForm({ order_id: props.order.id });
const receipt = useForm({});
const reconciliation = useForm({ payment: '' });
const eventErrors = computed(() => errors('event', form.errors));
const noteErrors = computed(() => errors('note', note.errors));
const progressErrors = computed(() => errors('progress', progress.errors));
const reconcileErrors = computed(() => errors('reconcile', reconciliation.errors));
const recoveryError = computed(() => errors('recovery', {}).session_id);
const refundHold = computed(
    () => props.returnRefundHold || ['queued', 'pending', 'review'].includes(props.onlineRefund?.state ?? ''),
);
const actionKind = computed(() => {
    if (props.canRefund) return 'refund';
    const order = props.order;
    if (
        props.onlinePayment &&
        !props.onlinePayment.cancel_requested_at &&
        order.status === 'placed' &&
        order.payment_status === 'pending' &&
        (order.fulfillment_status === 'pending' || order.fulfillment_status === 'preparing')
    ) {
        return 'cancel';
    }
    return '';
});
const paymentActionChanged = computed(() => {
    const submitted = oldInput('payment', 'payment_action');
    return !!submitted && submitted !== actionKind.value;
});
const paymentAction = useOrderPaymentAction(
    () => props.order,
    actionKind,
    blocked('payment') || paymentActionChanged.value ? '' : oldInput('payment', 'reason'),
);
const paymentErrors = computed(() => errors('payment', paymentAction.errors));
function savePaymentAction() {
    if (!actionKind.value || blocked('payment') || paymentActionChanged.value) return;
    if (!paymentAction.confirm || paymentAction.status_revision !== props.order.status_revision) return;
    paymentAction.post(`/admin/orders/${props.order.id}/payment/${actionKind.value}`, {
        preserveScroll: true,
        onSuccess: () => paymentAction.defaults({ reason: '', confirm: false }).reset(),
    });
}
const extraErrors = computed(() =>
    [...Object.values(change.errors), ...Object.values(errors('receipt', receipt.errors))].filter(
        (error): error is string => typeof error === 'string',
    ),
);
const allowed = useAdminPermissions();
const actions = computed(() => {
    const order = props.order;
    if (order.status === 'cancelled' || order.display_status.role === 'completed') return [];
    const unshipped = order.fulfillment_status === 'pending' || order.fulfillment_status === 'preparing';
    const online = order.snapshot.payment.kind === 'online_checkout';
    const result = [];
    if (order.fulfillment_status === 'pending' && order.payment_status !== 'refunded')
        result.push({ value: 'preparation', label: tr('Starting preparation') });
    if (
        order.gross_cents !== '0' &&
        ['bank_transfer', 'cash_on_delivery'].includes(order.snapshot.payment.kind) &&
        order.payment_status === 'pending'
    )
        result.push({ value: 'payment', label: tr('Sign up') });
    if (
        order.fulfillment_status === 'preparing' &&
        !refundHold.value &&
        ((!online &&
            (order.snapshot.payment.kind !== 'bank_transfer' ||
                !props.orderRules.bank_shipping ||
                props.canOverride ||
                order.gross_cents === '0')) ||
            order.payment_status === 'paid')
    ) {
        result.push({
            value: 'shipment',
            label: pickup.value ? tr('Pronto per il ritiro', 'Ready for collection') : tr('Register Shipping'),
        });
    }
    if (order.fulfillment_status === 'shipped')
        result.push({ value: 'delivery', label: pickup.value ? tr('Ritirato', 'Collected') : tr('Sign up [2]') });
    if (!pickup.value && (order.fulfillment_status === 'shipped' || order.fulfillment_status === 'delivered'))
        result.push({ value: 'tracking', label: tr('Update tracking') });
    if (!online && order.payment_status === 'pending' && unshipped)
        result.push({ value: 'cancel', label: tr('Cancel order') });
    return result.filter((a) =>
        allowed(a.value === 'payment' ? 'payments.collect' : a.value === 'cancel' ? 'orders.write' : 'orders.status'),
    );
});
const selectedAction = computed(() => actions.value.find((action) => action.value === form.action));
const selectedAvailable = computed(() => !!selectedAction.value);
function actionStyle(action: string, index: number): ButtonStyle {
    if (action === 'cancel') return 'danger-text';
    return index === 0 ? 'primary' : 'secondary';
}
const operationLost = computed(() => props.orderForms?.failed === 'event' && !selectedAvailable.value);
const submittedFields = {
    reason: tr('Nota o motivo', 'Note or reason'),
    tracking_carrier: tr('Corriere', 'Carrier'),
    tracking: tr('Codice di tracciamento', 'Tracking code'),
    tracking_url: tr('Link di tracciamento', 'Tracking link'),
    payment_reference: tr('Riferimento incasso', 'Payment reference'),
    session_id: tr('ID sessione del provider', 'Provider session ID'),
    body: tr('Nota interna', 'Internal note'),
};
const submittedDetails = computed(() =>
    Object.entries(submittedFields)
        .map(([field, label]) => ({ label, value: props.orderForms?.input[field] }))
        .filter((entry) => entry.value),
);
function save() {
    if (!selectedAvailable.value || blocked('event')) return;
    if (['preparation', 'shipment', 'delivery', 'tracking'].includes(form.action)) {
        const request = fulfillmentRequest();
        if (!form.request_key || request !== lastFulfillmentRequest) {
            form.request_key = createRequestKey();
            lastFulfillmentRequest = request;
        }
    } else {
        form.request_key = '';
    }
    form.post(path + '/events', {
        preserveScroll: true,
        onSuccess: () =>
            form
                .defaults({
                    action: '',
                    request_key: '',
                    reason: '',
                    payment_reference: '',
                    confirm: false,
                })
                .reset(),
    });
}
function fulfillmentRequest() {
    return JSON.stringify([
        form.action,
        form.reason.trim(),
        form.tracking_carrier.trim(),
        form.tracking.trim(),
        form.tracking_url.trim(),
    ]);
}
function createRequestKey() {
    return Array.from(crypto.getRandomValues(new Uint8Array(16)), (byte) => byte.toString(16).padStart(2, '0')).join(
        '',
    );
}
function saveNote() {
    const body = note.body.trim();
    if (!body || note.processing || blocked('note')) return;
    if (!note.request_key || body !== lastSubmittedNote) {
        note.request_key = createRequestKey();
        lastSubmittedNote = body;
    }
    note.post(path + '/notes', {
        preserveScroll: true,
        onSuccess: () => note.defaults({ body: '', request_key: '' }).reset(),
    });
}
const regionalDate = useRegionalDate();
const pieces = computed(() => props.order.snapshot.lines.reduce((sum, line) => sum + line.quantity, 0));
const statusDialog = ref<InstanceType<typeof OrderStatusDialog>>();
const statusOrder = computed(() => ({
    ...props.order,
    payment_kind: props.order.snapshot.payment.kind,
    pickup_order: pickup.value,
    mockup_state: props.mockup?.state,
    can_refund: props.canRefund,
    can_cancel_online: actionKind.value === 'cancel',
    refund_hold: refundHold.value,
}));
const fallbackStatuses = computed(() =>
    statusOptions(statusOrder.value, props.statuses, props.orderRules, allowed, props.canOverride)
        .filter((o) => ['awaiting', 'preparing', 'custom', 'completed'].includes(o.status.role) && !o.reason)
        .map((o) => o.status),
);
const manualAvailable = computed(() => actions.value.some((a) => a.value === 'payment'));
const auxiliary = computed(() => actions.value.filter((a) => !enhanced.value || a.value === 'tracking'));
function reveal(id: string) {
    const el = document.getElementById(id);
    el?.scrollIntoView({ block: 'center' });
    el?.focus({ preventScroll: true });
}
async function openPayment() {
    if (manualAvailable.value) {
        form.action = 'payment';
        await nextTick();
        reveal('manual-payment-reference');
    } else reveal(document.getElementById('payment-action') ? 'payment-action' : 'order-payment');
}
onMounted(() => {
    if (location.hash === '#payment-action') openPayment();
});
const canWrite = () => allowed('orders.write');
</script>
<template>
    <Head :title="order.reference" />
    <PageHeader :title="order.reference" back-href="/admin/orders" :back-label="tr('Ordini', 'Orders')">
        <template #description>
            {{ tr('Copy that') }} {{ regionalDate(order.created_at) }} · {{ order.snapshot.name }}
        </template>
        <template #actions>
            <a
                v-if="afterSales?.canOpen"
                href="#after-sales"
                class="font-semibold text-mare-800 underline"
                @click="salesPanel?.open()"
                >{{ rt('Open after-sales case') }}</a
            >
            <a
                class="font-medium text-mare-800 underline"
                :href="`/admin/orders/${order.id}/documents/pdf?version=${order.commercial_revision}`"
                download
                >{{ tr('Download order PDF') }}</a
            >
            <form
                v-if="canWrite() && revisable"
                action="/admin/orders/drafts"
                method="post"
                @submit.prevent="change.post('/admin/orders/drafts')"
            >
                <input type="hidden" name="_token" :value="csrfToken" />
                <input type="hidden" name="order_id" :value="order.id" />
                <Button type="submit" variant="secondary" :disabled="change.processing">{{ tr('Edit order') }}</Button>
            </form>
            <form
                v-if="
                    canWrite() &&
                    receiptEnabled &&
                    order.status === 'placed' &&
                    !receiptStatus &&
                    (order.snapshot.payment.kind !== 'online_checkout' || order.payment_status === 'paid')
                "
                :action="path + '/receipt'"
                method="post"
                @submit.prevent="receipt.post(path + '/receipt', { preserveScroll: true })"
            >
                <input type="hidden" name="_token" :value="csrfToken" />
                <input type="hidden" name="native_form" :value="scopeFor('receipt')" />
                <Button type="submit" :disabled="receipt.processing" variant="secondary">{{
                    tr('Send summary')
                }}</Button>
            </form>
        </template>
    </PageHeader>
    <Alert v-for="error in extraErrors" :key="error" tone="error">{{ error }}</Alert>
    <Alert v-if="orderForms?.stale || operationLost || paymentActionChanged" tone="error">
        <p v-if="operationLost || paymentActionChanged">{{ tr('The selected operation is no longer available.') }}</p>
        <p v-for="(message, field) in orderForms?.errors" :key="field">{{ message }}</p>
        <details v-if="submittedDetails.length" class="text-zinc-900">
            <summary>{{ tr('Data sent') }}</summary>
            <dl class="mt-1 grid gap-1">
                <div v-for="entry in submittedDetails" :key="entry.label">
                    <dt class="font-semibold">{{ entry.label }}</dt>
                    <dd class="wrap-anywhere whitespace-pre-wrap">{{ entry.value }}</dd>
                </div>
            </dl>
        </details>
        <Link :href="path" class="w-fit font-semibold text-mare-800 underline">{{ tr('Reload your order') }}</Link>
    </Alert>
    <Alert v-if="order.status === 'cancelled'" tone="warning">
        {{ tr('Order cancelled · Payment:') }} {{ adminPaymentLabel(order).toLowerCase() }}
    </Alert>
    <section
        :aria-label="tr('Order Management')"
        :class="['grid gap-3 sm:grid-cols-2', modulePage.props.configuratorViews && mockup ? 'lg:grid-cols-3' : '']"
    >
        <div class="grid gap-2 rounded-xl border border-zinc-200 bg-white p-4 shadow-xs">
            <button
                type="button"
                class="group grid w-full gap-2 text-left enabled:cursor-pointer"
                :disabled="!enhanced || !allowed('orders.status', 'orders.write', 'payments.manage', 'payments.refund')"
                @click="statusDialog?.open(statusOrder)"
            >
                <span class="flex justify-between text-sm font-medium text-zinc-600"
                    >{{ tr('Order status') }} <span class="group-disabled:hidden">{{ tr('Edit  ▾') }}</span></span
                >
                <StatusLabel :name="statusName(order.display_status, pickup)" :color="order.display_status.color" />
            </button>
            <Link :href="path + '/status/history'" class="w-fit text-xs font-semibold text-mare-800 hover:underline">{{
                tr('Chronology of states')
            }}</Link>
        </div>
        <a
            :href="manualAvailable ? path + '?operation=payment#manual-payment-reference' : '#order-payment'"
            class="grid content-start gap-2 rounded-xl border border-zinc-200 bg-white p-4 shadow-xs hover:border-mare-600"
            @click.prevent="openPayment"
        >
            <span class="flex justify-between text-sm font-medium text-zinc-600"
                >{{ tr('Payment') }} <span>{{ manualAvailable ? tr('Recessed record') : tr('Details') }} →</span></span
            >
            <span
                class="font-semibold"
                :class="order.payment_status === 'paid' ? 'text-emerald-800' : 'text-zinc-900'"
                >{{ adminPaymentLabel(order) }}</span
            >
            <span class="text-xs text-zinc-600">{{ order.snapshot.payment.name }}</span>
        </a>
        <button
            v-if="modulePage.props.configuratorViews && mockup"
            type="button"
            :disabled="mockup.state === 'none'"
            class="grid content-start gap-2 rounded-xl border border-zinc-200 bg-white p-4 text-left shadow-xs enabled:cursor-pointer enabled:hover:border-mare-600"
            @click="reveal('order-mockup')"
        >
            <span class="flex justify-between text-sm font-medium text-zinc-600"
                >{{ tr('Mockup', 'Mockup') }} <span v-if="mockup.state !== 'none'">{{ tr('Manage →') }}</span></span
            >
            <span class="font-semibold">{{ mockupLabels[mockup.state] }}</span>
            <span v-if="mockup.state !== 'none'" class="text-xs text-zinc-600"
                >{{ mockup.files.length }} {{ tr('Annex') }}</span
            >
        </button>
    </section>
    <OrderStatusDialog
        ref="statusDialog"
        detail
        :statuses="statuses"
        :can-override="canOverride"
        :rules="orderRules"
        @payment="openPayment"
    />

    <EditorLayout aside-first>
        <Card :title="tr('Items')" :description="pieces + (pieces === 1 ? tr(' piece') : tr(' pieces'))" icon="cart">
            <OrderItems :snapshot="order.snapshot" :line-ids="lineIds" />
            <OrderTotals
                :snapshot="order.snapshot"
                class="w-full border-t border-zinc-200 pt-4 sm:ml-auto sm:max-w-xs"
            />
        </Card>
        <div
            id="order-mockup"
            tabindex="-1"
            v-if="modulePage.props.configuratorViews && mockup && mockup.state !== 'none'"
        >
            <ModuleView
                ref="mockupView"
                admin
                :extension="modulePage.props.configuratorViews"
                view="mockup"
                :data="{
                    proposal: mockup,
                    path: path + '/mockup',
                    writable:
                        allowed('mockups.manage') &&
                        order.status === 'placed' &&
                        order.display_status.role !== 'completed',
                }"
            >
                <template #fallback><span hidden></span></template>
            </ModuleView>
        </div>
        <Card
            v-if="
                modulePage.props.configuratorViews &&
                mockup &&
                allowed('mockups.approve') &&
                order.status === 'placed' &&
                order.display_status.role !== 'completed' &&
                manualApproval &&
                mockup.files.length &&
                !['confirmed', 'none'].includes(mockup.state)
            "
            :title="tr('Confirm receipt outside the site')"
            icon="document"
        >
            <form class="grid gap-3 text-sm" @submit.prevent="approve">
                <FormSelect
                    id="approval-channel"
                    :label="tr('Confirmation channel')"
                    v-model="approval.channel"
                    :options="[{ value: '', label: tr('Scegli il canale', 'Choose the channel') }, ...channels]"
                    required
                />
                <FormTextarea
                    id="approval-notes"
                    :label="tr('Internal Note on Confirmation')"
                    v-model="approval.notes"
                    maxlength="1500"
                    required
                />
                <label
                    ><FormCheckbox v-model="approval.confirm" required />
                    {{
                        tr('The customer approved the files of the current proposal. The sent link will be disabled.')
                    }}</label
                >
                <Alert v-if="approval.errors.mockup" tone="error">{{ approval.errors.mockup }}</Alert>
                <Button type="submit" :disabled="approval.processing || !approval.confirm">{{
                    tr('Register confirmation')
                }}</Button>
            </form></Card
        >
        <Card v-if="artworks.length" :title="tr('Customization files')" icon="document">
            <ul class="divide-y divide-zinc-100 text-sm">
                <li v-for="file in artworks" :key="file.id" class="grid gap-1 py-3 first:pt-0 last:pb-0">
                    <a
                        :href="path + '/artwork/' + file.id"
                        download
                        class="w-fit font-semibold wrap-anywhere text-mare-800 hover:underline"
                    >
                        {{ tr('Download') }} {{ file.filename }}
                    </a>
                    <p class="text-zinc-600">{{ file.label }}</p>
                    <p v-for="line in file.lines" :key="line.id" class="text-xs text-zinc-600">
                        {{ line.name }} · {{ line.code }}<template v-if="line.variant"> · {{ line.variant }}</template>
                        <strong v-if="line.quantity"> · {{ line.quantity }} {{ tr('pcs') }}</strong>
                        {{ tr('· Original Riga #') }}{{ line.id }}
                    </p>
                </li>
            </ul>
        </Card>
        <OrderParties :snapshot="order.snapshot" show-group>
            <template v-if="receiptStatus" #customer>
                <p class="border-t border-zinc-100 pt-3 text-sm">{{ tr('Summary by email ·') }} {{ receiptStatus }}</p>
            </template>
            <template v-if="!pickup && (order.tracking_carrier || order.tracking_code || order.tracking_url)" #delivery>
                <div class="grid gap-1 border-t border-zinc-100 pt-3 text-sm">
                    <h3 class="font-semibold text-zinc-900">{{ tr('Tracking') }}</h3>
                    <p class="wrap-anywhere">
                        {{ [order.tracking_carrier, order.tracking_code].filter(Boolean).join(' · ') }}
                    </p>
                    <a
                        v-if="order.tracking_url"
                        :href="order.tracking_url"
                        rel="noreferrer"
                        class="w-fit font-medium text-mare-800 hover:underline"
                        >{{ tr('Track shipment') }}</a
                    >
                </div>
            </template>
        </OrderParties>
        <AfterSales
            v-if="afterSales"
            ref="salesPanel"
            :key="order.id + '-' + afterSales.revision"
            admin
            :panel="afterSales"
            :snapshot="order.snapshot"
            :endpoint="'/admin/orders/' + order.id + '/returns'"
        />
        <AcceptedTerms v-if="acceptedTerms" :terms="acceptedTerms" />
        <OrderDocuments
            admin
            :files="documents"
            :writable="canWrite()"
            :revision="order.commercial_revision"
            :endpoint="`/admin/orders/${order.id}/documents`"
        />
        <Card id="order-payment" tabindex="-1" :title="tr('Payment')" icon="card">
            <dl class="grid gap-3 text-sm sm:grid-cols-3">
                <div>
                    <dt class="text-zinc-600">{{ tr('Method') }}</dt>
                    <dd class="font-medium text-zinc-900">{{ order.snapshot.payment.name }}</dd>
                </div>
                <div>
                    <dt class="text-zinc-600">{{ tr('Amount') }}</dt>
                    <dd class="font-medium text-zinc-900 tabular-nums">
                        {{ formats.money(order.gross_cents, order.currency) }}
                    </dd>
                </div>
                <div>
                    <dt class="text-zinc-600">{{ tr('Status') }}</dt>
                    <dd>
                        <Badge :variant="order.payment_status === 'paid' ? 'cielo' : 'sabbia'" dot>{{
                            adminPaymentLabel(order)
                        }}</Badge>
                    </dd>
                </div>
            </dl>
            <BankCoordinates
                v-if="order.gross_cents !== '0' && order.snapshot.payment.bank"
                :bank="order.snapshot.payment.bank"
                :order-reference="order.reference"
            />
            <p
                v-if="order.gross_cents !== '0' && order.snapshot.payment.instructions"
                class="text-sm whitespace-pre-line"
            >
                {{ order.snapshot.payment.instructions }}
            </p>
            <section v-if="manualPayment" class="grid gap-3 border-t border-zinc-200 pt-4">
                <h3 class="text-sm font-semibold">{{ tr('Registered income') }}</h3>
                <dl class="grid gap-3 text-sm sm:grid-cols-2">
                    <div>
                        <dt class="font-semibold">{{ tr('Amount') }}</dt>
                        <dd>{{ formats.money(manualPayment.amount_cents, manualPayment.currency) }}</dd>
                    </div>
                    <div>
                        <dt class="font-semibold">{{ tr('Method') }}</dt>
                        <dd>
                            {{ manualPayment.method_code === 'bank_transfer' ? tr('Bank transfer') : tr('Mark') }}
                        </dd>
                    </div>
                    <div>
                        <dt class="font-semibold">{{ tr('Recessed reference') }}</dt>
                        <dd class="break-words">{{ manualPayment.reference }}</dd>
                    </div>
                    <div>
                        <dt class="font-semibold">{{ tr('Registered by') }}</dt>
                        <dd>{{ manualPayment.administrator_name }} · {{ regionalDate(manualPayment.recorded_at) }}</dd>
                    </div>
                </dl>
            </section>
            <section v-if="onlinePayment" class="grid gap-3 border-t border-zinc-200 pt-4">
                <h3 class="text-sm font-semibold">
                    {{ onlinePayment.provider_id === 'payment-paypal' ? tr('PayPal Payment') : tr('Online payment') }}
                </h3>
                <p v-if="onlineRefund?.state !== 'succeeded'" class="text-sm">
                    {{ tr(onlinePaymentStatus[onlinePayment.state], englishOnlinePaymentStatus[onlinePayment.state]) }}
                </p>
                <p v-if="onlineRefund" class="text-sm">
                    {{ tr(onlineRefundStatus[onlineRefund.state], englishOnlineRefundStatus[onlineRefund.state]) }}
                </p>
                <p v-if="refundIssue === 'original-account'" class="text-sm text-amber-800">
                    {{
                        tr(
                            'The account or environment used for this payment is not connected. Check the status and manage the refund from the original account to the provider.',
                        )
                    }}
                </p>
                <p v-if="refundIssue && onlineRefund?.state === 'review'" class="text-sm text-zinc-600">
                    {{
                        refundIssue === 'capture-reversed'
                            ? tr('PayPal has discarded the cashout. Check the transaction before proceeding.')
                            : refundIssue === 'partial-or-ambiguous-refund'
                              ? tr('The provider reports a partial refund or more refunds. Check the payment.')
                              : tr("Check the refund in the provider's panel.")
                    }}
                </p>
                <p
                    v-if="
                        onlinePayment.cancel_requested_at &&
                        order.payment_status === 'pending' &&
                        order.status === 'placed'
                    "
                    class="text-sm"
                >
                    {{ tr('Cancellation is being verified.') }}
                </p>
                <dl v-if="paymentAttempt" class="grid gap-2 text-sm sm:grid-cols-[max-content_1fr]">
                    <dt class="font-semibold">{{ tr('Attempt') }}</dt>
                    <dd>#{{ paymentAttempt.id }}</dd>
                    <dt class="font-semibold">{{ tr('Reference provider') }}</dt>
                    <dd class="break-all">{{ paymentReference }}</dd>
                    <template v-if="paymentAttempt.session_id">
                        <dt class="font-semibold">{{ tr('Session') }}</dt>
                        <dd class="break-all">{{ paymentAttempt.session_id }}</dd>
                    </template>
                    <template v-if="paymentAttempt.transaction_id">
                        <dt class="font-semibold">{{ tr('Transaction') }}</dt>
                        <dd class="break-all">{{ paymentAttempt.transaction_id }}</dd>
                    </template>
                    <template v-if="paymentAttempt.refund_id">
                        <dt class="font-semibold">{{ tr('Refund') }}</dt>
                        <dd class="break-all">{{ paymentAttempt.refund_id }}</dd>
                    </template>
                </dl>
                <p v-if="paymentIssue === 'paid-before-expiry'" class="text-sm text-zinc-600">
                    {{ tr('The payment was confirmed before the end of the session.') }}
                </p>
                <p v-else-if="paymentIssue" class="text-sm text-zinc-600">
                    {{
                        onlinePayment.state === 'review'
                            ? tr("Check the attempt in the provider's panel.")
                            : tr('A new automatic verification is planned.')
                    }}
                </p>
                <form
                    v-if="
                        allowed('payments.manage') &&
                        ((order.payment_status === 'pending' && order.status === 'placed') ||
                            order.payment_status === 'paid')
                    "
                    :action="path + '/payment/reconcile'"
                    method="post"
                    @submit.prevent="reconciliation.post(path + '/payment/reconcile', { preserveScroll: true })"
                >
                    <input type="hidden" name="_token" :value="csrfToken" />
                    <input type="hidden" name="native_form" :value="scopeFor('reconcile')" />
                    <Button type="submit" :disabled="reconciliation.processing" variant="secondary">{{
                        tr('Check with the provider')
                    }}</Button>
                </form>
                <Alert v-if="reconcileErrors.payment" tone="error">
                    {{ reconcileErrors.payment }}
                </Alert>
                <details
                    v-if="allowed('payments.manage') && paymentAttempt?.recoverable"
                    :open="orderForms?.failed === 'recovery'"
                    class="rounded-lg border border-zinc-200 p-3 text-sm"
                >
                    <summary class="cursor-pointer font-semibold text-mare-800">
                        {{ tr('Recovers a session from the provider') }}
                    </summary>
                    <form
                        :action="path + '/attempts/' + paymentAttempt.id + '/session'"
                        method="post"
                        class="mt-3 grid gap-3"
                    >
                        <input type="hidden" name="_token" :value="csrfToken" />
                        <input type="hidden" name="native_form" :value="scopeFor('recovery')" />
                        <input type="hidden" name="status_revision" :value="order.status_revision" />
                        <FormInput
                            id="recover-provider-session"
                            name="session_id"
                            :label="tr('Provider session ID')"
                            :hint="tr('Search in the provider panel using the reference above.')"
                            :value="oldInput('recovery', 'session_id')"
                            :error="recoveryError"
                            maxlength="180"
                            autocomplete="off"
                            spellcheck="false"
                            :disabled="blocked('recovery')"
                            required
                        />
                        <Button type="submit" variant="secondary" :disabled="blocked('recovery')">{{
                            tr('Verification and colleague session')
                        }}</Button>
                    </form>
                </details>
                <Alert v-else-if="recoveryError && !blocked('recovery')" tone="error">
                    {{ recoveryError }}
                </Alert>
                <form
                    v-if="
                        allowed(actionKind === 'refund' ? 'payments.refund' : 'payments.manage') &&
                        actionKind &&
                        !paymentActionChanged
                    "
                    id="payment-action"
                    tabindex="-1"
                    :action="path + '/payment/' + actionKind"
                    method="post"
                    class="grid gap-3 border-t border-zinc-200 pt-4"
                    @submit.prevent="savePaymentAction"
                >
                    <input type="hidden" name="_token" :value="csrfToken" />
                    <input type="hidden" name="native_form" :value="scopeFor('payment')" />
                    <input type="hidden" name="payment_action" :value="actionKind" />
                    <input
                        type="hidden"
                        name="status_revision"
                        :value="blocked('payment') ? '' : paymentAction.status_revision"
                    />
                    <ModelInput
                        id="online-action-reason"
                        name="reason"
                        v-model="paymentAction.reason"
                        :label="actionKind === 'refund' ? tr('Reason for reimbursement') : tr('Reason for annulment')"
                        maxlength="1000"
                        :error="paymentErrors.reason"
                        required
                    />
                    <label class="flex items-center gap-2 text-sm">
                        <FormCheckbox v-model="paymentAction.confirm" name="confirm" value="true" required />
                        {{
                            actionKind === 'refund'
                                ? tr('I confirm the full refund')
                                : tr('I confirm the closure of the payment session')
                        }}
                    </label>
                    <Alert v-if="paymentErrors.confirm || paymentErrors.status_revision" tone="error">
                        {{ paymentErrors.confirm || paymentErrors.status_revision }}
                    </Alert>
                    <Button
                        type="submit"
                        class="justify-self-start"
                        variant="secondary"
                        :disabled="
                            paymentAction.processing || blocked('payment') || (enhanced && !paymentAction.confirm)
                        "
                    >
                        {{ actionKind === 'refund' ? tr('Request refund') : tr('Cancel payment') }}
                    </Button>
                </form>
            </section>
        </Card>
        <Card
            :title="tr('History and notes')"
            :description="tr('The internal notes are not visible to the customer.')"
            icon="list"
        >
            <form
                v-if="canWrite()"
                :action="path + '/notes'"
                method="post"
                class="grid gap-3 border-b border-zinc-200 pb-4"
                @submit.prevent="saveNote"
            >
                <input type="hidden" name="_token" :value="csrfToken" />
                <input type="hidden" name="native_form" :value="scopeFor('note')" />
                <input type="hidden" name="request_key" :value="blocked('note') ? '' : orderForms?.note_key" />
                <FormTextarea
                    id="order-note"
                    :label="tr('Add an internal note')"
                    :error="noteErrors.body"
                    name="body"
                    v-model="note.body"
                    :disabled="note.processing"
                    maxlength="2000"
                    rows="2"
                    required
                />
                <Alert v-if="noteErrors.request_key" tone="error">
                    {{ noteErrors.request_key }}
                </Alert>
                <Button
                    type="submit"
                    variant="secondary"
                    class="justify-self-start"
                    :disabled="note.processing || blocked('note') || (enhanced && !note.body.trim())"
                >
                    {{ tr('Add note') }}
                </Button>
            </form>
            <p v-if="!events.data.length" class="text-sm text-zinc-600">{{ tr('No registered operation.') }}</p>
            <ol v-else class="text-sm">
                <li
                    v-for="event in events.data"
                    :key="event.id"
                    class="relative ml-1.5 grid gap-1 border-l border-zinc-200 pb-5 pl-5 last:border-transparent last:pb-1"
                >
                    <span
                        aria-hidden="true"
                        class="absolute top-1 -left-1.5 size-3 rounded-full border-2 border-white"
                        :class="event.action === 'note' ? 'bg-zinc-400' : 'bg-mare-600'"
                    />
                    <div class="flex flex-wrap items-baseline justify-between gap-x-3">
                        <p class="font-semibold text-zinc-900">{{ labels[event.action] }}</p>
                        <p class="text-xs text-zinc-600">
                            {{ regionalDate(event.created_at) }}
                            <template v-if="event.administrator_name"> · {{ event.administrator_name }}</template>
                        </p>
                    </div>
                    <p v-if="event.note" class="wrap-anywhere whitespace-pre-wrap">{{ event.note }}</p>
                    <dl v-if="event.tracking" class="grid gap-1 text-zinc-700">
                        <div v-if="event.tracking.carrier" class="flex flex-wrap gap-x-2">
                            <dt class="font-medium">{{ tr('Carrier') }}</dt>
                            <dd class="wrap-anywhere">{{ event.tracking.carrier }}</dd>
                        </div>
                        <div v-if="event.tracking.code" class="flex flex-wrap gap-x-2">
                            <dt class="font-medium">{{ tr('Code') }}</dt>
                            <dd class="wrap-anywhere">{{ event.tracking.code }}</dd>
                        </div>
                        <div v-if="event.tracking.url" class="flex flex-wrap gap-x-2">
                            <dt class="font-medium">{{ tr('Tracking Links') }}</dt>
                            <dd class="wrap-anywhere">{{ event.tracking.url }}</dd>
                        </div>
                    </dl>
                </li>
            </ol>
            <CatalogPager page-key="events_page" :page="events" :label="tr('Pages order history')" />
        </Card>
        <Card v-if="history.data.length" :title="tr('Commercial history')" icon="list">
            <ul class="divide-y divide-zinc-100">
                <li v-for="entry in history.data" :key="entry.revision" class="grid gap-1 py-2 text-sm">
                    <Link
                        :href="'/admin/orders/' + order.id + '/history/' + entry.revision"
                        class="w-fit font-semibold text-mare-800 hover:underline"
                    >
                        {{
                            entry.revision ? tr('Revisione', 'Revision') + ' ' + entry.revision : tr('Manual creation')
                        }}
                    </Link>
                    <p>
                        {{ regionalDate(entry.created_at) }}
                        <span v-if="entry.admin_id">{{ tr('- Operator #') }}{{ entry.admin_id }}</span>
                    </p>
                    <p>{{ entry.reason }}</p>
                </li>
            </ul>
            <CatalogPager :page="history" :label="tr('Commercial historical pages')" />
        </Card>
        <details
            v-if="stockMovements.total"
            class="group rounded-xl border border-zinc-200 bg-white shadow-xs"
            :open="stockMovements.current_page > 1"
        >
            <summary
                class="flex cursor-pointer list-none items-center gap-3 px-5 py-4 [&::-webkit-details-marker]:hidden"
            >
                <span
                    class="grid size-8 shrink-0 place-items-center rounded-lg bg-mare-500/10 text-mare-800 ring-1 ring-mare-600/15"
                >
                    <Icon name="box" size="md" />
                </span>
                <h2 class="grow text-sm font-semibold text-zinc-900">{{ tr('Livestock movements') }}</h2>
                <span class="text-sm text-zinc-600">{{ stockMovements.total }}</span>
                <Icon name="chevron-down" size="md" class="text-zinc-500 transition-transform group-open:rotate-180" />
            </summary>
            <div class="border-t border-zinc-100 p-5">
                <table class="block w-full text-left text-sm md:table" role="table">
                    <thead
                        class="hidden border-b border-zinc-200 text-xs font-medium text-zinc-600 md:table-header-group"
                    >
                        <tr>
                            <th scope="col" class="px-2 py-2">{{ tr('Item') }}</th>
                            <th scope="col" class="px-2 py-2">{{ tr('Operation') }}</th>
                            <th scope="col" class="px-2 py-2 text-right">{{ tr('Variation') }}</th>
                            <th scope="col" class="px-2 py-2 text-right">{{ tr('Giacenza after the operation') }}</th>
                        </tr>
                    </thead>
                    <tbody class="block divide-y divide-zinc-100 md:table-row-group" role="rowgroup">
                        <tr
                            v-for="movement in stockMovements.data"
                            :key="movement.id"
                            class="grid grid-cols-2 gap-x-3 gap-y-2 py-3 md:table-row md:py-0"
                            role="row"
                        >
                            <td class="col-span-2 break-all font-semibold text-zinc-900 md:px-2 md:py-2" role="cell">
                                <a
                                    v-if="movement.line_id && movement.revision === order.commercial_revision"
                                    :href="'#order-line-' + movement.line_id"
                                    class="text-mare-800 underline underline-offset-2"
                                    >{{ movement.code }} {{ tr('- Riga! #') }}{{ movement.line_id }}</a
                                >
                                <a
                                    v-else-if="movement.line_id"
                                    :href="
                                        path + '/history/' + (movement.revision + 1) + '#order-line-' + movement.line_id
                                    "
                                    class="text-mare-800 underline underline-offset-2"
                                    >{{ movement.code }} {{ tr('- Riga! #') }}{{ movement.line_id }}</a
                                >
                                <span v-else>{{ movement.code }}</span>
                            </td>
                            <td class="col-span-2 md:px-2 md:py-2" role="cell">
                                {{ stockSources[movement.source] }}
                                <span v-if="movement.revision">
                                    {{ tr('· Revision Line') }} {{ movement.revision }}</span
                                >
                                <p class="text-xs text-zinc-600">{{ regionalDate(movement.created_at) }}</p>
                            </td>
                            <td class="tabular-nums md:px-2 md:py-2 md:text-right" role="cell">
                                <span class="block text-xs text-zinc-600 md:hidden">{{ tr('Variation') }}</span>
                                {{ movement.kind === 'debit' ? '−' : '+' }}{{ movement.quantity }}
                            </td>
                            <td class="tabular-nums md:px-2 md:py-2 md:text-right" role="cell">
                                <span class="block text-xs text-zinc-600 md:hidden">{{
                                    tr('Giacenza after the operation')
                                }}</span>
                                {{ movement.stock_after ?? '—' }}
                            </td>
                        </tr>
                    </tbody>
                </table>
                <CatalogPager page-key="stock_page" :page="stockMovements" :label="tr('Pages of stock movements')" />
            </div>
        </details>
        <template #aside>
            <Card
                v-if="auxiliary.length || selectedAvailable"
                :title="selectedAction?.label || (enhanced ? tr('Tracking') : tr('Next operation'))"
                icon="sliders"
            >
                <div v-if="!selectedAvailable" class="grid gap-2">
                    <Alert v-if="eventErrors.action" tone="error">{{ eventErrors.action }}</Alert>
                    <!-- Real links, so an operation can still be opened without JavaScript. -->
                    <a
                        v-for="(action, index) in auxiliary"
                        :key="action.value"
                        :href="path + '?operation=' + action.value"
                        :class="[buttonBase, buttonClasses(actionStyle(action.value, index), 'md', false, true)]"
                        @click.prevent="form.action = action.value"
                    >
                        {{ action.label }}
                    </a>
                </div>
                <form v-else :action="path + '/events'" method="post" class="grid gap-3" @submit.prevent="save">
                    <input type="hidden" name="_token" :value="csrfToken" />
                    <input type="hidden" name="native_form" :value="scopeFor('event')" />
                    <input type="hidden" name="request_key" :value="orderForms?.event_key" />
                    <input type="hidden" name="status_revision" :value="blocked('event') ? '' : form.status_revision" />
                    <input
                        type="hidden"
                        name="tracking_revision"
                        :value="blocked('event') ? '' : form.tracking_revision"
                    />
                    <input
                        type="hidden"
                        name="commercial_revision"
                        :value="blocked('event') ? '' : form.commercial_revision"
                    />
                    <input type="hidden" name="action" :value="form.action" />
                    <div class="flex flex-wrap items-center justify-between gap-2 text-sm">
                        <p class="font-semibold text-zinc-900">{{ selectedAction?.label }}</p>
                        <a
                            :href="path"
                            class="font-medium text-mare-800 hover:underline"
                            @click.prevent="
                                form.action = '';
                                form.clearErrors();
                            "
                            >{{ tr('Close') }}</a
                        >
                    </div>
                    <Alert v-if="eventErrors.action" tone="error">{{ eventErrors.action }}</Alert>
                    <template v-if="form.action === 'payment'">
                        <p class="text-sm">
                            {{ tr('Amount to be recorded:') }}
                            <strong>{{ formats.money(order.gross_cents, order.currency) }}</strong>
                        </p>
                        <ModelInput
                            id="manual-payment-reference"
                            name="payment_reference"
                            v-model="form.payment_reference"
                            maxlength="160"
                            :label="tr('Recessed reference')"
                            :error="eventErrors.payment_reference"
                            required
                        />
                    </template>
                    <template v-if="!pickup && (form.action === 'shipment' || form.action === 'tracking')">
                        <ModelInput
                            id="tracking-carrier"
                            name="tracking_carrier"
                            v-model="form.tracking_carrier"
                            maxlength="100"
                            :label="tr('Carrier')"
                            :error="eventErrors.tracking_carrier"
                            required
                        />
                        <ModelInput
                            id="tracking-code"
                            name="tracking"
                            v-model="form.tracking"
                            maxlength="120"
                            :label="tr('Tracking code')"
                            :error="eventErrors.tracking"
                        />
                        <ModelInput
                            id="tracking-url"
                            name="tracking_url"
                            v-model="form.tracking_url"
                            type="url"
                            maxlength="2048"
                            :label="tr('Tracking Links')"
                            :error="eventErrors.tracking_url"
                        />
                    </template>
                    <ModelInput
                        id="order-reason"
                        name="reason"
                        v-model="form.reason"
                        :label="form.action === 'cancel' ? tr('Reason for annulment') : tr('Internal note')"
                        maxlength="1000"
                        :error="eventErrors.reason"
                        :required="form.action === 'cancel'"
                    />
                    <label v-if="canOverride && form.action === 'shipment'" class="text-sm"
                        ><FormCheckbox v-model="form.override" name="override" value="true" />
                        {{ tr('Derogate to store rules · motivates in note') }}</label
                    >
                    <label class="flex items-center gap-2 text-sm"
                        ><FormCheckbox v-model="form.confirm" name="confirm" value="true" required />
                        {{ tr('I confirm the operation') }}</label
                    >
                    <Alert v-if="eventErrors.confirm" tone="error">
                        {{ eventErrors.confirm }}
                    </Alert>
                    <Alert v-if="eventErrors.request_key" tone="error">
                        {{ eventErrors.request_key }}
                    </Alert>
                    <Alert v-if="eventErrors.commercial_revision" tone="error">
                        {{ eventErrors.commercial_revision }}
                    </Alert>
                    <Alert v-if="eventErrors.status_revision" tone="error">
                        {{ eventErrors.status_revision }}
                    </Alert>
                    <Alert v-if="eventErrors.tracking_revision" tone="error">
                        {{ eventErrors.tracking_revision }}
                    </Alert>
                    <Button
                        type="submit"
                        :variant="form.action === 'cancel' ? 'danger' : 'primary'"
                        :disabled="
                            form.processing || !selectedAvailable || blocked('event') || (enhanced && !form.confirm)
                        "
                        >{{ selectedAction?.label }}</Button
                    >
                </form>
            </Card>
            <Card v-if="!enhanced && fallbackStatuses.length" :title="tr('Order status')" icon="users">
                <form
                    v-if="allowed('orders.status') && statuses.length"
                    :action="path + '/status/current'"
                    method="post"
                    class="grid gap-3"
                    @submit.prevent="
                        !blocked('progress') && progress.put(path + '/status/current', { preserveScroll: true })
                    "
                >
                    <input type="hidden" name="_method" value="PUT" />
                    <input type="hidden" name="_token" :value="csrfToken" />
                    <input type="hidden" name="native_form" :value="scopeFor('progress')" />
                    <input
                        type="hidden"
                        name="status_revision"
                        :value="blocked('progress') ? '' : progress.status_revision"
                    />
                    <input
                        type="hidden"
                        name="commercial_revision"
                        :value="blocked('progress') ? '' : progress.commercial_revision"
                    />
                    <FormSelect
                        id="current-order-status"
                        name="status_id"
                        :label="tr('Order status')"
                        :model-value="String(progress.status_id)"
                        :options="
                            fallbackStatuses.map((status) => ({ value: String(status.id), label: status.name_it }))
                        "
                        :error="progressErrors.status_id"
                        @update:model-value="progress.status_id = Number($event)"
                    />
                    <FormTextarea
                        id="status-comment"
                        :label="tr('Internal comment')"
                        name="comment"
                        v-model="progress.comment"
                        maxlength="1500"
                        :error="progressErrors.comment"
                    />
                    <label
                        v-if="canOverride && statuses.some((s) => s.id === progress.status_id && s.production)"
                        class="text-sm"
                        ><FormCheckbox v-model="progress.override" name="override" value="true" />
                        {{ tr('Derogate to production rules · motivates in the internal comment') }}</label
                    >
                    <label v-if="statuses.some((s) => s.id === progress.status_id && s.notify)" class="text-sm"
                        ><FormCheckbox name="notify" value="true" v-model="progress.notify" />
                        {{ tr('Notification of the customer by email') }}</label
                    >
                    <label v-if="progress.notify && progress.comment && !progress.override" class="text-sm"
                        ><FormCheckbox name="include_comment" value="true" v-model="progress.include_comment" />
                        {{ tr('Include comment in the email') }}</label
                    >
                    <Alert v-if="progressErrors.status_revision || progressErrors.commercial_revision" tone="error">
                        {{ progressErrors.status_revision || progressErrors.commercial_revision }}
                    </Alert>
                    <Button
                        type="submit"
                        variant="secondary"
                        :disabled="progress.processing || blocked('progress') || (enhanced && !progress.isDirty)"
                        >{{ tr('Refresh status') }}</Button
                    >
                </form>
                <Link
                    :href="'/admin/orders/' + order.id + '/status/history'"
                    class="w-fit text-sm font-semibold text-mare-800 hover:underline"
                    >{{ tr('Chronology of states') }}</Link
                >
            </Card>
        </template>
    </EditorLayout>
</template>
