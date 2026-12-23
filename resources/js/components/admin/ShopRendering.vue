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
const emit = defineEmits<{ changed: [Partial<Store>] }>();
const labels: Record<string, string> = {
    '': tr('Eredita', 'Inherit'),
    on: tr('Attivo', 'Active'),
    off: tr('Disattivato', 'Disabled'),
};
const next = ref(props.store.ssrMode ?? '');
const password = ref('');
const busy = ref(false);
const error = ref('');
async function save() {
    if (busy.value || next.value === props.store.ssrMode) return;
    busy.value = true;
    error.value = '';
    try {
        const { reference, domain, ssrMode } = props.store;
        const result = await jsonRequest<Pick<Store, 'ssrMode' | 'rendering'>>('/admin/shops/ssr', 'put', {
            reference,
            domain,
            previous: ssrMode || 'inherit',
            next: next.value || 'inherit',
            password: password.value,
        });
        logLine('ok', domain + ': SSR ' + labels[next.value].toLowerCase());
        emit('changed', result);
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
        <form class="grid gap-3" @submit.prevent="save">
            <p>{{ tr('The actual change restarts the store. Statistics start from scratch.') }}</p>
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
                <Button type="submit" :disabled="next === (store.ssrMode ?? '')">{{ tr('Apply SSR') }}</Button>
            </fieldset>
            <p v-if="error" role="alert">{{ error }}</p>
        </form>
    </div>
</template>
