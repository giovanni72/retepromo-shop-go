<script setup lang="ts">
import { computed, ref } from 'vue';
import { router, useForm } from '@inertiajs/vue3';
import { paymentStatus, type OrderStatus } from '@/types/orders';
import { statusOptions, type StatusOrder, type OrderRules } from './statusOptions';
import { useAdminPermissions } from '@/composables/adminPermissions';
import FormCheckbox from '../FormCheckbox.vue';
import FormTextarea from '../FormTextarea.vue';
import ModelInput from '../catalog/ModelInput.vue';
import Alert from '../Alert.vue';
import Button from '../Button.vue';
const props = defineProps<{ detail?: boolean; statuses: OrderStatus[]; rules: OrderRules; canOverride: boolean }>();
const emit = defineEmits<{ payment: [] }>();
const allowed = useAdminPermissions();
const dialog = ref<HTMLDialogElement>();
const selected = ref<StatusOrder>();
const quick = useForm({
    quick: !props.detail,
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
function open(o: StatusOrder) {
    selected.value = { ...o };
    quick.reset();
    quick.clearErrors();
    dialog.value?.showModal();
}
function submitQuick() {
    const o = selected.value;
    if (!o || !target.value || quick.processing) return;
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
            <h2 id="status-title" class="text-lg font-semibold">Stato ordine {{ selected.reference }}</h2>
            <p>{{ selected.display_status.name_it }} · {{ paymentStatus[selected.payment_status] }}</p>
            <fieldset class="grid gap-1" :disabled="quick.processing">
                <legend class="mb-1 font-semibold">Nuovo stato</legend>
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
                    <span class="font-medium">{{ status.name_it }}</span>
                    <span v-if="reason" class="ml-auto text-xs">{{ reason }}</span>
                </label>
            </fieldset>
            <template v-if="target && !providerAction">
                <template v-if="operation === 'shipment'">
                    <ModelInput
                        id="quick-carrier"
                        v-model="quick.tracking_carrier"
                        label="Corriere"
                        required
                        maxlength="100"
                    />
                    <ModelInput
                        id="quick-code"
                        v-model="quick.tracking"
                        label="Codice tracking"
                        :required="rules.tracking_required"
                        maxlength="120"
                    />
                    <ModelInput
                        id="quick-url"
                        v-model="quick.tracking_url"
                        label="Link tracking HTTPS"
                        maxlength="2048"
                    />
                </template>
                <FormTextarea
                    id="quick-comment"
                    v-model="quick.comment"
                    :required="operation === 'cancel' || quick.override"
                    :label="operation === 'cancel' ? 'Motivo annullamento' : 'Commento interno'"
                    maxlength="1000"
                />
                <label v-if="canOverride && (operation === 'shipment' || target?.production)"
                    ><FormCheckbox v-model="quick.override" /> Deroga alle regole del negozio · motiva nel commento
                    interno</label
                >
                <label v-if="target?.notify"
                    ><FormCheckbox v-model="quick.notify" /> Notifica il cliente via email</label
                >
                <label v-if="quick.notify && quick.comment && !quick.override"
                    ><FormCheckbox v-model="quick.include_comment" /> Includi il commento nell’email</label
                >
                <label v-if="operation"
                    ><FormCheckbox v-model="quick.confirm" required /> Confermo l’operazione e le notifiche
                    configurate</label
                >
            </template>
            <p v-if="providerAction">
                Continua nella sezione pagamento per verificare e confermare la richiesta al provider.
            </p>
            <Alert v-for="error in quick.errors" :key="error" tone="error">{{ error }}</Alert>
            <div class="flex justify-end gap-3">
                <Button variant="secondary" type="button" :disabled="quick.processing" @click="dialog?.close()"
                    >Chiudi</Button
                ><Button type="submit" :disabled="!target || quick.processing">{{
                    providerAction ? 'Vai al pagamento' : 'Aggiorna stato'
                }}</Button>
            </div>
        </form>
    </dialog>
</template>
