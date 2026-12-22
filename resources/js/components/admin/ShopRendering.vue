<script setup lang="ts">
import { ref } from 'vue';
import { jsonRequest } from '../../types/requests';
import type { Store } from '../../composables/shopProvisioning';
import { logLine } from '../../composables/shopConsole';
import Button from '../Button.vue';
const props = defineProps<{ store: Store }>();
const emit = defineEmits<{ changed: [Partial<Store>] }>();
const labels: Record<string, string> = { '': 'Eredita', on: 'Attivo', off: 'Disattivato' };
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
        <form class="grid gap-3" @submit.prevent="save">
            <p>Il cambio effettivo riavvia il negozio. Le statistiche ripartono da zero.</p>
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
                <Button type="submit" :disabled="next === (store.ssrMode ?? '')">Applica SSR</Button>
            </fieldset>
            <p v-if="error" role="alert">{{ error }}</p>
        </form>
    </div>
</template>
