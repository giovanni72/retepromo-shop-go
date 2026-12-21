<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import Alert from '../Alert.vue';
import Button from '../Button.vue';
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
        paypalNotice.value = 'Seleziona e copia manualmente l’indirizzo.';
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
        paypalNotice.value =
            'Credenziali e webhook verificati. Il beneficiario verrà controllato sull’ordine PayPal prima dell’incasso.';
    },
});
</script>
<template>
    <div class="grid min-w-0 gap-3 rounded-lg bg-zinc-50 p-3">
        <p class="font-semibold">PayPal</p>
        <Alert v-if="store.paypalPackageBlocked || store.paypalUnavailable" tone="error">{{
            store.paypalPackageBlocked
                ? 'Pacchetto PayPal da verificare.'
                : 'PayPal non operativo. Controlla pacchetto e credenziali.'
        }}</Alert>
        <p class="text-xs">
            Usa un’app REST dedicata a questo negozio. In PayPal Developer registra il webhook con gli eventi di
            approvazione, incasso e rimborso. Dopo l’attivazione abilita PayPal in Pagamenti.
        </p>
        <div class="flex items-center gap-2">
            <code class="min-w-0 select-all break-all text-xs">{{ paypalURL }}</code
            ><Button type="button" size="sm" variant="text" @click="copyPaypal">Copia</Button>
        </div>
        <label v-if="store.paypalConfigured" class="flex items-center gap-2"
            ><input v-model="rotatePaypal" type="checkbox" /> Aggiorna credenziali PayPal</label
        >
        <template v-if="needsPaypal">
            <label class="grid gap-1"
                >Ambiente<select v-model="paypal.mode" class="form-field">
                    <option value="sandbox">Sandbox</option>
                    <option value="live">Produzione</option>
                </select></label
            >
            <Alert v-if="paypal.mode === 'live' && !store.url.startsWith('https://')" tone="error"
                >La produzione richiede HTTPS.</Alert
            >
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
                >Client Secret<input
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
        <p class="text-xs">Per la verifica inserisci la password del proprietario in fondo al modulo.</p>
        <Button
            type="button"
            size="sm"
            variant="text"
            :disabled="busy || !paypalReady || !canVerify"
            @click="$emit('verify')"
            >Verifica connessione</Button
        >
        <p v-if="paypalNotice" class="text-xs" role="status">{{ paypalNotice }}</p>
    </div>
</template>
