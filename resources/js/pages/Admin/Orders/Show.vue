<script setup lang="ts">
import FormCheckbox from '../../../components/FormCheckbox.vue';
import { useAdminPermissions } from '../../../composables/adminPermissions';
import { useOrderPaymentAction } from '../../../composables/orderPaymentAction';
import { useRegionalDate } from '../../../composables/regionalDate';
import { Head, Link, setLayoutProps, useForm } from '@inertiajs/vue3';
import { computed, onMounted, ref, watch } from 'vue';

import Button from '../../../components/Button.vue';
import Card from '../../../components/Card.vue';
import FormTextarea from '../../../components/FormTextarea.vue';
import FormInput from '../../../components/FormInput.vue';
import FormSelect from '../../../components/FormSelect.vue';
import ModelInput from '../../../components/catalog/ModelInput.vue';
import CatalogPager from '../../../components/catalog/CatalogPager.vue';
import OrderDetails from '../../../components/orders/OrderDetails.vue';
import { minorMoney, type Page } from '../../../types/catalog';
import {
    onlinePaymentStatus,
    onlineRefundStatus,
    type OnlinePayment,
    type OnlineRefund,
    type Order,
    type OrderStatus,
} from '../../../types/orders';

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
    legacy: 'Ordine precedente alla registrazione dei movimenti',
    confirmation: 'Conferma ordine',
    revision: 'Modifica ordine',
    cancellation: 'Annullamento',
    refund: 'Rimborso',
    expiry: 'Chiusura pagamento',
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
const props = defineProps<{
    artworks: {
        id: number;
        label: string;
        filename: string;
        lines: { id: number; name: string; code: string; quantity: number; variant: string }[];
    }[];
    order: Order;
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
    csrfToken: string;
    orderForms: {
        operation: string;
        event_key: string;
        note_key: string;
        failed: string;
        input: Record<string, string>;
        errors: Record<string, string>;
        stale: boolean;
    } | null;
}>();
setLayoutProps({ title: props.order.reference });
const path = '/admin/orders/' + props.order.id;
const enhanced = ref(false);
onMounted(() => {
    enhanced.value = true;
});

