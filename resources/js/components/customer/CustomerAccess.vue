<script setup lang="ts">
import { usePage } from '@inertiajs/vue3';

import { useAdminLanguage } from '../../composables/adminLanguage';
import { useAdminPermissions } from '../../composables/adminPermissions';

defineProps<{ id: number }>();
const page = usePage();
const allowed = useAdminPermissions();
const { t } = useAdminLanguage();
</script>

<template>
    <form
        v-if="allowed('customers.impersonate') && page.props.adminCsrfToken"
        :action="`/admin/catalog/customers/${id}/impersonate`"
        method="post"
        target="_blank"
        rel="noopener"
    >
        <input type="hidden" name="_token" :value="page.props.adminCsrfToken" />
        <button
            type="submit"
            class="cursor-pointer text-sm font-medium whitespace-nowrap text-mare-800 hover:underline"
            :title="
                t(
                    'Apre il negozio in una nuova scheda e sostituisce la sessione cliente di questo browser.',
                    'Opens the store in a new tab and replaces the customer session in this browser.',
                )
            "
        >
            {{ t('Accedi come cliente', 'Sign in as customer') }} ↗
        </button>
    </form>
</template>
