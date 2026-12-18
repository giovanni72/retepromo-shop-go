<script setup lang="ts">
import ModelInput from '../catalog/ModelInput.vue';
import { ref } from 'vue';

import Icon from '../Icon.vue';
import Button from '../Button.vue';
import { jsonRequest } from '../../types/requests';

type ReadinessChange = {
    id: string;
    digest: string;
    installation: string;
    required: boolean;
};

const props = defineProps<{ required: boolean; change?: ReadinessChange }>();
const emit = defineEmits<{ changed: [] }>();
const showing = ref(false);
const password = ref('');
const saving = ref(false);
const error = ref('');

function cancel() {
    showing.value = false;
    password.value = '';
    error.value = '';
}

async function submit() {
    const change = props.change;
    if (!change || saving.value) return;
    saving.value = true;
    error.value = '';
    try {
        await jsonRequest('/admin/modules/readiness', 'put', {
            ...change,
            required: !change.required,
            password: password.value,
        });
        cancel();
        emit('changed');
    } catch (cause) {
        error.value = cause instanceof Error ? cause.message : 'Impossibile aggiornare la disponibilità del modulo.';
    } finally {
        password.value = '';
        saving.value = false;
    }
}
</script>

<template>
    <details class="group/readiness text-sm" @toggle="!($event.target as HTMLDetailsElement).open && cancel()">
        <summary
            class="flex w-fit cursor-pointer list-none items-center gap-1.5 text-xs font-medium text-zinc-600 hover:text-mare-800 [&::-webkit-details-marker]:hidden"
        >
            <Icon name="chevron-down" size="sm" class="transition-transform group-open/readiness:rotate-180" />
            Disponibilità · {{ required ? 'Necessario' : 'Accessorio' }}
        </summary>
        <div class="mt-2 grid max-w-xl justify-items-start gap-3 rounded-lg bg-zinc-50 p-4">
            <p class="text-zinc-700">
                {{
                    required
                        ? 'Se il modulo abilitato non risponde, il negozio risulta non disponibile.'
                        : 'Il negozio resta disponibile anche se il modulo non risponde.'
                }}
            </p>
            <p v-if="change?.id === 'product-configurator'" class="text-zinc-600">
                Se il configuratore è accessorio, puoi continuare a vendere gli articoli ordinari. Le configurazioni
                richiederanno comunque il ricalcolo.
            </p>
            <Button v-if="change && !showing" type="button" size="sm" variant="secondary" @click="showing = true">
                {{ required ? 'Rendi accessorio' : 'Rendi necessario' }}
            </Button>

            <form v-if="change && showing" class="grid gap-3" @submit.prevent="submit">
                <p class="text-sm text-zinc-700">
                    {{
                        required
                            ? 'Se il modulo smette di rispondere, il negozio può continuare a servire i clienti.'
                            : 'Quando il modulo è abilitato, deve rispondere perché il negozio risulti pronto.'
                    }}
                </p>
                <ModelInput
                    :id="`module-readiness-password-${change.id}`"
                    label="Conferma con la tua password"
                    :error="error"
                    v-model="password"
                    type="password"
                    autocomplete="current-password"
                    required
                />
                <div class="flex flex-wrap gap-2">
                    <Button type="submit" :disabled="saving">Conferma disponibilità</Button>
                    <Button type="button" variant="secondary" :disabled="saving" @click="cancel">Annulla</Button>
                </div>
            </form>
        </div>
    </details>
</template>
