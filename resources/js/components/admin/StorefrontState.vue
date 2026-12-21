<script setup lang="ts">
import { ref } from 'vue';
import { jsonRequest } from '../../types/requests';
import type { Store } from '../../composables/shopProvisioning';
import { logLine } from '../../composables/shopConsole';
import Button from '../Button.vue';
const props = defineProps<{ store: Store }>();
const emit = defineEmits<{ changed: [Store['storefront']] }>();
const labels = { '': 'Aperta', maintenance: 'In manutenzione', suspended: 'Sospesa' };
const next = ref(props.store.storefront);
const password = ref('');
const busy = ref(false);
const error = ref('');
async function save() {
    if (busy.value || next.value === props.store.storefront) return;
    busy.value = true;
    error.value = '';
    try {
        const { reference, domain, storefront } = props.store;
        const result = await jsonRequest<Pick<Store, 'storefront'>>('/admin/shops/storefront', 'put', {
            reference,
            domain,
            previous: storefront || 'online',
            next: next.value || 'online',
            password: password.value,
        });
        logLine('ok', domain + ': vetrina ' + labels[result.storefront].toLowerCase());
        emit('changed', result.storefront);
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Operazione non riuscita.';
        logLine('error', props.store.domain + ': ' + error.value);
    } finally {
        password.value = '';
        busy.value = false;
    }
}
</script>
<template>
    <div class="grid gap-3">
        <p class="font-medium" :class="store.storefront ? 'text-amber-800' : 'text-zinc-900'">
            Vetrina · {{ labels[store.storefront] }}
        </p>
        <form class="grid gap-3" @submit.prevent="save">
            <p>
                Durante la sospensione o la manutenzione la vetrina blocca le nuove richieste. Pannello, code e
                notifiche Stripe e PayPal restano operativi.
            </p>
            <fieldset class="flex flex-wrap items-end gap-3" :disabled="busy">
                <label
                    >Stato di {{ store.domain
                    }}<select v-model="next" class="form-field">
                        <option v-for="(label, id) in labels" :key="id" :value="id">{{ label }}</option>
                    </select></label
                >
                <label
                    >Password centrale<input
                        v-model="password"
                        class="form-field"
                        type="password"
                        autocomplete="current-password"
                        required
                /></label>
                <Button type="submit" :disabled="next === store.storefront">{{
                    next === 'suspended' ? 'Sospendi' : next === 'maintenance' ? 'Avvia manutenzione' : 'Riattiva'
                }}</Button>
            </fieldset>
            <p v-if="error" role="alert">{{ error }}</p>
        </form>
    </div>
</template>
