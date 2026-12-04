<script setup lang="ts">
import { ref } from 'vue';

import Badge from '../Badge.vue';
import Button from '../Button.vue';
import FormField from '../FormField.vue';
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
    <div class="grid gap-2">
        <div class="flex flex-wrap items-center gap-2">
            <Badge :variant="required ? 'cielo' : 'sabbia'">{{ required ? 'Necessario' : 'Accessorio' }}</Badge>
            <Button v-if="change && !showing" type="button" size="sm" variant="sabbia" @click="showing = true">
                {{ required ? 'Rendi accessorio' : 'Rendi necessario' }}
            </Button>
        </div>

        <form v-if="change && showing" class="grid gap-3" @submit.prevent="submit">
            <p class="text-sm text-zinc-700">
                {{
                    required
                        ? 'Se il modulo smette di rispondere, il negozio può continuare a servire i clienti.'
                        : 'Quando il modulo è abilitato, deve rispondere perché il negozio risulti pronto.'
                }}
            </p>
            <FormField
                :id="`module-readiness-password-${change.id}`"
                label="Conferma con la tua password"
                :error="error"
                v-slot="{ describedBy }"
            >
                <input
                    :id="`module-readiness-password-${change.id}`"
                    v-model="password"
                    class="form-field"
                    type="password"
                    autocomplete="current-password"
                    :aria-describedby="describedBy"
                    :aria-invalid="!!error"
                    required
                />
            </FormField>
            <div class="flex flex-wrap gap-2">
                <Button type="submit" :disabled="saving">Conferma disponibilità</Button>
                <Button type="button" variant="sabbia" :disabled="saving" @click="cancel">Annulla</Button>
            </div>
        </form>
    </div>
</template>