function oldInput(scope: string, field: string) {
    return props.orderForms?.failed === scope ? props.orderForms.input[field] : undefined;
}
function errors(scope: string, local: Record<string, string | undefined>) {
    return { ...(props.orderForms?.failed === scope ? props.orderForms.errors : {}), ...local };
}
function blocked(scope: string) {
    return props.orderForms?.failed === scope && props.orderForms.stale;
}
function scopeFor(formName: string) {
    return formName + ':' + props.order.id;
}
const restoredAction = props.orderForms?.operation ?? '';
const labels = {
    preparation: 'Preparazione avviata',
    payment: 'Pagamento registrato',
    shipment: 'Spedizione registrata',
    delivery: 'Consegna registrata',
    cancel: 'Ordine annullato',
    refund: 'Rimborso confermato',
    tracking: 'Tracciamento aggiornato',
    note: 'Nota interna',
};
const form = useForm({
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
    commercial_revision: props.order.commercial_revision,
    status_id: Number(oldInput('progress', 'status_id')) || props.order.display_status.id,
    status_revision: props.order.status_revision,
});
watch(
    () => form.action,
    (action) => {
        form.confirm = false;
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
const supplier = useForm({
    action: 'confirm_supplier',
    commercial_revision: props.order.commercial_revision,
    confirm: false,
});
const receipt = useForm({});
const reconciliation = useForm({ payment: '' });
const eventErrors = computed(() => errors('event', form.errors));
const noteErrors = computed(() => errors('note', note.errors));
const progressErrors = computed(() => errors('progress', progress.errors));
const reconcileErrors = computed(() => errors('reconcile', reconciliation.errors));
const recoveryError = computed(() => errors('recovery', {}).session_id);
const refundHold = computed(() => ['queued', 'pending', 'review'].includes(props.onlineRefund?.state ?? ''));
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
const actions = computed(() => {
    const order = props.order;
    if (order.status === 'cancelled') return [];
    const unshipped = order.fulfillment_status === 'pending' || order.fulfillment_status === 'preparing';
    const online = order.snapshot.payment.kind === 'online_checkout';
    const result = [];
    if (order.fulfillment_status === 'pending' && order.payment_status !== 'refunded')
        result.push({ value: 'preparation', label: 'Avvia preparazione' });
    if (
        ['bank_transfer', 'cash_on_delivery'].includes(order.snapshot.payment.kind) &&
        order.payment_status === 'pending'
    )
        result.push({ value: 'payment', label: 'Registra pagamento' });
    if (
        order.fulfillment_status === 'preparing' &&
        !refundHold.value &&
        ((!online && (order.snapshot.payment.kind !== 'bank_transfer' || order.gross_cents === '0')) ||
            order.payment_status === 'paid')
    ) {
        result.push({ value: 'shipment', label: 'Registra spedizione' });
    }
    if (order.fulfillment_status === 'shipped') result.push({ value: 'delivery', label: 'Registra consegna' });
    if (order.fulfillment_status === 'shipped' || order.fulfillment_status === 'delivered')
        result.push({ value: 'tracking', label: 'Aggiorna tracciamento' });
    if (!online && order.payment_status === 'pending' && unshipped)
        result.push({ value: 'cancel', label: 'Annulla ordine' });
    return order.supplier_pending ? result.filter((item) => item.value === 'cancel') : result;
});
const selectedAvailable = computed(() => actions.value.some((action) => action.value === form.action));
const operationLost = computed(() => props.orderForms?.failed === 'event' && !selectedAvailable.value);
const submittedFields = {
    reason: 'Nota o motivo',
    tracking_carrier: 'Corriere',
    tracking: 'Codice di tracciamento',
    tracking_url: 'Link di tracciamento',
    payment_reference: 'Riferimento incasso',
    session_id: 'ID sessione del provider',
    body: 'Nota interna',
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
const allowed = useAdminPermissions();
const canWrite = () => allowed('orders.write');
</script>
<template>
    <section v-if="artworks.length" class="grid gap-2">
        <h2 class="font-semibold">File di personalizzazione</h2>
        <ul class="grid gap-3">
            <li v-for="file in artworks" :key="file.id">
                <a :href="path + '/artwork/' + file.id" download class="underline">
                    {{ file.label }} · {{ file.filename }}
                    <span v-for="line in file.lines" :key="line.id" class="block text-sm">
                        {{ line.name }} · {{ line.code }} <span v-if="line.variant">· {{ line.variant }}</span> <strong
                            v-if="line.quantity"
                            >· {{ line.quantity }} pz</strong
                        >
                        · Riga originale #{{ line.id }}
                    </span>
                </a>
            </li>
        </ul>
    </section>
    <Head :title="order.reference" />
    <section v-if="order.supplier_pending && order.status === 'placed'" class="grid gap-3 rounded-lg bg-amber-50 p-4">
        <p>Pagamento sospeso fino alla conferma della disponibilità del fornitore.</p>
        <form
            v-if="canWrite()"
            class="grid gap-2"
            @submit.prevent="supplier.post(path + '/events', { preserveState: 'errors' })"
        >
            <label
                ><input v-model="supplier.confirm" type="checkbox" required /> Ho verificato la disponibilità di tutte
                le righe dell’ordine.</label
            >
            <button
                class="justify-self-start rounded-lg bg-brand-800 px-4 py-2 text-white"
                :disabled="!supplier.confirm || supplier.processing"
            >
                Conferma e abilita il pagamento
            </button>
            <p v-if="supplier.errors.action">{{ supplier.errors.action }}</p>
        </form>
    </section>
    <h1 v-if="!enhanced" class="text-lg font-semibold">{{ order.reference }}</h1>
    <Link href="/admin/orders" class="w-fit text-sm font-medium text-brand-800 hover:underline">← Ordini</Link>
    <div class="flex flex-wrap items-center justify-between gap-3">
        <p class="text-sm">{{ order.snapshot.name }} · {{ order.snapshot.email }}</p>
        <div class="flex flex-wrap gap-3">
            <form
                v-if="canWrite() && revisable"
                action="/admin/orders/drafts"
                method="post"
                @submit.prevent="change.post('/admin/orders/drafts')"
            >
                <input type="hidden" name="_token" :value="csrfToken" />
                <input type="hidden" name="order_id" :value="order.id" />
                <Button type="submit" variant="cielo" :disabled="change.processing">Modifica ordine</Button>
            </form>
            <form
                v-if="
                    canWrite() &&
                    receiptEnabled &&
                    order.status === 'placed' &&
                    !receiptStatus &&
                    (!onlinePayment || order.payment_status === 'paid')
                "
                :action="path + '/receipt'"
                method="post"
                @submit.prevent="receipt.post(path + '/receipt', { preserveScroll: true })"
            >
                <input type="hidden" name="_token" :value="csrfToken" />
                <input type="hidden" name="native_form" :value="scopeFor('receipt')" />
                <Button type="submit" :disabled="receipt.processing" variant="sabbia">Invia riepilogo</Button>
            </form>
        </div>
        <p v-for="error in extraErrors" :key="error" role="alert" class="text-sm text-red-700">
            {{ error }}
        </p>
    </div>
    <div
        v-if="orderForms?.stale || operationLost || paymentActionChanged"
        class="grid gap-1 text-sm text-red-700"
        role="alert"
    >
        <p v-if="operationLost || paymentActionChanged">L’operazione selezionata non è più disponibile.</p>
        <p v-for="(message, field) in orderForms?.errors" :key="field">{{ message }}</p>
        <details v-if="submittedDetails.length" class="text-zinc-900">
            <summary>Dati inviati</summary>
            <dl class="mt-1 grid gap-1">
                <div v-for="entry in submittedDetails" :key="entry.label">
                    <dt class="font-semibold">{{ entry.label }}</dt>
                    <dd class="wrap-anywhere whitespace-pre-wrap">{{ entry.value }}</dd>
                </div>
            </dl>
        </details>
        <Link :href="path" class="w-fit font-semibold text-brand-800 underline">Ricarica l’ordine</Link>
    </div>
    <p v-if="receiptStatus" class="text-sm">Riepilogo via email · {{ receiptStatus }}</p>
    <Card v-if="onlinePayment" title="Pagamento online">
        <p v-if="onlineRefund?.state !== 'succeeded'" class="text-sm">
            {{ onlinePaymentStatus[onlinePayment.state] }}
        </p>
        <p v-if="onlineRefund" class="text-sm">{{ onlineRefundStatus[onlineRefund.state] }}</p>
        <p v-if="refundIssue && onlineRefund?.state === 'review'" class="text-sm text-zinc-600">
            {{
                refundIssue === 'partial-or-ambiguous-refund'
                    ? 'Il provider segnala un rimborso parziale o più rimborsi. Controlla il pagamento.'
                    : 'Controlla il rimborso nel pannello del provider.'
            }}
        </p>
        <p
            v-if="onlinePayment.cancel_requested_at && order.payment_status === 'pending' && order.status === 'placed'"
            class="text-sm"
        >
            Annullamento in verifica.
        </p>
        <dl v-if="paymentAttempt" class="grid gap-2 text-sm sm:grid-cols-[max-content_1fr]">
            <dt class="font-semibold">Tentativo</dt>
            <dd>#{{ paymentAttempt.id }}</dd>
            <dt class="font-semibold">Riferimento provider</dt>
            <dd class="break-all">{{ paymentReference }}</dd>
            <template v-if="paymentAttempt.session_id">
                <dt class="font-semibold">Sessione</dt>
                <dd class="break-all">{{ paymentAttempt.session_id }}</dd>
            </template>
            <template v-if="paymentAttempt.transaction_id">
                <dt class="font-semibold">Transazione</dt>
                <dd class="break-all">{{ paymentAttempt.transaction_id }}</dd>
            </template>
            <template v-if="paymentAttempt.refund_id">
                <dt class="font-semibold">Rimborso</dt>
                <dd class="break-all">{{ paymentAttempt.refund_id }}</dd>
            </template>
        </dl>
        <p v-if="paymentIssue === 'paid-before-expiry'" class="text-sm text-zinc-600">
            Il pagamento è stato confermato prima della chiusura della sessione.
        </p>
        <p v-else-if="paymentIssue" class="text-sm text-zinc-600">
            {{
                onlinePayment.state === 'review'
                    ? 'Verifica il tentativo nel pannello del provider.'
                    : 'È prevista una nuova verifica automatica.'
            }}
        </p>
        <form
            v-if="
                canWrite() &&
                ((order.payment_status === 'pending' && order.status === 'placed') || order.payment_status === 'paid')
            "
            :action="path + '/payment/reconcile'"
            method="post"
            @submit.prevent="reconciliation.post(path + '/payment/reconcile', { preserveScroll: true })"
        >
            <input type="hidden" name="_token" :value="csrfToken" />
            <input type="hidden" name="native_form" :value="scopeFor('reconcile')" />
            <Button type="submit" :disabled="reconciliation.processing" variant="cielo"
                >Verifica con il provider</Button
            >
        </form>
        <p v-if="reconcileErrors.payment" class="text-sm text-red-700" role="alert">
            {{ reconcileErrors.payment }}
        </p>
        <details
            v-if="canWrite() && paymentAttempt?.recoverable"
            :open="orderForms?.failed === 'recovery'"
            class="rounded-lg border border-zinc-200 p-3 text-sm"
        >
            <summary class="cursor-pointer font-semibold text-brand-800">Recupera una sessione dal provider</summary>
            <form :action="path + '/attempts/' + paymentAttempt.id + '/session'" method="post" class="mt-3 grid gap-3">
                <input type="hidden" name="_token" :value="csrfToken" />
                <input type="hidden" name="native_form" :value="scopeFor('recovery')" />
                <input type="hidden" name="status_revision" :value="order.status_revision" />
                <FormInput
                    id="recover-provider-session"
                    name="session_id"
                    label="ID sessione del provider"
                    hint="Cerca nel pannello del provider usando il riferimento riportato sopra."
                    :value="oldInput('recovery', 'session_id')"
                    :error="recoveryError"
                    maxlength="180"
                    autocomplete="off"
                    spellcheck="false"
                    :disabled="blocked('recovery')"
                    required
                />
                <Button type="submit" variant="cielo" :disabled="blocked('recovery')"
                    >Verifica e collega sessione</Button
                >
            </form>
        </details>
        <p v-else-if="recoveryError && !blocked('recovery')" class="text-sm text-red-700" role="alert">
            {{ recoveryError }}
        </p>
        <form
            v-if="canWrite() && actionKind && !paymentActionChanged"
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
                :label="actionKind === 'refund' ? 'Motivo del rimborso' : 'Motivo dell’annullamento'"
                maxlength="1000"
                :error="paymentErrors.reason"
                required
            />
            <label class="flex items-center gap-2 text-sm">
                <FormCheckbox v-model="paymentAction.confirm" name="confirm" value="true" required />
                {{
                    actionKind === 'refund'
                        ? 'Confermo il rimborso integrale'
                        : 'Confermo la chiusura della sessione di pagamento'
                }}
            </label>
            <p v-if="paymentErrors.confirm || paymentErrors.status_revision" class="text-sm text-red-700" role="alert">
                {{ paymentErrors.confirm || paymentErrors.status_revision }}
            </p>
            <Button
                type="submit"
                class="justify-self-start"
                variant="sabbia"
                :disabled="paymentAction.processing || blocked('payment') || (enhanced && !paymentAction.confirm)"
            >
                {{ actionKind === 'refund' ? 'Richiedi rimborso' : 'Annulla pagamento' }}
            </Button>
        </form>
    </Card>
    <OrderDetails :order="order" :line-ids="lineIds" />
    <div class="grid items-start gap-4 lg:grid-cols-2">
        <Card title="Stato visibile al cliente">
            <form
                v-if="canWrite() && statuses.length"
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
                    label="Stato ordine"
                    :model-value="String(progress.status_id)"
                    :options="statuses.map((status) => ({ value: String(status.id), label: status.name_it }))"
                    :error="progressErrors.status_id"
                    @update:model-value="progress.status_id = Number($event)"
                />
                <p
                    v-if="progressErrors.status_revision || progressErrors.commercial_revision"
                    role="alert"
                    class="text-sm text-red-700"
                >
                    {{ progressErrors.status_revision || progressErrors.commercial_revision }}
                </p>
                <Button
                    type="submit"
                    class="justify-self-start"
                    :disabled="progress.processing || blocked('progress') || (enhanced && !progress.isDirty)"
                    >Aggiorna stato</Button
                >
            </form>
            <Link
                :href="'/admin/orders/' + order.id + '/status/history'"
                class="w-fit text-sm font-semibold text-brand-800 hover:underline"
                >Cronologia degli stati</Link
            >
        </Card>
        <Card v-if="manualPayment" title="Incasso registrato">
            <dl class="grid gap-3 text-sm sm:grid-cols-2">
                <div>
                    <dt class="font-semibold">Importo</dt>
                    <dd>{{ minorMoney(manualPayment.amount_cents, manualPayment.currency) }}</dd>
                </div>
                <div>
                    <dt class="font-semibold">Metodo</dt>
                    <dd>
                        {{ manualPayment.method_code === 'bank_transfer' ? 'Bonifico bancario' : 'Contrassegno' }}
                    </dd>
                </div>
                <div>
                    <dt class="font-semibold">Riferimento incasso</dt>
                    <dd class="break-words">{{ manualPayment.reference }}</dd>
                </div>
                <div>
                    <dt class="font-semibold">Registrato da</dt>
                    <dd>{{ manualPayment.administrator_name }} · {{ regionalDate(manualPayment.recorded_at) }}</dd>
                </div>
            </dl>
        </Card>
        <Card v-if="canWrite() && actions.length" title="Aggiorna ordine">
            <ul v-if="!enhanced && !selectedAvailable" class="grid gap-2 text-sm">
                <li v-for="action in actions" :key="action.value">
                    <Link
                        :href="path + '?operation=' + action.value"
                        class="font-semibold text-brand-800 hover:underline"
                    >
                        {{ action.label }}
                    </Link>
                </li>
            </ul>
            <form
                v-if="enhanced || selectedAvailable"
                :action="path + '/events'"
                method="post"
                class="grid gap-3"
                @submit.prevent="save"
            >
                <input type="hidden" name="_token" :value="csrfToken" />
                <input type="hidden" name="native_form" :value="scopeFor('event')" />
                <input type="hidden" name="request_key" :value="orderForms?.event_key" />
                <input type="hidden" name="status_revision" :value="blocked('event') ? '' : form.status_revision" />
                <input type="hidden" name="tracking_revision" :value="blocked('event') ? '' : form.tracking_revision" />
                <input
                    type="hidden"
                    name="commercial_revision"
                    :value="blocked('event') ? '' : form.commercial_revision"
                />
                <input v-if="!enhanced" type="hidden" name="action" :value="form.action" />
                <div v-if="!enhanced" class="flex flex-wrap justify-between gap-2 text-sm">
                    <p class="font-semibold">
                        {{ actions.find((item) => item.value === form.action)?.label }}
                    </p>
                    <Link :href="path" class="font-semibold text-brand-800 hover:underline">Cambia operazione</Link>
                </div>
                <FormSelect
                    v-if="enhanced"
                    id="order-action"
                    name="action"
                    v-model="form.action"
                    label="Operazione"
                    :options="[{ value: '', label: 'Seleziona' }, ...actions]"
                    :error="eventErrors.action"
                    required
                />
                <p v-if="!enhanced && eventErrors.action" role="alert" class="text-sm text-red-700">
                    {{ eventErrors.action }}
                </p>
                <template v-if="form.action === 'payment'">
                    <p class="text-sm">
                        Importo da registrare:
                        <strong>{{ minorMoney(order.gross_cents, order.currency) }}</strong>
                    </p>
                    <ModelInput
                        id="manual-payment-reference"
                        name="payment_reference"
                        v-model="form.payment_reference"
                        maxlength="160"
                        label="Riferimento incasso"
                        :error="eventErrors.payment_reference"
                        required
                    />
                </template>
                <template v-if="form.action === 'shipment' || form.action === 'tracking'">
                    <ModelInput
                        id="tracking-carrier"
                        name="tracking_carrier"
                        v-model="form.tracking_carrier"
                        maxlength="100"
                        label="Corriere"
                        :error="eventErrors.tracking_carrier"
                        required
                    />
                    <ModelInput
                        id="tracking-code"
                        name="tracking"
                        v-model="form.tracking"
                        maxlength="120"
                        label="Codice di tracciamento"
                        :error="eventErrors.tracking"
                    />
                    <ModelInput
                        id="tracking-url"
                        name="tracking_url"
                        v-model="form.tracking_url"
                        type="url"
                        maxlength="2048"
                        label="Link di tracciamento"
                        :error="eventErrors.tracking_url"
                    />
                </template>
                <ModelInput
                    id="order-reason"
                    name="reason"
                    v-model="form.reason"
                    :label="form.action === 'cancel' ? 'Motivo dell’annullamento' : 'Nota interna'"
                    maxlength="1000"
                    :error="eventErrors.reason"
                    :required="form.action === 'cancel'"
                />
                <label class="flex items-center gap-2 text-sm"
                    ><FormCheckbox v-model="form.confirm" name="confirm" value="true" required /> Confermo
                    l’operazione</label
                >
                <p v-if="eventErrors.confirm" role="alert" class="text-sm text-red-700">
                    {{ eventErrors.confirm }}
                </p>
                <p v-if="eventErrors.request_key" role="alert" class="text-sm text-red-700">
                    {{ eventErrors.request_key }}
                </p>
                <p v-if="eventErrors.commercial_revision" role="alert" class="text-sm text-red-700">
                    {{ eventErrors.commercial_revision }}
                </p>
                <p v-if="eventErrors.status_revision" role="alert" class="text-sm text-red-700">
                    {{ eventErrors.status_revision }}
                </p>
                <p v-if="eventErrors.tracking_revision" role="alert" class="text-sm text-red-700">
                    {{ eventErrors.tracking_revision }}
                </p>
                <Button
                    type="submit"
                    class="justify-self-start"
                    :disabled="form.processing || !selectedAvailable || blocked('event') || (enhanced && !form.confirm)"
                    >Salva operazione</Button
                >
            </form>
        </Card>
        <Card title="Cronologia">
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
                    label="Nota interna"
                    :error="noteErrors.body"
                    name="body"
                    v-model="note.body"
                    :disabled="note.processing"
                    maxlength="2000"
                    rows="3"
                    required
                />
                <p v-if="noteErrors.request_key" role="alert" class="text-sm text-red-700">
                    {{ noteErrors.request_key }}
                </p>
                <Button
                    type="submit"
                    class="justify-self-start"
                    :disabled="note.processing || blocked('note') || (enhanced && !note.body.trim())"
                >
                    Aggiungi nota
                </Button>
            </form>
            <p v-if="!events.data.length" class="text-sm text-zinc-600">Nessuna operazione registrata.</p>
            <ul v-else class="divide-y divide-zinc-100 text-sm">
                <li v-for="event in events.data" :key="event.id" class="grid gap-1 py-3">
                    <p class="font-semibold">{{ labels[event.action] }}</p>
                    <p class="text-zinc-600">
                        {{ regionalDate(event.created_at) }}
                        <template v-if="event.administrator_name"> · {{ event.administrator_name }}</template>
                    </p>
                    <p v-if="event.note" class="wrap-anywhere whitespace-pre-wrap">{{ event.note }}</p>
                    <dl v-if="event.tracking" class="grid gap-1 text-zinc-700">
                        <div v-if="event.tracking.carrier" class="flex flex-wrap gap-x-2">
                            <dt class="font-medium">Corriere</dt>
                            <dd class="wrap-anywhere">{{ event.tracking.carrier }}</dd>
                        </div>
                        <div v-if="event.tracking.code" class="flex flex-wrap gap-x-2">
                            <dt class="font-medium">Codice</dt>
                            <dd class="wrap-anywhere">{{ event.tracking.code }}</dd>
                        </div>
                        <div v-if="event.tracking.url" class="flex flex-wrap gap-x-2">
                            <dt class="font-medium">Link di tracciamento</dt>
                            <dd class="wrap-anywhere">{{ event.tracking.url }}</dd>
                        </div>
                    </dl>
                </li>
            </ul>
            <CatalogPager page-key="events_page" :page="events" label="Pagine cronologia ordine" />
        </Card>
    </div>
    <Card v-if="stockMovements.total" title="Movimenti di giacenza">
        <table class="block w-full text-left text-sm md:table" role="table">
            <thead class="hidden border-b border-zinc-200 text-xs font-medium text-zinc-600 md:table-header-group">
                <tr>
                    <th scope="col" class="px-2 py-2">Articolo</th>
                    <th scope="col" class="px-2 py-2">Operazione</th>
                    <th scope="col" class="px-2 py-2 text-right">Variazione</th>
                    <th scope="col" class="px-2 py-2 text-right">Giacenza dopo l’operazione</th>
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
                            class="text-brand-800 underline underline-offset-2"
                            >{{ movement.code }} · Riga #{{ movement.line_id }}</a
                        >
                        <a
                            v-else-if="movement.line_id"
                            :href="path + '/history/' + (movement.revision + 1) + '#order-line-' + movement.line_id"
                            class="text-brand-800 underline underline-offset-2"
                            >{{ movement.code }} · Riga #{{ movement.line_id }}</a
                        >
                        <span v-else>{{ movement.code }}</span>
                    </td>
                    <td class="col-span-2 md:px-2 md:py-2" role="cell">
                        {{ stockSources[movement.source] }}
                        <span v-if="movement.revision"> · Riga della revisione {{ movement.revision }}</span>
                        <p class="text-xs text-zinc-600">{{ regionalDate(movement.created_at) }}</p>
                    </td>
                    <td class="tabular-nums md:px-2 md:py-2 md:text-right" role="cell">
                        <span class="block text-xs text-zinc-600 md:hidden">Variazione</span>
                        {{ movement.kind === 'debit' ? '−' : '+' }}{{ movement.quantity }}
                    </td>
                    <td class="tabular-nums md:px-2 md:py-2 md:text-right" role="cell">
                        <span class="block text-xs text-zinc-600 md:hidden">Giacenza dopo l’operazione</span>
                        {{ movement.stock_after ?? '—' }}
                    </td>
                </tr>
            </tbody>
        </table>
        <CatalogPager page-key="stock_page" :page="stockMovements" label="Pagine movimenti di giacenza" />
    </Card>
    <Card v-if="history.data.length" title="Storico commerciale">
        <ul class="divide-y divide-zinc-100">
            <li v-for="entry in history.data" :key="entry.revision" class="grid gap-1 py-2 text-sm">
                <Link
                    :href="'/admin/orders/' + order.id + '/history/' + entry.revision"
                    class="w-fit font-semibold text-brand-800 hover:underline"
                >
                    {{ entry.revision ? 'Revisione ' + entry.revision : 'Creazione manuale' }}
                </Link>
                <p>
                    {{ regionalDate(entry.created_at) }}
                    <span v-if="entry.admin_id">· Operatore #{{ entry.admin_id }}</span>
                </p>
                <p>{{ entry.reason }}</p>
            </li>
        </ul>
        <CatalogPager :page="history" label="Pagine storico commerciale" />
    </Card>
</template>
