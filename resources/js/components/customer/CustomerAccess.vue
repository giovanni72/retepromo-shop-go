<script setup lang="ts">
import { usePage } from '@inertiajs/vue3';

import { useAdminLanguage } from '../../composables/adminLanguage';
import { useAdminPermissions } from '../../composables/adminPermissions';
import Button from '../Button.vue';
import Tooltip from '../Tooltip.vue';

defineProps<{ id: number; iconOnly?: boolean }>();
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
        <Tooltip
            v-if="iconOnly"
            v-slot="{ describedBy }"
            :text="t('Accedi come cliente', 'Sign in as customer')"
            align="end"
        >
            <Button
                type="submit"
                variant="secondary"
                size="sm"
                icon="login"
                :aria-label="t('Accedi come cliente', 'Sign in as customer')"
                :aria-describedby="describedBy"
            />
        </Tooltip>
        <Button
            v-else
            type="submit"
            icon="login"
            class="whitespace-nowrap"
            :title="
                t(
                    'Apre il negozio in una nuova scheda e sostituisce la sessione cliente di questo browser.',
                    'Opens the store in a new tab and replaces the customer session in this browser.',
                )
            "
        >
            {{ t('Accedi come cliente', 'Sign in as customer') }}
        </Button>
    </form>
</template>
