<script setup lang="ts">
import { Head, Link, setLayoutProps } from '@inertiajs/vue3';

import AddressEditor from '../../../components/customer/AddressEditor.vue';
import { useAdminPermissions } from '../../../composables/adminPermissions';
import type { CustomerFieldSettings } from '../../../types/customer-fields';

const props = defineProps<{
    customer: { id: number; email: string };
    address: { id: number; revision: number; label: string; isDefault: boolean };
    values: Record<string, string>;
    fieldSettings: CustomerFieldSettings;
}>();
const can = useAdminPermissions();
const title = props.address.id ? 'Indirizzo cliente' : 'Nuovo indirizzo';
const base = `/admin/catalog/customers/${props.customer.id}`;
setLayoutProps({ title });
</script>

<template>
    <Head :title="title" />
    <div class="grid grid-cols-1 gap-6">
        <Link :href="base + '?tab=addresses'" class="w-fit text-sm font-medium text-brand-800 hover:underline">
            Torna agli indirizzi di {{ customer.email }}
        </Link>
        <AddressEditor
            v-bind="{ address, values, fieldSettings }"
            :base-path="base + '/addresses'"
            :read-only="!can('customers.write')"
        />
    </div>
</template>
