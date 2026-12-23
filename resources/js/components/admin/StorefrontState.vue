<script setup lang="ts">
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';

import { ref } from 'vue';
import { jsonRequest } from '../../types/requests';
import type { Store } from '../../composables/shopProvisioning';
import { logLine } from '../../composables/shopConsole';
import Button from '../Button.vue';

const tr = useInterfaceLanguage(messagesIT);
const props = defineProps<{ store: Store }>();
const emit = defineEmits<{ changed: [Store['storefront']] }>();
const labels = {
    '': tr('Aperta', 'Open storefront'),
    maintenance: tr('In manutenzione', 'Under maintenance'),
    suspended: tr('Sospesa', 'Suspended'),
};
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
        logLine('ok', domain + ': ' + tr('vetrina', 'storefront') + ' ' + labels[result.storefront].toLowerCase());
        emit('changed', result.storefront);
    } catch (e) {
        error.value = e instanceof Error ? e.message : tr('The operation failed.');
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
            {{ tr('Storefront ·') }} {{ labels[store.storefront] }}
        </p>
        <form class="grid gap-3" @submit.prevent="save">
            <p>
                {{
                    tr(
                        'When suspended or maintained, the window will block new requests. Panel, queues and Stripe and PayPal notifications remain operational.',
                    )
                }}
            </p>
            <fieldset class="flex flex-wrap items-end gap-3" :disabled="busy">
                <label
                    >{{ tr('State of') }} {{ store.domain
                    }}<select v-model="next" class="form-field">
                        <option v-for="(label, id) in labels" :key="id" :value="id">{{ label }}</option>
                    </select></label
                >
                <label
                    >{{ tr('Central admin password')
                    }}<input
                        v-model="password"
                        class="form-field"
                        type="password"
                        autocomplete="current-password"
                        required
                /></label>
                <Button type="submit" :disabled="next === store.storefront">{{
                    next === 'suspended'
                        ? tr('Suspend')
                        : next === 'maintenance'
                          ? tr('Start maintenance')
                          : tr('Reactivate')
                }}</Button>
            </fieldset>
            <p v-if="error" role="alert">{{ error }}</p>
        </form>
    </div>
</template>
