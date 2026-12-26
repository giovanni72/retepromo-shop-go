<script setup lang="ts">
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';

import { computed, ref } from 'vue';
import { useOrderStatusForm } from '@/composables/orderStatusForm';
import { router } from '@inertiajs/vue3';
import { adminPaymentLabel, type OrderStatus } from '@/types/orders';
import { statusName, statusOptions, type StatusOrder, type OrderRules } from './statusOptions';
import { useAdminPermissions } from '@/composables/adminPermissions';
import FormCheckbox from '../FormCheckbox.vue';
import FormTextarea from '../FormTextarea.vue';
import ModelInput from '../catalog/ModelInput.vue';
import Alert from '../Alert.vue';
import Button from '../Button.vue';

const tr = useInterfaceLanguage(messagesIT);
const props = defineProps<{ detail?: boolean; statuses: OrderStatus[]; rules: OrderRules; canOverride: boolean }>();
const emit = defineEmits<{ payment: [] }>();
const allowed = useAdminPermissions();
const dialog = ref<HTMLDialogElement>();
const selected = ref<StatusOrder>();
const quick = useOrderStatusForm(!props.detail);
const options = computed(() =>
    selected.value ? statusOptions(selected.value, props.statuses, props.rules, allowed, props.canOverride) : [],
);
const target = computed(() => options.value.find((o) => !o.reason && o.status.id === Number(quick.status_id))?.status);
const providerAction = computed(
    () =>
        target.value?.role === 'refunded' ||
        (target.value?.role === 'cancelled' && selected.value?.payment_kind === 'online_checkout'),
);
function choose(id: number) {
    quick.reset();
    quick.clearErrors();
    quick.status_id = String(id);
}
const operation = computed(
    () =>
        ({ shipped: 'shipment', delivered: 'delivery', cancelled: 'cancel' } as Record<string, string>)[
            target.value?.role ?? ''
        ],
);
const canSubmit = computed(
    () => !!target.value && !quick.processing && (!operation.value || providerAction.value || quick.confirm),
);
function open(o: StatusOrder) {
    selected.value = { ...o };
    quick.reset();
    quick.clearErrors();
    dialog.value?.showModal();
}
function submitQuick() {
    const o = selected.value;
    if (!o || !canSubmit.value) return;
    if (providerAction.value) {
        dialog.value?.close();
        if (props.detail) emit('payment');
        else router.visit('/admin/orders/' + o.id + '#payment-action');
        return;
    }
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
defineExpose({ open });
</script>
<template>
    <dialog
        ref="dialog"
        aria-labelledby="status-title"
        class="m-auto w-[min(94vw,30rem)] rounded-2xl p-6 shadow-2xl backdrop:bg-zinc-950/40"
        @cancel="quick.processing && $event.preventDefault()"
    >
        <form v-if="selected" class="grid gap-4 text-sm" @submit.prevent="submitQuick">
            <h2 id="status-title" class="text-lg font-semibold">{{ tr('Order status') }} {{ selected.reference }}</h2>
            <p>{{ statusName(selected.display_status, selected.pickup_order) }} · {{ adminPaymentLabel(selected) }}</p>
            <fieldset class="grid gap-1" :disabled="quick.processing">
                <legend class="mb-1 font-semibold">{{ tr('New state') }}</legend>
                <label
                    v-for="{ status, reason } in options"
                    :key="status.id"
                    class="flex flex-wrap items-center gap-2 rounded-lg border px-3 py-2"
                    :class="
                        reason
                            ? 'border-transparent bg-zinc-50 text-zinc-600'
                            : quick.status_id === String(status.id)
                              ? 'border-mare-600 bg-mare-50'
                              : 'cursor-pointer border-zinc-200 hover:bg-zinc-50'
                    "
                >
                    <input
                        type="radio"
                        name="status_id"
                        class="accent-mare-700"
                        :disabled="!!reason"
                        :checked="quick.status_id === String(status.id)"
                        :value="status.id"
                        @change="choose(status.id)"
                    />
                    <span class="size-2 rounded-full" :style="{ backgroundColor: status.color }"></span>
                    <span class="font-medium">{{ statusName(status, selected.pickup_order) }}</span>
                    <span v-if="reason" class="ml-auto text-xs">{{ reason }}</span>
                </label>
            </fieldset>
            <template v-if="target && !providerAction">
                <template v-if="operation === 'shipment' && !selected.pickup_order">
                    <ModelInput
                        id="quick-carrier"
                        v-model="quick.tracking_carrier"
                        :label="tr('Carrier')"
                        required
                        maxlength="100"
                    />
                    <ModelInput
                        id="quick-code"
                        v-model="quick.tracking"
                        :label="tr('Tracking code')"
                        :required="rules.tracking_required"
                        maxlength="120"
                    />
                    <ModelInput
                        id="quick-url"
                        v-model="quick.tracking_url"
                        :label="tr('Link tracking HTTPS', 'HTTPS tracking link')"
                        maxlength="2048"
                    />
                </template>
                <FormTextarea
                    id="quick-comment"
                    v-model="quick.comment"
                    :required="operation === 'cancel' || quick.override"
                    :label="operation === 'cancel' ? tr('Reason for annulment') : tr('Internal comment')"
                    maxlength="1000"
                />
                <label v-if="canOverride && (operation === 'shipment' || target?.production)"
                    ><FormCheckbox v-model="quick.override" />
                    {{ tr('Derogate to the rules of the store · motivates in the internal comment') }}</label
                >
                <label v-if="target?.notify"
                    ><FormCheckbox v-model="quick.notify" /> {{ tr('Notification of the customer by email') }}</label
                >
                <label v-if="quick.notify && quick.comment && !quick.override"
                    ><FormCheckbox v-model="quick.include_comment" /> {{ tr('Include comment in the email') }}</label
                >
                <label v-if="operation"
                    ><FormCheckbox v-model="quick.confirm" required />
                    {{ tr('I confirm the operation and configured notifications') }}</label
                >
            </template>
            <p v-if="providerAction">
                {{ tr('Continue in the payment section to verify and confirm the request to the provider.') }}
            </p>
            <Alert v-for="error in quick.errors" :key="error" tone="error">{{ error }}</Alert>
            <div class="flex justify-end gap-3">
                <Button variant="secondary" type="button" :disabled="quick.processing" @click="dialog?.close()">{{
                    tr('Close')
                }}</Button
                ><Button type="submit" :disabled="!canSubmit">{{
                    providerAction ? tr('Go to payment') : tr('Refresh status')
                }}</Button>
            </div>
        </form>
    </dialog>
</template>
