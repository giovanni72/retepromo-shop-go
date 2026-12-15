<script setup lang="ts">
import { ref } from 'vue';
import Button from '../Button.vue';
import { jsonRequest } from '../../types/requests';

const props = defineProps<{ domain: string; reference: string; enabled: boolean }>();
const emit = defineEmits<{ changed: [boolean] }>();
const editing = ref(false);
const password = ref('');
const busy = ref(false);
const error = ref('');
function close() {
    editing.value = false;
    password.value = '';
    error.value = '';
}
async function save() {
    if (busy.value) return;
    busy.value = true;
    try {
        const response = await jsonRequest<{ enabled: boolean }>('/admin/shops/catalog', 'post', {
            domain: props.domain,
            reference: props.reference,
            enabled: !props.enabled,
            password: password.value,
        });
        emit('changed', response.enabled);
        close();
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Operazione non riuscita.';
    } finally {
        busy.value = false;
        password.value = '';
    }
}
</script>
<template>
    <Button v-if="!editing" size="sm" variant="secondary" @click="editing = true">{{
        enabled ? 'Disattiva catalogo centrale' : 'Abilita catalogo centrale'
    }}</Button>
    <form v-else class="grid max-w-sm gap-2 text-sm" @submit.prevent="save">
        <p>
            {{
                enabled
                    ? 'Blocca importazione e sincronizzazione. Prodotti e immagini già importati resteranno disponibili.'
                    : 'Consenti di importare i prodotti pubblicati dal centrale.'
            }}
        </p>
        <input
            v-model="password"
            type="password"
            required
            autocomplete="current-password"
            aria-label="Password proprietario"
            placeholder="Password proprietario"
            class="rounded-lg border border-zinc-300 px-3 py-2"
        />
        <p v-if="error" role="alert" class="text-red-700">{{ error }}</p>
        <div class="flex gap-2">
            <Button type="submit" size="sm" :disabled="busy">{{ enabled ? 'Disattiva' : 'Abilita' }}</Button>
            <Button size="sm" variant="secondary" :disabled="busy" @click="close">Annulla</Button>
        </div>
    </form>
</template>
