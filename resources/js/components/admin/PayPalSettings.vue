<script setup lang="ts">
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';

import { computed, ref, watch } from 'vue';
import Alert from '../Alert.vue';
import Button from '../Button.vue';

const tr = useInterfaceLanguage(messagesIT);
const props = defineProps<{
    store: {
        url: string;
        paypalSandboxWebhook?: string;
        paypalConfigured?: boolean;
        paypalUnavailable?: boolean;
        paypalPackageBlocked?: boolean;
    };
    busy: boolean;
    canVerify: boolean;
}>();
defineEmits<{ verify: [] }>();

const rotatePaypal = ref(false);
const emptyPaypal = () => ({ mode: 'sandbox', merchant: '', client: '', secret: '', webhook: '' });
const paypal = ref(emptyPaypal());
const paypalNotice = ref('');
const paypalURL = computed(() => {
    if (paypal.value.mode === 'sandbox' && props.store.paypalSandboxWebhook) return props.store.paypalSandboxWebhook;
    return props.store.url + '/api/payments/payment-paypal/webhook';
});
const needsPaypal = computed(() => !props.store.paypalConfigured || rotatePaypal.value);
const paypalReady = computed(
    () =>
        !needsPaypal.value ||
        (Object.values(paypal.value).every((v) => v.length > 0 && v.length <= 512 && !/\s/.test(v)) &&
            (paypal.value.mode === 'sandbox' || props.store.url.startsWith('https://'))),
);
watch(needsPaypal, () => {
    paypal.value = emptyPaypal();
    paypalNotice.value = '';
});
watch(
    paypal,
    () => {
        paypalNotice.value = '';
    },
    { deep: true },
);
async function copyPaypal() {
    try {
        await navigator.clipboard.writeText(paypalURL.value);
        paypalNotice.value = 'URL copiato.';
    } catch {
        paypalNotice.value = tr('Select and copy the address manually.');
    }
}

defineExpose({
    reset: () => {
        rotatePaypal.value = false;
        paypal.value = emptyPaypal();
        paypalNotice.value = '';
    },
    ready: paypalReady,
    credentials: computed(() => (needsPaypal.value ? paypal.value : undefined)),
    verified: () => {
        paypalNotice.value = tr(
            'Verified credentials and webhooks. The beneficiary will be checked on the PayPal order before the cashout.',
        );
    },
});
</script>
<template>
    <div class="grid min-w-0 gap-3 rounded-lg bg-zinc-50 p-3">
        <p class="font-semibold">PayPal</p>
        <Alert v-if="store.paypalPackageBlocked || store.paypalUnavailable" tone="error">{{
            store.paypalPackageBlocked
                ? tr('PayPal package to check.')
                : tr('PayPal does not operate. Check package and credentials.')
        }}</Alert>
        <p class="text-xs">
            {{
                tr(
                    'Use an REST app dedicated to this store. In PayPal Developer, you can register the webhook with the approval, cashout and refund events. After activation, you enable PayPal in Payments.',
                )
            }}
        </p>
        <div class="flex items-center gap-2">
            <code class="min-w-0 select-all break-all text-xs">{{ paypalURL }}</code
            ><Button type="button" size="sm" variant="text" @click="copyPaypal">{{ tr('Copy') }}</Button>
        </div>
        <label v-if="store.paypalConfigured" class="flex items-center gap-2"
            ><input v-model="rotatePaypal" type="checkbox" /> {{ tr('Update PayPal Credentials') }}</label
        >
        <template v-if="needsPaypal">
            <label class="grid gap-1"
                >{{ tr('Environment')
                }}<select v-model="paypal.mode" class="form-field">
                    <option value="sandbox">Sandbox</option>
                    <option value="live">{{ tr('Production') }}</option>
                </select></label
            >
            <Alert v-if="paypal.mode === 'live' && !store.url.startsWith('https://')" tone="error">{{
                tr('Production requires HTTPS.')
            }}</Alert>
            <label class="grid gap-1"
                >Merchant ID<input
                    class="form-field"
                    v-model.trim="paypal.merchant"
                    maxlength="64"
                    autocomplete="off"
                    spellcheck="false"
            /></label>
            <label class="grid gap-1"
                >Client ID<input
                    class="form-field"
                    v-model.trim="paypal.client"
                    maxlength="128"
                    autocomplete="off"
                    spellcheck="false"
            /></label>
            <label class="grid gap-1"
                >{{ tr('Secret client')
                }}<input
                    type="password"
                    class="form-field"
                    v-model.trim="paypal.secret"
                    maxlength="512"
                    autocomplete="new-password"
            /></label>
            <label class="grid gap-1"
                >Webhook ID<input
                    class="form-field"
                    v-model.trim="paypal.webhook"
                    maxlength="128"
                    autocomplete="off"
                    spellcheck="false"
            /></label>
        </template>
        <p class="text-xs">{{ tr("For verification, enter the owner's password at the bottom of the module.") }}</p>
        <Button
            type="button"
            size="sm"
            variant="text"
            :disabled="busy || !paypalReady || !canVerify"
            @click="$emit('verify')"
            >{{ tr('Verify connection') }}</Button
        >
        <p v-if="paypalNotice" class="text-xs" role="status">{{ paypalNotice }}</p>
    </div>
</template>
