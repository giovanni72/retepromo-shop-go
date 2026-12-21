<script setup lang="ts">
import { onMounted, ref, shallowRef } from 'vue';
import { router } from '@inertiajs/vue3';
import ModuleView from '../../../components/ModuleView.vue';
import type { ModuleExtension } from '../../../components/ModuleMount.vue';
import Button from '../../../components/Button.vue';
import Alert from '../../../components/Alert.vue';
import type { Item, Line } from '../../../composables/draftSearch';
import { useAdminLanguage } from '../../../composables/adminLanguage';

const props = defineProps<{
    extension: ModuleExtension;
    path: string;
    item: Item;
    revision: number;
    details: { customer_id: number | null; lines: Line[] };
    country: string;
    csrfToken: string;
}>();
const emit = defineEmits<{ close: [] }>();
const { t } = useAdminLanguage();
const dialog = ref<HTMLDialogElement>();
const data = shallowRef<object>();
const saving = ref(false);
const error = ref('');
const headers = { 'X-Configurator-Version': props.extension.digest };
const draft = {
    revision: props.revision,
    customer_id: props.details.customer_id,
    existing: props.details.lines.map(({ product_id, variant_id, quantity }) => ({ product_id, variant_id, quantity })),
};
onMounted(async () => {
    dialog.value?.showModal();
    try {
        const res = await fetch(props.path + '/products/' + props.item.product_id + '/configure', {
            method: 'POST',
            headers: {
                ...headers,
                'X-CSRF-TOKEN': props.csrfToken,
                Accept: 'application/json',
                'Content-Type': 'application/json',
            },
            body: JSON.stringify({ country: props.country, variant_id: props.item.variant_id, draft }),
        });
        if (!res.ok) {
            const issues = res.status === 422 ? (await res.json()).errors : null;
            error.value =
                issues?.lines?.[0] ??
                issues?.review?.[0] ??
                t('Configuratore non disponibile. Ricarica la bozza.', 'Configurator unavailable. Reload the draft.');
            return;
        }
        data.value = await res.json();
    } catch {
        error.value = t('Impossibile caricare le varianti.', 'Could not load variants.');
    }
});
type Quote = { lines: unknown[]; prints: unknown[]; currency: string; revision: string; totalGross: string };
function addToDraft(quote: Quote, attachments: Record<string, File>) {
    if (saving.value) return;
    saving.value = true;
    error.value = '';
    const entries = Object.entries(attachments);
    const payload = JSON.stringify({
        revision: props.revision,
        details: props.details,
        configuration: {
            product_id: props.item.product_id,
            lines: quote.lines,
            prints: quote.prints,
            currency: quote.currency,
            revision: quote.revision,
            total_gross: quote.totalGross,
        },
        positions: entries.map(([key]) => Number(key)),
    });
    router.post(
        props.path + '/configurations',
        { payload, files: entries.map(([, file]) => file) },
        {
            headers,
            forceFormData: true,
            preserveScroll: true,
            onSuccess: () => emit('close'),
            onError: (errors) => {
                error.value = Object.values(errors).join(' ');
            },
            onFinish: () => {
                saving.value = false;
            },
        },
    );
}
</script>
<template>
    <dialog
        ref="dialog"
        class="m-auto max-h-[94dvh] w-[96vw] max-w-6xl rounded-2xl bg-white text-zinc-900 shadow-xl backdrop:bg-zinc-950/50"
        aria-labelledby="configure-title"
        @cancel="saving && $event.preventDefault()"
        @close="emit('close')"
    >
        <header class="sticky top-0 z-30 grid gap-2 border-b border-zinc-200 bg-white px-5 py-3">
            <div class="flex items-center justify-between gap-3">
                <h2 id="configure-title" class="font-semibold wrap-anywhere">{{ item.name }}</h2>
                <Button variant="secondary" size="sm" :disabled="saving" @click="dialog?.close()">{{
                    t('Chiudi', 'Close')
                }}</Button>
            </div>
            <Alert v-if="error" tone="error">{{ error }}</Alert>
        </header>
        <div class="p-4 sm:p-6">
            <ModuleView
                v-if="data"
                admin
                :extension="extension"
                view="draftWizard"
                :data="{ ...data, draft, csrfToken, addToDraft, saving }"
            />
            <p v-else-if="!error" role="status">{{ t('Caricamento varianti…', 'Loading variants…') }}</p>
        </div>
    </dialog>
</template>
