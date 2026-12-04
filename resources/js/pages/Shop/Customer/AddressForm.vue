<script setup lang="ts">
import { Head, Link } from '@inertiajs/vue3';
import { computed } from 'vue';

import AddressEditor from '../../../components/customer/AddressEditor.vue';
import type { CustomerFieldSettings } from '../../../types/customer-fields';
import { useStoreLanguage } from '../../../composables/storeLanguage';

const { path, text } = useStoreLanguage();

const props = defineProps<{
    address: { id: number; revision: number; label: string; isDefault: boolean };
    values: Record<string, string>;
    fieldSettings: CustomerFieldSettings;
    fromCheckout: boolean;
    csrfToken: string;
    draft: { revision: number | null; label: string; isDefault: boolean };
}>();
const title = computed(() =>
    props.address.id ? text('Modifica indirizzo', 'Edit address') : text('Nuovo indirizzo', 'New address'),
);
</script>

<template>
    <Head :title="title" />
    <div class="flex w-full max-w-2xl flex-col gap-4">
        <Link
            :href="path(fromCheckout ? '/checkout' : '/account/addresses')"
            class="w-fit text-sm font-medium text-brand-800 hover:underline"
            >{{
                fromCheckout
                    ? text('Torna al checkout', 'Back to checkout')
                    : text('Torna agli indirizzi', 'Back to addresses')
            }}</Link
        >
        <h1 class="text-3xl font-semibold tracking-tight text-zinc-900">
            {{ title }}
        </h1>
        <AddressEditor
            v-bind="{ address, values, fieldSettings, csrfToken, draft }"
            :base-path="path(fromCheckout ? '/account/addresses?checkout=1' : '/account/addresses')"
        />
    </div>
</template>
