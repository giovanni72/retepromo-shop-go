<script setup lang="ts">
import { useVersion } from './version';
import { useForm } from '@inertiajs/vue3';
import { computed } from 'vue';
import type { ProductQuote } from './productQuote';
import { useStoreLanguage } from '@/composables/storeLanguage';
import DocumentDownload from '@/components/DocumentDownload.vue';
import Button from '@/components/Button.vue';

const version = useVersion();

const props = defineProps<{
    productId: number;
    endpoint: string;
    csrfToken: string;
    country: string;
    quote: ProductQuote;
    attachments: Record<string, File>;
    missingArtwork: boolean;
}>();
const emit = defineEmits<{ refresh: [] }>();
const { path, text } = useStoreLanguage();
const form = useForm({ request_key: '' });
const error = computed(() => Object.values(form.errors)[0]);
async function add() {
    if (props.missingArtwork || form.processing || !(await version.check())) return;
    if (!form.request_key) {
        form.request_key = Array.from(crypto.getRandomValues(new Uint8Array(16)), (b) =>
            b.toString(16).padStart(2, '0'),
        ).join('');
    }
    form.transform((data) => {
        const configuration = {
            ...data,
            product_id: props.productId,
            country: props.country,
            currency: props.quote.currency,
            revision: props.quote.revision,
            total_gross: props.quote.totalGross,
            lines: props.quote.lines,
            prints: props.quote.prints,
        };
        const entries = Object.entries(props.attachments);
        return entries.length
            ? {
                  configuration: JSON.stringify(configuration),
                  positions: JSON.stringify(entries.map(([id]) => Number(id))),
                  files: entries.map(([, file]) => file),
              }
            : configuration;
    }).post(path('/cart/configurations'), { preserveScroll: 'errors', headers: version.headers });
}
</script>
<template>
    <div class="grid justify-items-start gap-2">
        <Button
            :class="quote.prints.length ? 'justify-self-end' : 'w-full'"
            icon="cart"
            :disabled="form.processing || missingArtwork"
            @click="add"
            >{{ text('Aggiungi al carrello', 'Add to cart') }}</Button
        >
        <DocumentDownload
            :endpoint="endpoint"
            :token="csrfToken"
            filename="quote.pdf"
            :headers="version.headers"
            :payload="{
                lines: quote.lines,
                country,
                document: {
                    revision: quote.revision,
                    currency: quote.currency,
                    total_gross: quote.totalGross,
                    prints: quote.prints,
                },
            }"
        >
            {{ text('Preventivo PDF', 'Quote PDF') }}
        </DocumentDownload>
        <template v-if="error">
            <p role="alert" class="text-sm text-red-700">{{ error }}</p>
            <Button variant="secondary" :disabled="form.processing" @click="emit('refresh')">{{
                text('Ricalcola preventivo', 'Refresh quote')
            }}</Button>
        </template>
    </div>
</template>
