<script setup lang="ts">
import { Head } from '@inertiajs/vue3';
import PageHeader from '../../../components/PageHeader.vue';

import AddressEditor from '../../../components/customer/AddressEditor.vue';
import { useAdminPermissions } from '../../../composables/adminPermissions';
import type { CustomerFieldSettings } from '../../../types/customer-fields';
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
const tr = useInterfaceLanguage({});

const props = defineProps<{
    customer: { id: number; email: string };
    address: { id: number; revision: number; label: string; isDefault: boolean };
    values: Record<string, string>;
    fieldSettings: CustomerFieldSettings;
}>();
const can = useAdminPermissions();
const title = props.address.id ? tr('Indirizzo cliente', 'Customer address') : tr('Nuovo indirizzo', 'New address');
const base = `/admin/catalog/customers/${props.customer.id}`;
</script>

<template>
    <Head :title="title" />
    <PageHeader
        :title="title"
        :back-href="base + '?tab=addresses'"
        :back-label="tr('Indirizzi di :a', 'Addresses of :a', { a: customer.email })"
    />
    <AddressEditor
        v-bind="{ address, values, fieldSettings }"
        :base-path="base + '/addresses'"
        :read-only="!can('customers.write')"
    />
</template>
