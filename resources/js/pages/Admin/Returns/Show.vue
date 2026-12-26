<script setup lang="ts">
import returnTexts from '../../../../translations/ui/returns.json';
import { useInterfaceLanguage as returnLanguage } from '@/composables/interfaceLanguage';

import { Head, Link, useForm } from '@inertiajs/vue3';
import { computed, ref, watch } from 'vue';
import { useRegionalFormat } from '@/composables/regionalFormat';
import { caseNumber, kinds, stages, finished, type ReturnCase, type Balance, type ReturnEvent } from '@/types/returns';
import { useRegionalDate, formatRegionalDate } from '@/composables/regionalDate';
import { useAdminPermissions } from '@/composables/adminPermissions';
import ProductThumbnail from '@/components/ProductThumbnail.vue';
import type { CartPrint } from '@/types/cart';
import PageHeader from '@/components/PageHeader.vue';
import Button from '@/components/Button.vue';
import Card from '@/components/Card.vue';
import ReturnTimeline from '@/components/orders/ReturnTimeline.vue';
import OrderDocuments, { type OrderDocument } from '@/components/orders/OrderDocuments.vue';
const rt = returnLanguage(returnTexts);
const props = defineProps<{
    entry: ReturnCase;
    lineDetails: Record<number, { image: string; product_image: string; prints: CartPrint[] | null }>;
    events: ReturnEvent[];
    photos: boolean;
    documents?: OrderDocument[];
    order: {
        reference: string;
        currency: string;
        customer: string;
        email: string;
        status: string;
        payment: string;
        method: string;
        shipping: string;
        phone: string;
    };
    balance: Balance;
}>();
const can = useAdminPermissions();
const date = useRegionalDate();
const formats = useRegionalFormat();
const money = (n: number) => formats.money(n, props.order.currency);
const before = computed(() => ['new', 'waiting'].includes(props.entry.stage));
const receive = computed(() => props.entry.stage === 'receiving');
const settled = computed(() => finished(props.entry.stage));
const physical = computed(() => ['return', 'damaged'].includes(props.entry.kind));
const cancel = computed(() => props.entry.kind === 'cancel');
const ready = computed(
    () =>
        !props.balance.held &&
        props.order.payment === 'paid' &&
        props.balance.remaining > 0 &&
        (props.entry.stage === 'refund' || (receive.value && props.entry.items.some((l) => l.received > 0))),
);
const cents = (s: string) => {
    const [a, b = ''] = s.trim().replace(',', '.').split('.');
    return /^\d+([.,]\d{1,2})?$/.test(s.trim()) ? Number(a) * 100 + Number(b.padEnd(2, '0')) : -1;
};
const price = (n: number) => (n / 100).toFixed(2).replace('.', ',');
const goods = ref('');
const shipping = ref('');
const confirmed = ref(false);
const amount = computed(() => cents(goods.value) + cents(shipping.value));
const invalid = computed(
    () =>
        cents(goods.value) < 0 ||
        cents(shipping.value) < 0 ||
        cents(shipping.value) > props.balance.shipping ||
        amount.value <= 0 ||
        amount.value > props.balance.remaining,
);
const form = useForm({
    action: '',
    version: props.entry.version,
    message: '',
    lines: [] as { position: number; quantity: number; resell: number }[],
    amount: 0,
    shipping: 0,
    method: '',
    reference: '',
    paid_on: '',
    confirm: false,
});
function reset() {
    form.reset();
    form.clearErrors();
    form.action = props.balance.online ? 'online' : 'manual';
    form.lines = props.entry.items.map((l) => ({
        position: l.position,
        quantity: receive.value ? l.approved - l.received : l.requested,
        resell: 0,
    }));
    form.version = props.entry.version;
    form.paid_on = formatRegionalDate(
        new Date().toISOString(),
        { time_zone: formats.zone.value, date_format: 'ymd' },
        false,
    );
    goods.value = price(props.balance.suggested);
    shipping.value = price(cancel.value ? props.balance.shipping : 0);
    confirmed.value = false;
}
watch(() => [props.entry.id, props.entry.version, props.balance.remaining, props.balance.held], reset, {
    immediate: true,
});
watch(
    [
        goods,
        shipping,
        () => form.action,
        () => form.method,
        () => form.paid_on,
        () => form.reference,
        () => form.message,
    ],
    () => {
        confirmed.value = false;
        form.confirm = false;
    },
);
function send(action: string) {
    if (form.processing) return;
    form.transform((data) => ({
        ...data,
        action,
        amount: Math.max(0, amount.value),
        shipping: Math.max(0, cents(shipping.value)),
        lines: ['receive', 'approve', 'direct'].includes(action) ? data.lines : [],
    })).post('/admin/returns/' + props.entry.id, {
        preserveScroll: true,
        onError: () => {
            form.confirm = false;
            confirmed.value = false;
        },
    });
}
const payStates: Record<string, string> = {
    succeeded: rt('Confirmed'),
    failed: rt('Failed'),
    pending: rt('In progress'),
    review: rt('Needs verification'),
};
</script>
<template>
    <Head :title="caseNumber(entry.id)" />
    <PageHeader
        :title="caseNumber(entry.id) + ' · ' + rt(kinds[entry.kind]!)"
        back-href="/admin/returns"
        :back-label="rt('Returns and refunds')"
        :description="date(entry.created_at) + ' · ' + rt(stages[entry.stage]!)"
    >
        <template #actions
            ><Link
                v-if="can('orders.read')"
                :href="'/admin/orders/' + entry.order_id"
                class="font-medium text-mare-800 underline"
                >{{ rt('Order') }} {{ order.reference }} →</Link
            ></template
        ></PageHeader
    >
    <div class="grid items-start gap-5 text-sm xl:grid-cols-[minmax(0,1.3fr)_minmax(0,1fr)]">
        <div class="grid min-w-0 gap-5">
            <Card :title="rt('Request')" icon="bag">
                <div class="grid gap-3 wrap-anywhere">
                    <div>
                        <b>{{ order.customer }}</b> · {{ order.email }} {{ order.phone }}
                        <p class="text-zinc-600">
                            {{ order.shipping }} · {{ order.method }} · {{ rt('Order') }} {{ order.reference }}
                        </p>
                    </div>
                    <div class="rounded-lg bg-zinc-50 p-3">{{ entry.reason }}</div>
                    <div
                        v-for="(line, i) in entry.items"
                        :key="line.position"
                        class="grid gap-2 border-t border-zinc-200 pt-3"
                    >
                        <div class="flex flex-wrap justify-between gap-2">
                            <div class="flex items-center gap-2">
                                <ProductThumbnail
                                    v-if="
                                        lineDetails[line.position]?.image || lineDetails[line.position]?.product_image
                                    "
                                    :src="
                                        lineDetails[line.position]?.image ||
                                        lineDetails[line.position]?.product_image ||
                                        ''
                                    "
                                    :name="line.name"
                                />
                                <div>
                                    <b>{{ line.name }}</b>
                                    <p class="text-xs text-zinc-600">
                                        {{ line.code }}<span v-if="line.variant"> · {{ line.variant }}</span>
                                    </p>
                                </div>
                            </div>
                            <span>{{ rt('Requested') }} {{ line.requested }} {{ rt('of') }} {{ line.ordered }}</span>
                        </div>
                        <span
                            v-for="(print, n) in lineDetails[line.position]?.prints"
                            :key="n"
                            class="text-xs text-zinc-700"
                            >{{ [print.position, print.technique, print.format].filter(Boolean).join(' · ') }}</span
                        >
                        <span v-if="line.reason" class="text-xs text-zinc-600">{{ line.reason }}</span>
                        <span v-if="line.personalized" class="text-xs text-amber-800">{{
                            rt('Custom item · check the order before restocking.')
                        }}</span>
                        <label v-if="before && form.lines[i] && can('returns.approve')"
                            >{{ rt('Quantity to approve')
                            }}<input
                                v-model.number="form.lines[i]!.quantity"
                                class="form-field"
                                type="number"
                                min="0"
                                :max="line.requested"
                        /></label>
                        <template v-if="!before">
                            <div>
                                {{ rt('Approved') }} {{ line.approved }} · {{ money(line.gross) }} ({{
                                    rt('VAT included')
                                }}
                                {{ money(line.tax) }})<span v-if="line.discount">
                                    · {{ rt('Discount') }} {{ money(line.discount) }}</span
                                >
                            </div>
                            <p v-if="entry.physical">
                                {{ rt('Received') }} {{ line.received }} · {{ rt('Resalable') }} {{ line.resell }} ·
                                {{ rt('Not resalable') }} {{ line.received - line.resell }} ·
                                {{ rt('Outstanding units') }} {{ line.approved - line.received }}
                            </p>
                        </template>
                        <div
                            v-if="receive && line.approved > line.received && form.lines[i] && can('returns.receive')"
                            class="grid grid-cols-2 gap-3"
                        >
                            <label
                                >{{ rt('New receipt')
                                }}<input
                                    v-model.number="form.lines[i]!.quantity"
                                    class="form-field"
                                    type="number"
                                    min="0"
                                    :max="line.approved - line.received"
                            /></label>
                            <label
                                >{{ rt('Of which resalable')
                                }}<input
                                    v-model.number="form.lines[i]!.resell"
                                    class="form-field"
                                    type="number"
                                    min="0"
                                    :max="form.lines[i]!.quantity"
                            /></label>
                            <p class="col-span-2 rounded-lg bg-emerald-50 p-3 font-medium text-emerald-900">
                                {{
                                    line.managed
                                        ? rt('Expected restock') + ' +' + form.lines[i]!.resell
                                        : rt('Stock not tracked')
                                }}
                                · {{ rt('Not resalable') }} {{ form.lines[i]!.quantity - form.lines[i]!.resell }}
                            </p>
                        </div>
                    </div>
                    <template v-if="!settled">
                        <label v-if="can('returns.write', 'returns.approve', 'returns.receive', 'payments.refund')"
                            >{{ rt('Decision reason or instructions')
                            }}<textarea v-model="form.message" class="form-field" rows="2" maxlength="4000" />
                        </label>
                        <div v-if="before && can('returns.approve')" class="flex flex-wrap gap-2">
                            <Button v-if="physical" :disabled="form.processing" @click="send('approve')">{{
                                rt('Approve return shipment')
                            }}</Button>
                            <Button
                                v-if="entry.kind !== 'support'"
                                :disabled="form.processing"
                                :variant="physical ? 'secondary' : 'primary'"
                                @click="send('direct')"
                                >{{ cancel ? rt('Approve cancellation') : rt('Approve direct refund') }}</Button
                            >
                            <Button
                                variant="secondary"
                                :disabled="form.processing || !form.message.trim()"
                                @click="send('reject')"
                                >{{ rt('Reject with reason') }}</Button
                            >
                        </div>
                        <Button
                            v-if="receive && can('returns.receive')"
                            :disabled="form.processing"
                            @click="send('receive')"
                            >{{ rt('Record return and update stock') }}</Button
                        >
                        <p v-if="entry.stage === 'approved'">
                            {{ rt('Cancel from the order details. Check the result before closing.') }}
                        </p>
                        <Button
                            v-if="
                                can('returns.write') &&
                                (entry.kind === 'support' || can('returns.approve')) &&
                                !['pending', 'review', 'receiving'].includes(entry.stage)
                            "
                            variant="secondary"
                            :disabled="form.processing || !form.message.trim()"
                            @click="send('close')"
                            >{{ rt('Close with resolution') }}</Button
                        >
                    </template>
                    <p v-for="e in form.errors" :key="e" class="text-red-700" role="alert">{{ e }}</p>
                </div>
            </Card>
            <OrderDocuments
                v-if="documents?.length"
                :files="documents"
                admin
                :endpoint="'/admin/orders/' + entry.order_id + '/documents'"
                :revision="entry.revision"
            />
            <Card :title="rt('History and messages')" icon="list"
                ><ReturnTimeline
                    :key="entry.id"
                    :entry="entry"
                    :events="events"
                    endpoint="/admin/returns"
                    :photos="photos"
                    admin
                    :write="can('returns.write')"
            /></Card>
        </div>
        <div class="grid min-w-0 gap-5">
            <Card :title="rt('Payment and refunds')" icon="card">
                <div class="grid gap-3 tabular-nums">
                    <div class="flex flex-wrap justify-between gap-2">
                        <span>{{ rt('Original payment') }}</span><b>{{ money(balance.paid) }}</b>
                    </div>
                    <div class="flex flex-wrap justify-between gap-2">
                        <span>{{ rt('Confirmed refunds') }}</span><b>{{ money(balance.refunded) }}</b>
                    </div>
                    <div v-if="balance.reserved" class="flex flex-wrap justify-between gap-2">
                        <span>{{ rt('Amount under review') }}</span><b>{{ money(balance.reserved) }}</b>
                    </div>
                    <div
                        class="flex flex-wrap justify-between gap-2 rounded-lg bg-mare-50 p-3 font-medium text-mare-900"
                    >
                        <span>{{ rt('Available to refund') }}</span><b>{{ money(balance.remaining) }}</b>
                    </div>
                    <div
                        v-for="r in balance.refunds"
                        :key="r.id"
                        class="grid gap-1 border-t border-zinc-200 pt-3 wrap-anywhere"
                    >
                        <strong>{{ payStates[r.state] }} · {{ money(r.cents) }} · {{ r.method }}</strong>
                        <p class="text-xs">
                            {{ r.paid_on || date(r.confirmed_at || r.created_at) }} · {{ r.reference }}
                        </p>
                        <p v-if="r.shipping">{{ rt('Shipping') }} {{ money(r.shipping) }}</p>
                        <p>{{ r.reason }}</p>
                    </div>
                    <p v-if="balance.held" class="rounded-lg bg-amber-50 p-3 text-amber-900">
                        {{ rt('Operation pending or under review. Further refunds are on hold.') }}
                    </p>
                    <template v-if="entry.stage === 'review' && can('payments.manage')">
                        <label
                            >{{ rt('Original account refund ID') }}<input v-model="form.reference" class="form-field"
                        /></label>
                        <label
                            ><input v-model="form.confirm" type="checkbox" />
                            {{ rt('I checked the transaction on the original account') }}</label
                        >
                        <Button :disabled="!form.confirm || form.processing" @click="send('recheck')">{{
                            rt('Verify without resubmitting')
                        }}</Button>
                    </template>
                    <template v-if="ready && can('payments.refund')">
                        <h3 class="border-t border-zinc-200 pt-3 font-semibold">{{ rt('New refund') }}</h3>
                        <label
                            >{{ rt('Operation')
                            }}<select v-model="form.action" class="form-field">
                                <option v-if="balance.online" value="online">
                                    {{ rt('To the original payment account') }}
                                </option>
                                <option value="manual">{{ rt('Record an existing refund') }}</option>
                            </select></label
                        >
                        <div class="grid gap-2 sm:grid-cols-2">
                            <label
                                >{{ rt('Item amount')
                                }}<input v-model="goods" inputmode="decimal" :readonly="cancel" class="form-field"
                            /></label>
                            <label
                                >{{ rt('Shipping')
                                }}<input v-model="shipping" inputmode="decimal" :readonly="cancel" class="form-field"
                            /></label>
                        </div>
                        <p class="text-xs text-zinc-600">
                            {{ rt('Suggested') }} {{ money(balance.suggested) }} · {{ rt('Shipping available') }}
                            {{ money(balance.shipping) }}. {{ rt('Explain any adjustments in the decision field.') }}
                        </p>
                        <template v-if="form.action === 'manual'">
                            <label
                                >{{ rt('Method used')
                                }}<input
                                    v-model="form.method"
                                    class="form-field"
                                    maxlength="80"
                                    :placeholder="rt('Bank transfer, cash…')"
                            /></label>
                            <label
                                >{{ rt('Unique reference')
                                }}<input v-model="form.reference" class="form-field" maxlength="150"
                            /></label>
                            <label
                                >{{ rt('Transaction date')
                                }}<input v-model="form.paid_on" class="form-field" type="date"
                            /></label>
                        </template>
                        <p v-if="invalid" class="text-amber-800">{{ rt('Check the amount and shipping.') }}</p>
                        <template v-else>
                            <div class="flex flex-wrap items-center justify-between gap-2">
                                <span>{{ rt('Refund total') }}</span
                                ><strong class="text-xl">{{ money(amount) }}</strong>
                            </div>
                            <p>{{ rt('Remaining payment') }} {{ money(balance.remaining - amount) }}</p>
                            <Button v-if="!confirmed" @click="confirmed = true">{{ rt('Review refund') }}</Button>
                            <template v-else>
                                <label class="rounded-lg bg-amber-50 p-3 text-amber-950"
                                    ><input v-model="form.confirm" type="checkbox" />
                                    {{
                                        form.action === 'online'
                                            ? rt('I authorize submission to the payment provider')
                                            : rt('I have already refunded the customer')
                                    }}
                                    · {{ money(amount) }}</label
                                >
                                <Button :disabled="form.processing || !form.confirm" @click="send(form.action)">{{
                                    form.action === 'online' ? rt('Issue refund') : rt('Record completed refund')
                                }}</Button>
                            </template>
                        </template>
                    </template>
                    <p v-for="e in form.errors" :key="e" class="text-red-700" role="alert">{{ e }}</p>
                </div></Card
            >
        </div>
    </div>
</template>
