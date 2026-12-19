<script setup lang="ts">
import { ref } from 'vue';
import Button from './Button.vue';
import { useStoreLanguage } from '@/composables/storeLanguage';

const props = defineProps<{
    endpoint: string;
    token: string;
    payload: Record<string, unknown>;
    headers?: Record<string, string>;
    filename: string;
    disabled?: boolean;
}>();
const { text } = useStoreLanguage();
const busy = ref(false);
const error = ref('');
async function download() {
    if (busy.value || props.disabled) return;
    busy.value = true;
    error.value = '';
    try {
        const response = await fetch(props.endpoint, {
            method: 'POST',
            headers: {
                ...props.headers,
                Accept: 'application/json',
                'Content-Type': 'application/json',
                'X-CSRF-TOKEN': props.token,
            },
            body: JSON.stringify(props.payload),
        });
        if (!response.ok || !response.headers.get('Content-Type')?.startsWith('application/pdf')) {
            error.value =
                response.status === 409
                    ? text(
                          'Dati cambiati. Aggiorna i prezzi e riprova.',
                          'Details changed. Refresh prices and try again.',
                      )
                    : text(
                          'PDF non disponibile. Controlla quantità e selezioni.',
                          'PDF unavailable. Check quantities and selections.',
                      );
            return;
        }
        const url = URL.createObjectURL(await response.blob());
        const link = document.createElement('a');
        link.href = url;
        link.download = props.filename;
        link.click();
        setTimeout(() => URL.revokeObjectURL(url), 30000);
    } catch {
        error.value = text('Download interrotto. Riprova.', 'Download interrupted. Try again.');
    } finally {
        busy.value = false;
    }
}
</script>
<template>
    <div class="grid justify-items-start gap-1">
        <Button variant="secondary" :disabled="busy || disabled" @click="download">
            <template v-if="busy">{{ text('Preparazione PDF…', 'Preparing PDF…') }}</template>
            <slot v-else />
        </Button>
        <span v-if="error" class="text-sm text-red-700" role="alert">{{ error }}</span>
    </div>
</template>
